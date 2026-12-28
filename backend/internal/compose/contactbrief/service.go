// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactbrief

// The cache and the read around it.
//
// A cached brief is served only while its fingerprint still matches the
// relationship; the moment it does not, the brief is REWRITTEN before the
// request answers. So a reader is never handed text describing a state of play
// the relationship has moved on from.
//
// The alternative — hand back the old brief immediately, refresh behind the
// request — trades that guarantee for a faster first paint, and needs a
// regeneration that outlives the request to do it. It is not what this does,
// and nothing in the contract claims it: a brief that arrives is current.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/claims"
	"github.com/margince/margince/backend/internal/compose/contact360"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Both briefs share one claim vocabulary, so a grounding rule proved on the
// company side holds on this one.
type (
	// Sentence is one written claim with the records it was written from.
	Sentence = claims.Sentence
	// Evidence is one record a sentence cites.
	Evidence = claims.Evidence
)

// Assembler reads the contact exactly as their reader would see them. The
// composite read is injected rather than imported so this package composes one
// seam instead of re-deriving a dozen gated reads.
type Assembler interface {
	AssembleScoped(ctx context.Context, contactID ids.ContactID, opts contact360.AssembleOptions) (contactsapi.Contact360, error)
}

// Service writes and caches the brief.
type Service struct {
	pool *pgxpool.Pool
	view Assembler
	lane Completer
	now  func() time.Time
	// routingVersion names the model binding in the fingerprint. It is read per
	// request, so a rebind rewrites the briefs the previous model wrote.
	routingVersion func() string
	// emailRows opens the messages the brief cites. Held rather than read
	// inline because the brief is CACHED: what a citation says is one reader's
	// to keep, and the message behind it is another reader's to receive, so it
	// is attached on the way out and never to the row that gets saved.
	emailRows briefevidence.Reader
}

// WithEmailSummaries binds the reader that opens a cited message.
func (s *Service) WithEmailSummaries(reader briefevidence.Reader) *Service {
	s.emailRows = reader
	return s
}

// enrich attaches the canonical email row behind every citation, in one read,
// after any save.
func (s *Service) enrich(ctx context.Context, out contactsapi.ContactBrief) (contactsapi.ContactBrief, error) {
	if err := briefevidence.Attach(ctx, s.emailRows, briefevidence.FromSentences(out.Sentences)); err != nil {
		return contactsapi.ContactBrief{}, err
	}
	return out, nil
}

// NewService binds the brief to the composite read it is written from and the
// model lane that writes it. lane may be nil: that is a deployment running no
// model, and the deterministic floor is the answer.
func NewService(
	pool *pgxpool.Pool, view Assembler, lane Completer, routingVersion func() string, now func() time.Time,
) *Service {
	if routingVersion == nil {
		routingVersion = func() string { return "" }
	}
	return &Service{pool: pool, view: view, lane: lane, routingVersion: routingVersion, now: now}
}

// storedVersion is the cached payload's shape version. A row written by an
// older build unmarshals into an envelope this one cannot trust, which reads
// as a cache MISS and rewrites — rather than as a brief with no sentences,
// which would render as a contact nobody could say anything about.
const storedVersion = 1

// stored is the cached payload's shape.
type stored struct {
	Fingerprint string              `json:"-"`
	Version     int                 `json:"version"`
	GeneratedAt time.Time           `json:"generated_at"`
	GeneratedBy commonapi.WrittenBy `json:"generated_by"`
	Sentences   []Sentence          `json:"sentences"`
}

// Get serves the brief, regenerating when the cache no longer matches.
// force skips the cache entirely — the explicit refresh.
func (s *Service) Get(ctx context.Context, contactID ids.ContactID, force bool) (contactsapi.ContactBrief, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return contactsapi.ContactBrief{}, err
	}
	userID, err := actingUser(ctx)
	if err != nil {
		return contactsapi.ContactBrief{}, err
	}
	// The gates that matter run HERE, in the caller's own composite read: a
	// brief can only be written from what this caller may see, and a contact
	// they cannot read refuses before any cache is consulted.
	view, err := s.view.AssembleScoped(ctx, contactID, contact360.AssembleOptions{WrittenByHumanOnly: true})
	if err != nil {
		return contactsapi.ContactBrief{}, err
	}
	in, err := ReadInput(ctx, s.pool, view, s.now().UTC())
	if err != nil {
		return contactsapi.ContactBrief{}, err
	}
	lang := identity.ReaderLanguageForPrompt(ctx, s.pool)
	fingerprint, err := Fingerprint(in, s.routingVersion(), lang)
	if err != nil {
		return contactsapi.ContactBrief{}, err
	}

	cached, found, err := s.cached(ctx, userID, contactID, fingerprint)
	if err != nil {
		return contactsapi.ContactBrief{}, err
	}
	fresh := found && cached.writtenFrom(fingerprint)
	if fresh && !force {
		return s.enrich(ctx, cached.wire(contactID))
	}

	// The contact is NAMED to the rail here, where the assembled input holds
	// the name the product shows for them everywhere else.
	lane, withheld := ai.ReadLane(ctx, s.lane)
	sentences, by, laneFailed := Write(ai.WithSubject(ctx, contactID.Ref(), in.Name), lane, contactID.String(), in, lang)
	if laneFailed && fresh {
		// A forced rewrite that failed keeps the model's brief for these facts.
		return s.enrich(ctx, cached.wire(contactID))
	}
	written := stored{
		Fingerprint: fingerprint,
		Version:     storedVersion,
		GeneratedAt: s.now().UTC(),
		GeneratedBy: by,
		Sentences:   sentences,
	}
	if laneFailed || withheld {
		return s.enrich(ctx, written.wire(contactID))
	}
	if err := s.save(ctx, userID, contactID, written); err != nil {
		return contactsapi.ContactBrief{}, err
	}
	return s.enrich(ctx, written.wire(contactID))
}

