// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package knowledge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	knowledgeapi "github.com/margince/margince/backend/internal/contracts/knowledge"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// defaultAskColumn is the flag naming the corpus the command palette asks. It
// appears in the audit images on both sides of a move, and in the statement
// that performs it — one spelling, because a column name typed three times is
// one typo from an audit row describing a field that does not exist.
const defaultAskColumn = "default_ask"

// The audit-image keys a document's history is read by.
//
// Named because two writers spell them now — an uploaded document and a shipped
// handbook page — and a document's history is only readable as one sequence if
// both use the same keys. Two images of one entity that disagree on their key
// names do not read as a record changing; they read as two records.
const (
	filenameKey      = "filename"
	checksumKey      = "checksum"
	contentTypeKey   = "content_type"
	managedSourceKey = "managed_source"
	byteSizeKey      = "byte_size"
	corpusIDKey      = "corpus_id"
)

// Store owns the knowledge tables. Handlers→Store, the CRUD spine: the store
// holds the transactional write shape and nothing above it writes SQL.
type Store struct {
	// db binds the installation's workspace, so a caller does not have to have
	// put it in ctx first.
	db *database.DB
	// blob holds uploaded document bytes. Nil is a legitimate deployment — an
	// installation with no object storage — and the upload says so rather than
	// blaming the file; every other path works without it.
	blob blobstore.Store
	// identity names the embedding binding in force, so a corpus can report the
	// floor measured for it. Nil is a role with no embed lane: no floor.
	identity func() string
}

// WithEmbedIdentity binds the live embedding identity corpora resolve their
// floor against. It is a function because the binding can be re-bound while
// the process runs.
func (s *Store) WithEmbedIdentity(identity func() string) *Store {
	clone := *s
	clone.identity = identity
	return &clone
}

func (s *Store) embedIdentity() string {
	if s.identity == nil {
		return ""
	}
	return s.identity()
}

// NewStore wires the store over the workspace-bound app pool. It carries no
// object store: a role opts in with WithBlobstore, and one that does not still
// serves every path but the upload.
func NewStore(db *database.DB) *Store { return &Store{db: db} }

