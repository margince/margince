// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

// What is still unembedded, and how much text that is.
//
// The declaration of WHICH tables carry embeddable text sits here with the
// queries that count them, because the two only make sense together: adding a
// searchable entity means adding a row to pendingSources AND to embedgen.go's
// embedText, and the pending count and the live indexer must agree on what
// "this entity's text" means.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// pendingSource mirrors one embedText entry (embedgen.go:35-41) rewritten
// from a per-id lookup into a set-form expression: the same source
// columns, aliased to t, so the two never drift into indexing different
// text.
type pendingSource struct {
	table string
	text  string // expression over the aliased table t
	// embeddable narrows the set to the rows the PER-ROW indexer would embed.
	// Empty means every live row of the table qualifies.
	//
	// It exists because the set form and the per-row form must admit the same
	// rows, and for activity they did not: embedgen's statement carries
	// `audience = 'workspace'` and the set form carried nothing, so a
	// binding-change re-index recreated an embedding for every `participants`
	// and `selected` message — publishing a held message into semantic search,
	// where a colleague finds it by a phrase from its body. The pending count
	// read the same set and over-reported by the same rows.
	//
	// Declared here rather than spelled into each statement so the two readers
	// cannot drift again, which is how they drifted the first time.
	//
	// Held by: TestTheSetFormAndThePerRowFormAgreeOnWhatIsEmbeddable
	// (backend/internal/modules/search/embeddableparity_test.go), with
	// TestTheTwoFormsNarrowOnTheSameAudienceValue beside it: the pair fails
	// when the set form and embedText disagree about whether they narrow,
	// about which value they narrow to, or about which entities exist at all.
	embeddable string // predicate over the aliased table t
	// recentColumn is the indexed timestamp a recent drift pass bounds the
	// table by. Empty means the table is small and every pass reads it whole.
	recentColumn string
}

// DriftScope says which rows a drift sweep reads.
type DriftScope int

const (
	// DriftFull reads every live row: the daily safety net, which also finds a
	// row that became embeddable without a write of its own.
	DriftFull DriftScope = iota
	// DriftRecent reads only rows written within recentDriftWindow on the
	// tables that declare a recentColumn, which covers a lost embed event.
	DriftRecent
)

// recentDriftWindow is several sweep cadences wide, so a skipped or slow pass
// leaves no gap. It is read against the database clock.
const recentDriftWindow = "1 hour"

// embeddablePredicate is the source's own narrowing, or TRUE when it declares
// none — so a caller composes it unconditionally rather than branching, and a
// source that forgets one cannot silently widen the set.
// admitsEveryRow is the predicate a source with no narrowing composes, so a
// caller never branches and a source that forgets one cannot silently widen.
const admitsEveryRow = "TRUE"

func (p pendingSource) embeddablePredicate() string {
	if p.embeddable == "" {
		return admitsEveryRow
	}
	return p.embeddable
}

// pendingSources is the set-form counterpart to embedgen.go's embedText —
// one entry per embeddable entity, in the exact source-column shape that
// module maintains per-row. Adding a searchable entity means adding a row
// to BOTH maps; they must never diverge, since the pending count and the
// live indexer must agree on what "this entity's text" means — and, since
// the embeddable predicate landed, on which rows are embeddable at all.
var pendingSources = map[string]pendingSource{
	// The recent columns lead idx_contact_dedupe_scan, idx_company_dedupe_scan
	// and idx_activity_receipt_order. Activity has no index on updated_at, so a
	// lost event for an edit to a mail waits for the full pass.
	entityContact: {table: entityContact, text: "t.full_name", recentColumn: "updated_at"},
	entityCompany: {
		table: entityCompany, text: "concat_ws(' ', t.display_name, t.legal_name, t.industry)", recentColumn: "updated_at",
	},
	entityDeal: {table: entityDeal, text: "t.name"},
	entityLead: {table: entityLead, text: "concat_ws(' ', t.full_name, t.company_name, t.title)"},
	entityActivity: {
		table: entityActivity, text: "concat_ws(' ', t.subject, t.body)", embeddable: activityIndexable("t"), recentColumn: "created_at",
	},
	entityProject: {table: entityProject, text: "concat_ws(' ', t.name, t.key, t.description)"},
}

// recencyBound is the extra predicate a scope puts on the outer table.
func (p pendingSource) recencyBound(scope DriftScope) string {
	if scope != DriftRecent || p.recentColumn == "" {
		return ""
	}
	return fmt.Sprintf("\n\t\t      AND t.%s >= now() - interval '%s'", p.recentColumn, recentDriftWindow)
}