// writtenFrom is whether the stored brief is in the current shape and was written from these facts.
func (b stored) writtenFrom(fingerprint string) bool {
	return b.Version == storedVersion && b.Fingerprint == fingerprint
}

func (b stored) wire(contactID ids.ContactID) contactsapi.ContactBrief {
	return contactsapi.ContactBrief{
		ContactId:   openapi_types.UUID(contactID.UUID),
		GeneratedAt: b.GeneratedAt,
		GeneratedBy: b.GeneratedBy,
		Sentences:   wireSentences(b.Sentences),
	}
}

// wireSentences renders the brief, dropping the WHOLE sentence when any
// citation is not an id.
//
// Dropping only the bad citation would leave a readable claim standing on
// partial or empty evidence — the reader sees an assertion about a contact with
// nothing to check it against, which is the one thing the grounding rule exists
// to prevent. A sentence is kept only when it cited something and every
// citation parsed.
func wireSentences(in []Sentence) []commonapi.CompanyBriefSentence {
	out := make([]commonapi.CompanyBriefSentence, 0, len(in))
	for _, sentence := range in {
		if len(sentence.Evidence) == 0 {
			continue
		}
		evidence := make([]commonapi.CompanyBriefEvidence, 0, len(sentence.Evidence))
		malformed := false
		for _, cited := range sentence.Evidence {
			parsed, err := ids.Parse(cited.EntityID)
			if err != nil {
				malformed = true
				break
			}
			evidence = append(evidence, commonapi.CompanyBriefEvidence{
				EntityId:   openapi_types.UUID(parsed),
				EntityType: commonapi.CompanyBriefEvidenceEntityType(cited.EntityType),
			})
		}
		if malformed {
			continue
		}
		wired := commonapi.CompanyBriefSentence{Text: sentence.Text, Evidence: evidence}
		if sentence.Nature != "" {
			nature := commonapi.CompanyBriefSentenceNature(sentence.Nature)
			wired.Nature = &nature
		}
		out = append(out, wired)
	}
	return out
}

// cached reads this user's brief for this contact, or one another reader wrote
// from the same input. Never one written from records this reader may not see.
func (s *Service) cached(
	ctx context.Context, userID ids.UserID, contactID ids.ContactID, fingerprint string,
) (stored, bool, error) {
	row, found, err := generatedsummary.Read(ctx, s.pool, userID, generatedsummary.ContactBrief(contactID), fingerprint)
	if err != nil || !found {
		return stored{}, false, err
	}
	out := stored{
		Fingerprint: row.Fingerprint, GeneratedAt: row.GeneratedAt,
		GeneratedBy: commonapi.WrittenBy(row.GeneratedBy),
	}
	// The WHOLE envelope, version included: unmarshalling into the sentence
	// list alone leaves Version at zero, the version check can never pass, and
	// the cache never once answers — a rewrite on every page load, invisible to
	// a build gate because nothing about the served brief looks wrong.
	if err := json.Unmarshal(row.Payload, &out); err != nil {
		// A payload this build cannot read is a cache MISS, not a failure: the
		// brief is derived content, regenerating it is cheap, and the new row
		// replaces the unreadable one.
		//nolint:nilerr // an unreadable cache entry is a miss by design; the caller regenerates
		return stored{}, false, nil
	}
	return out, true, nil
}

func (s *Service) save(ctx context.Context, userID ids.UserID, contactID ids.ContactID, brief stored) error {
	payload, err := json.Marshal(brief)
	if err != nil {
		return fmt.Errorf("encode the brief payload: %w", err)
	}
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return SaveForLiveContact(ctx, tx, userID, contactID, generatedsummary.Entry{
			Fingerprint: brief.Fingerprint,
			GeneratedAt: brief.GeneratedAt,
			GeneratedBy: string(brief.GeneratedBy),
			Payload:     payload,
		})
	})
}

// SaveForLiveContact stores a brief only while its contact is live, which
// stops a brief composed before an erasure from landing after it.
//
// Generation reads the record, waits on a model and then saves, and an
// erasure can run whole inside that wait. FOR SHARE waits on the erasure's
// row lock and reads the row again when it commits; a plain read would not.
// Erasure takes the contact before the cache, so this order cannot deadlock.
func SaveForLiveContact(
	ctx context.Context, tx pgx.Tx, userID ids.UserID, contactID ids.ContactID, brief generatedsummary.Entry,
) error {
	var live ids.UUID
	err := tx.QueryRow(ctx,
		`SELECT id FROM contact WHERE id = $1 AND archived_at IS NULL FOR SHARE`, contactID).Scan(&live)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check the contact is live before storing its brief: %w", err)
	}
	return generatedsummary.SaveTx(ctx, tx, userID, generatedsummary.ContactBrief(contactID), brief)
}

// actingUser resolves the human this brief belongs to. That the brief is
// per-user IS the security posture, so a principal with no user id has no
// brief rather than a shared one.
func actingUser(ctx context.Context) (ids.UserID, error) {
	p, ok := principal.Actor(ctx)
	if !ok || p.UserID == (ids.UUID{}) {
		return ids.UserID{}, fmt.Errorf("the relationship brief is per-user and this call carries no user: %w",
			apperrors.ErrPermissionDenied)
	}
	return ids.From[ids.UserKind](p.UserID), nil
}