// WithBlobstore binds where uploaded document bytes live. Returns a copy, so a
// role that never calls it keeps a store whose upload refuses honestly.
func (s *Store) WithBlobstore(blob blobstore.Store) *Store {
	clone := *s
	clone.blob = blob
	return &clone
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error { return s.db.Tx(ctx, fn) }

// NewCorpus defines a corpus. MinSimilarity nil leaves the corpus on its
// binding's measured floor; a number overrides it for this corpus alone.
type NewCorpus struct {
	Name           string
	Description    *string
	TopicStatement string
	MinSimilarity  *float64
	DefaultAsk     bool
}

// CreateCorpus defines a corpus and returns it with its (empty) coverage.
func (s *Store) CreateCorpus(ctx context.Context, in NewCorpus) (knowledgeapi.KnowledgeCorpus, error) {
	if err := auth.Require(ctx, "knowledge_corpus", principal.ActionCreate); err != nil {
		return knowledgeapi.KnowledgeCorpus{}, err
	}
	name, err := requireCorpusText("name", in.Name, maxCorpusName)
	if err != nil {
		return knowledgeapi.KnowledgeCorpus{}, err
	}
	in.Name = name
	if in.TopicStatement, err = requireCorpusText("topic_statement", in.TopicStatement, maxCorpusTopic); err != nil {
		return knowledgeapi.KnowledgeCorpus{}, err
	}
	if in.Description != nil {
		if err := httperr.RequireWithin("description", *in.Description, maxCorpusDescription); err != nil {
			return knowledgeapi.KnowledgeCorpus{}, err
		}
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return knowledgeapi.KnowledgeCorpus{}, err
	}
	var out knowledgeapi.KnowledgeCorpus
	err = s.tx(ctx, func(tx pgx.Tx) error {
		id := ids.NewV7()
		if in.DefaultAsk {
			if err := clearDefaultAsk(ctx, tx, ids.Nil); err != nil {
				return err
			}
		}
		if err := refuseShippedCorpusName(ctx, tx, ids.Nil, false, in.Name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO knowledge_corpus (id, name, description, topic_statement, min_similarity, default_ask, captured_by)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, in.Name, in.Description, in.TopicStatement, in.MinSimilarity, in.DefaultAsk, by); err != nil {
			return storekit.NameTaken(fmt.Errorf("insert knowledge corpus: %w", err), corpusEntry, in.Name, corpusNameIndex)
		}
		if _, err := storekit.Audit(ctx, tx, "create", "knowledge_corpus", id, nil, map[string]any{
			"name":            in.Name,
			"topic_statement": in.TopicStatement,
			"min_similarity":  in.MinSimilarity,
			defaultAskColumn:  in.DefaultAsk,
		}); err != nil {
			return fmt.Errorf("audit knowledge corpus create: %w", err)
		}
		row, err := readCorpus(ctx, tx, id, storekit.LiveOnly)
		out = row.wire(s.embedIdentity())
		return err
	})
	return out, err
}

// UpdateCorpus is a sparse merge-patch: nil keeps the stored value.
type UpdateCorpus struct {
	Name           *string
	Description    *string
	TopicStatement *string
	MinSimilarity  *float64
	DefaultAsk     *bool
}

// EditCorpus applies the sparse patch. Raising default_ask takes the flag from
// whichever corpus held it, in this transaction, so the partial unique index is
// never the thing that reports the collision.
func (s *Store) EditCorpus(ctx context.Context, id ids.UUID, in UpdateCorpus) (knowledgeapi.KnowledgeCorpus, error) {
	if err := auth.Require(ctx, "knowledge_corpus", principal.ActionUpdate); err != nil {
		return knowledgeapi.KnowledgeCorpus{}, err
	}
	if in.TopicStatement != nil {
		topic, err := requireCorpusText("topic_statement", *in.TopicStatement, maxCorpusTopic)
		if err != nil {
			return knowledgeapi.KnowledgeCorpus{}, err
		}
		in.TopicStatement = &topic
	}
	if in.Description != nil {
		if err := httperr.RequireWithin("description", *in.Description, maxCorpusDescription); err != nil {
			return knowledgeapi.KnowledgeCorpus{}, err
		}
	}
	var out knowledgeapi.KnowledgeCorpus
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.RefuseArchived(ctx, tx, "knowledge_corpus", id); err != nil {
			return err
		}
		lock, err := storekit.LockRow(ctx, tx, "knowledge_corpus", id, storekit.LiveOnly)
		if err != nil {
			return err
		}
		row, err := readCorpus(ctx, tx, id, storekit.LiveOnly)
		if err != nil {
			return err
		}
		current := row.wire(s.embedIdentity())
		if in.Name != nil && *in.Name != current.Name {
			name, err := requireCorpusText("name", *in.Name, maxCorpusName)
			if err != nil {
				return err
			}
			if err := refuseShippedCorpusName(ctx, tx, id, current.Shipped, name); err != nil {
				return err
			}
			in.Name = &name
		}
		if in.DefaultAsk != nil && *in.DefaultAsk {
			if err := clearDefaultAsk(ctx, tx, id); err != nil {
				return err
			}
		}
		p := buildCorpusPatch(current, row.override, in)
		if p.Empty() {
			out = current
			return nil
		}
		if err := p.ApplyLocked(ctx, tx, lock); err != nil {
			return storekit.NameTaken(fmt.Errorf("apply knowledge corpus patch: %w", err), corpusEntry, storekit.NameAfter(current.Name, in.Name), corpusNameIndex)
		}
		if _, err := storekit.Audit(ctx, tx, "update", "knowledge_corpus", id, p.Before(), p.After()); err != nil {
			return fmt.Errorf("audit knowledge corpus update: %w", err)
		}
		updated, err := readCorpus(ctx, tx, id, storekit.LiveOnly)
		out = updated.wire(s.embedIdentity())
		return err
	})
	return out, err
}

// buildCorpusPatch folds the sparse edit into a patch carrying each set
// field's before/after image.
func buildCorpusPatch(current knowledgeapi.KnowledgeCorpus, override *float64, in UpdateCorpus) *storekit.Patch {
	p := storekit.NewPatch()
	if in.Name != nil {
		p.Set("name", current.Name, *in.Name)
	}
	if in.Description != nil {
		p.Set("description", current.Description, *in.Description)
	}
	if in.TopicStatement != nil {
		p.Set("topic_statement", current.TopicStatement, *in.TopicStatement)
	}
	if in.MinSimilarity != nil {
		p.Set("min_similarity", override, *in.MinSimilarity)
	}
	if in.DefaultAsk != nil {
		p.Set(defaultAskColumn, current.DefaultAsk, *in.DefaultAsk)
	}
	return p
}