// PendingByWorkspace is what a re-embed pass for each enumerated workspace will
// rebuild: live, non-empty-text embeddable entities lacking a current-identity
// embedding row. Since phase D every entry holds the SAME number — no entity
// table carries a tenant, so every pass rebuilds the installation's one corpus
// — and the map collapses to a single figure when the fan-out does. Do not sum
// it for a total; EntitiesPending says why. system-principal enumeration
// (mirrors embedgen.go:51-56): this is an index-maintenance rollup, not a
// user-facing read, so it must see every live entity regardless of any one
// caller's row scope.
func (s *Store) PendingByWorkspace(ctx context.Context, currentIdentity string) (map[ids.WorkspaceID]int, error) {
	counts, _, err := s.pendingStats(ctx, currentIdentity)
	return counts, err
}

// TokenSumByWorkspace is the per-workspace SUM(octet_length(<embedText
// source>))/4 over the same pending set PendingByWorkspace counts — a
// rough 4-UTF-8-bytes-per-token estimate (the same convention as
// ai/router.go:410 and ai/fake.go:113, which count bytes not runes, so a
// non-ASCII corpus is not undercounted), feeding Task 14's advisory cost
// preview. No corpus materialization and no model call: the length lives
// in the source columns already.
func (s *Store) TokenSumByWorkspace(ctx context.Context, currentIdentity string) (map[ids.WorkspaceID]int64, error) {
	_, tokens, err := s.pendingStats(ctx, currentIdentity)
	return tokens, err
}

// EntitiesPending is the installation's backlog, and it is deliberately NOT the
// sum of PendingByWorkspace. Since ADR-0091 §8 phase D no embeddable entity
// carries a tenant, so every workspace's rollup is the SAME set of rows;
// summing would multiply the backlog by the number of workspaces enumerated and
// report an installation with two of them as having twice the work. That number
// reaches an operator as `entities_pending` and prices the re-embed's token
// estimate, so the exaggeration would be a bill, not just a display.
//
// One pass, therefore, over the same query the per-workspace rollup runs. It is
// the second operand of ReindexNeeded's OR, which only asks whether the count
// is above zero — but the status read shows the figure itself.
func (s *Store) EntitiesPending(ctx context.Context, currentIdentity string) (int, error) {
	count, _, err := s.installationPending(ctx, currentIdentity)
	return count, err
}

// installationPending counts the backlog once, as the system principal and
// bound to no particular tenant — which is what every entity table now is.
func (s *Store) installationPending(ctx context.Context, currentIdentity string) (int, int64, error) {
	workspaces, err := s.fleetWorkspaceIDs(ctx)
	if err != nil {
		return 0, 0, err
	}
	if len(workspaces) == 0 {
		return 0, 0, nil
	}
	// Any workspace answers for the installation, because the query names none;
	// the binding exists only so the read has a store handle to run through.
	return s.passStore().workspacePending(
		systemWorkspaceContext(ctx, workspaces[0].UUID), currentIdentity)
}

// pendingStats enumerates the fleet and, per workspace, counts and sums
// (as the system principal) every embeddable entity whose source text is
// non-empty and which carries no embedding row at currentIdentity. The
// non-empty qualifier is required: an empty-text entity never gets an
// embedding row at all (embedding.go:47-48, UpsertEmbedding's early
// return), so without it such a row would count as pending forever —
// counting the row's ABSENCE, rather than requiring a stale one, is what
// also covers a wiped store (migration 0114's TRUNCATE) as a rebuild path.
func (s *Store) pendingStats(ctx context.Context, currentIdentity string) (map[ids.WorkspaceID]int, map[ids.WorkspaceID]int64, error) {
	workspaces, err := s.fleetWorkspaceIDs(ctx)
	if err != nil {
		return nil, nil, err
	}

	counts := make(map[ids.WorkspaceID]int, len(workspaces))
	tokens := make(map[ids.WorkspaceID]int64, len(workspaces))
	for _, wsID := range workspaces {
		// The generator reads AS the system, same posture as EmbedGen
		// (embedgen.go:51-56): a rollup built through one caller's row
		// scope would silently under-report entities the caller cannot see.
		wsCtx := systemWorkspaceContext(ctx, wsID.UUID)

		// A store bound to THIS tenant: the workspace a read is scoped to is
		// the handle's, so counting every workspace through the enumerating
		// store would report the same tenant's total under every id.
		count, length, err := s.passStore().workspacePending(wsCtx, currentIdentity)
		if err != nil {
			return nil, nil, err
		}
		counts[wsID] = count
		tokens[wsID] = length / 4
	}
	return counts, tokens, nil
}