// clearDefaultAsk lowers the flag everywhere except keep, in the same
// transaction as the write that raises it. Two defaults is a palette that asks
// a different corpus depending on row order, so the second one MOVES the flag
// rather than joining it — and doing that here rather than leaving it to the
// partial unique index is what makes the second create a success instead of a
// 409 the caller cannot act on.
func clearDefaultAsk(ctx context.Context, tx pgx.Tx, keep ids.UUID) error {
	// Read first, so the DEMOTED corpus gets an audit row of its own.
	//
	// The write-shape gate is per entry point and cannot see a second entity
	// mutated inside an audited call, so nothing would have caught this: the
	// corpus that LOST the flag is a different record from the one the caller
	// named, and without its own row its history never says the flag moved or
	// who moved it. "Why did the palette stop asking my set" is then
	// unanswerable from the trail.
	rows, err := tx.Query(ctx,
		`SELECT id FROM knowledge_corpus
		  WHERE default_ask AND archived_at IS NULL AND id <> $1 FOR UPDATE`, keep)
	if err != nil {
		return fmt.Errorf("find the previous default corpus: %w", err)
	}
	var demoted []ids.UUID
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		demoted = append(demoted, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range demoted {
		if _, err := tx.Exec(ctx,
			`UPDATE knowledge_corpus SET default_ask = false WHERE id = $1`, id); err != nil {
			return fmt.Errorf("clear the previous default corpus: %w", err)
		}
		if _, err := storekit.Audit(ctx, tx, "update", "knowledge_corpus", id,
			map[string]any{defaultAskColumn: true},
			map[string]any{defaultAskColumn: false}); err != nil {
			return fmt.Errorf("audit the demoted default corpus: %w", err)
		}
	}
	return nil
}

// ErrCorpusShipped is a write to the set that ships with Margince which the
// boot reconciliation would undo or break. Its edits are honoured and not refused.
var ErrCorpusShipped = errors.New("this set ships with Margince")

var (
	errArchiveShippedCorpus = fmt.Errorf("%w, so it cannot be archived; it comes back with every update", ErrCorpusShipped)
	errUploadShippedCorpus  = fmt.Errorf("%w, and only Margince files pages in it; upload into a set of your own", ErrCorpusShipped)
)

// ArchiveCorpus archives the corpus and everything filed in it, in one
// transaction: the documents, and their chunks with them.
//
// The chunks are stamped rather than joined through to their document at ask
// time. An archived document whose chunks stayed retrievable would be cited by
// name from a corpus the screen shows as empty, and the join would put a
// row-visibility question on the ask's hot path to prevent it.
//
// A repeat archive is a no-op: same answer, no second audit row.
func (s *Store) ArchiveCorpus(ctx context.Context, id ids.UUID) error {
	if err := auth.Require(ctx, "knowledge_corpus", principal.ActionDelete); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		// Locked first, so a retry that waited here reads the archive it waited for.
		if _, err := storekit.LockRow(ctx, tx, "knowledge_corpus", id, storekit.IncludeArchived); err != nil {
			return err
		}
		current, err := readCorpus(ctx, tx, id, storekit.IncludeArchived)
		if err != nil {
			return err
		}
		if archived, err := auth.ArchivedAlready(ctx, tx, "knowledge_corpus", id); err != nil || archived {
			return err
		}
		if current.corpus.Shipped {
			return errArchiveShippedCorpus
		}
		if _, err := tx.Exec(ctx,
			`UPDATE knowledge_chunk SET archived_at = now()
			 WHERE corpus_id = $1 AND archived_at IS NULL`, id); err != nil {
			return fmt.Errorf("archive the corpus's chunks: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE knowledge_document SET archived_at = now()
			 WHERE corpus_id = $1 AND archived_at IS NULL`, id); err != nil {
			return fmt.Errorf("archive the corpus's documents: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE knowledge_corpus SET archived_at = now()
			 WHERE id = $1 AND archived_at IS NULL`, id); err != nil {
			return fmt.Errorf("archive knowledge corpus: %w", err)
		}
		if _, err := storekit.Audit(ctx, tx, "archive", "knowledge_corpus", id, nil, nil); err != nil {
			return fmt.Errorf("audit knowledge corpus archive: %w", err)
		}
		return nil
	})
}

// ReadCorpus resolves one corpus and its coverage.
func (s *Store) ReadCorpus(ctx context.Context, id ids.UUID) (knowledgeapi.KnowledgeCorpus, error) {
	if err := auth.Require(ctx, "knowledge_corpus", principal.ActionRead); err != nil {
		return knowledgeapi.KnowledgeCorpus{}, err
	}
	var out knowledgeapi.KnowledgeCorpus
	err := s.tx(ctx, func(tx pgx.Tx) error {
		row, err := readCorpus(ctx, tx, id, storekit.LiveOnly)
		out = row.wire(s.embedIdentity())
		return err
	})
	return out, err
}

// ListCorpora returns the workspace's corpora, newest first: the live ones, and
// the archived ones too under storekit.IncludeArchived.
//
// No cursor: a workspace defines corpora by hand, in ones and twos, and the
// screen shows all of them. A page envelope here would be a contract promise
// with no producer behind it.
func (s *Store) ListCorpora(ctx context.Context, archived storekit.ArchivedFilter) ([]knowledgeapi.KnowledgeCorpus, error) {
	if err := auth.Require(ctx, "knowledge_corpus", principal.ActionRead); err != nil {
		return nil, err
	}
	// The archived sets are listed for restoring them, so they take the grant
	// that archives and restores.
	if archived == storekit.IncludeArchived {
		if err := auth.Require(ctx, "knowledge_corpus", principal.ActionDelete); err != nil {
			return nil, err
		}
	}
	out := []knowledgeapi.KnowledgeCorpus{}
	identity := s.embedIdentity()
	live := ` WHERE archived_at IS NULL`
	if archived == storekit.IncludeArchived {
		live = ``
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT `+corpusColumns+` FROM knowledge_corpus c`+live+` ORDER BY created_at DESC, id DESC`)
		if err != nil {
			return fmt.Errorf("list knowledge corpora: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCorpus(rows)
			if err != nil {
				return err
			}
			out = append(out, c.wire(identity))
		}
		return rows.Err()
	})
	return out, err
}

// corpusColumns is the read shape, coverage included.
//
// Not a GROUP BY join: it drops a corpus with no documents, which must stay in
// the list reporting zeros.
var corpusColumns = `c.id, c.name, c.description, c.topic_statement, c.min_similarity,
	c.default_ask, c.reindexing, c.created_at, c.archived_at, c.managed_source IS NOT DISTINCT FROM '` + HandbookSource + `',
	(SELECT count(*) FROM knowledge_document d WHERE d.corpus_id = c.id AND d.archived_at IS NULL),
	(SELECT count(*) FROM knowledge_document d WHERE d.corpus_id = c.id AND d.archived_at IS NULL
	    AND ` + ingestInFlight + `),
	` + passageColumns(corpusChunks)

// corpusRow is the scanned row. It exists because the contract type carries no
// archived_at and the archive path needs to know — an already-archived corpus
// is a no-op, not a second audit row.
type corpusRow struct {
	corpus     knowledgeapi.KnowledgeCorpus
	archivedAt *time.Time
	// override is the stored min_similarity: nil takes the binding's floor.
	override *float64
	passages passageCoverage
}

// wire resolves the floor and the embed state in force under the binding
// named by identity.
func (r corpusRow) wire(identity string) knowledgeapi.KnowledgeCorpus {
	out := r.corpus
	out.MinSimilarity = EffectiveFloor(r.override, identity)
	overridden := r.override != nil
	out.MinSimilarityOverridden = &overridden
	out.Coverage.EmbedState = r.passages.state(identity)
	out.ArchivedAt = r.archivedAt
	return out
}

// ArchivedAt reports when the corpus was archived, or nil while it is live.
func (r corpusRow) ArchivedAt() *time.Time { return r.archivedAt }

func readCorpus(ctx context.Context, tx pgx.Tx, id ids.UUID, archived storekit.ArchivedFilter) (corpusRow, error) {
	q := `SELECT ` + corpusColumns + ` FROM knowledge_corpus c WHERE c.id = $1`
	if archived == storekit.LiveOnly {
		q += ` AND c.archived_at IS NULL`
	}
	row, err := scanCorpus(tx.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return corpusRow{}, apperrors.ErrNotFound
	}
	return row, err
}

func scanCorpus(row pgx.Row) (corpusRow, error) {
	var out corpusRow
	var id ids.UUID
	var documentsInFlight int
	p := &out.passages
	if err := row.Scan(
		&id, &out.corpus.Name, &out.corpus.Description, &out.corpus.TopicStatement,
		&out.override, &out.corpus.DefaultAsk, &p.reindexing,
		&out.corpus.CreatedAt, &out.archivedAt, &out.corpus.Shipped,
		&out.corpus.Coverage.DocumentsTotal, &documentsInFlight,
		&p.total, &p.embedded, &p.identities,
	); err != nil {
		return corpusRow{}, err
	}
	p.inFlight = documentsInFlight > 0
	out.corpus.Id = openapi_types.UUID(id)
	out.corpus.Coverage.ChunksTotal = p.total
	out.corpus.Coverage.ChunksEmbedded = p.embedded
	reindexing := p.reindexing
	out.corpus.Reindexing = &reindexing
	return out, nil
}