// workspacePending runs one SET-form query per embeddable entity type,
// summing counts and text lengths across all of them for the workspace
// bound in ctx.
func (s *Store) workspacePending(ctx context.Context, currentIdentity string) (count int, length int64, err error) {
	txErr := s.db.Tx(ctx, func(tx pgx.Tx) error {
		for entityType, src := range pendingSources {
			// Every embeddable entity is installation-wide since ADR-0091 §8
			// phase D, so the backlog has no tenant to narrow to: one embedding
			// at the current identity covers a row wherever this rollup counts
			// it. The per-workspace shape survives only because the re-embed
			// fan-out still enqueues one pass per workspace; the two collapse
			// together.
			var c int
			var l int64
			if err := tx.QueryRow(ctx, src.pendingStatsSQL(entityType), currentIdentity).Scan(&c, &l); err != nil {
				return fmt.Errorf("search: scanning pending %s: %w", entityType, err)
			}
			count += c
			length += l
		}
		return nil
	})
	if txErr != nil {
		return 0, 0, txErr
	}
	return count, length, nil
}

// pendingTextCTE defines `pending_text (id, trimmed)`: live, embeddable rows
// with no embedding at identity $1 and non-empty text. The backlog count and
// the drift sweep both build on it, so they admit the same rows (#10966).
// The anti-join runs before the text is read. Trimming in the scan would
// detoast every body in the table, and for activity that is every mail.
func (p pendingSource) pendingTextCTE(entityType string, scope DriftScope) string {
	return fmt.Sprintf(`
		unembedded AS MATERIALIZED (
		    SELECT t.id FROM %[1]s t
		    WHERE t.archived_at IS NULL%[5]s
		      AND %[2]s
		      AND NOT EXISTS (
		            SELECT 1 FROM embedding e
		            WHERE e.entity_type = '%[3]s' AND e.entity_id = t.id AND e.model = $1)),
		pending_text AS MATERIALIZED (
		    SELECT t.id, btrim(%[4]s) AS trimmed
		    FROM %[1]s t
		    JOIN unembedded u ON u.id = t.id
		    WHERE btrim(%[4]s) <> '')`,
		p.table, p.embeddablePredicate(), entityType, p.text, p.recencyBound(scope))
}

// pendingStatsSQL counts and measures the whole pending set (workspacePending).
func (p pendingSource) pendingStatsSQL(entityType string) string {
	return `WITH ` + p.pendingTextCTE(entityType, DriftFull) + `
		SELECT count(*), coalesce(sum(octet_length(trimmed)), 0) FROM pending_text`
}

// pendingIDsSQL lists the ids of the pending set within scope (the drift
// sweep's pendingEntityIDs).
func (p pendingSource) pendingIDsSQL(entityType string, scope DriftScope) string {
	return `WITH ` + p.pendingTextCTE(entityType, scope) + `
		SELECT id FROM pending_text`
}

// activityIndexable is an activity whose text may be embedded. Mail a contact
// restricted under GDPR Art. 18 sends or receives is not, until the lift. Nor
// is mail a colleague hid as not relevant, until it is restored. A task is
// embedded only where every message it quotes would be.
func activityIndexable(alias string) string {
	return "(" + ownTextIndexable(alias) + " AND (" + alias + ".kind <> 'task' OR NOT EXISTS (SELECT 1 FROM (" +
		auth.TaskEvidenceSQL(alias) + ") evidence JOIN activity quoted ON quoted.id = evidence.id" +
		" WHERE (evidence.live AND quoted.archived_at IS NOT NULL) OR NOT (" + ownTextIndexable("quoted") + "))))"
}

// ownTextIndexable is activityIndexable before the messages a task quotes are asked.
func ownTextIndexable(alias string) string {
	return auth.WorkspaceAudienceSQL(alias) + " AND " + alias + ".restricted_at IS NULL AND " + alias + ".hidden_at IS NULL AND " + auth.CommitmentContentRetainedClause(alias) +
		" AND NOT " + auth.ActivityRestrictedSQL(alias+".id")
}
