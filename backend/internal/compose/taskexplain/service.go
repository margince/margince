// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package taskexplain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/claims"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/contactbrief"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ActivityReader is the activities store's own gated read of one activity.
type ActivityReader interface {
	GetActivity(ctx context.Context, id ids.ActivityID, archived storekit.ArchivedFilter) (commonapi.Activity, error)
}

// Assembler is the contact page's composite read, run as the caller.
type Assembler interface {
	AssembleScoped(ctx context.Context, contactID ids.ContactID, opts contact360.AssembleOptions) (contactsapi.Contact360, error)
}

// Service writes and caches task explanations.
type Service struct {
	pool           *pgxpool.Pool
	activities     ActivityReader
	view           Assembler
	lane           Completer
	routingVersion func() string
	now            func() time.Time
	emailRows      briefevidence.Reader
}

// NewService binds the reads an explanation is written from. lane may be nil:
// the floor is then the answer.
func NewService(
	pool *pgxpool.Pool, activities ActivityReader, view Assembler, lane Completer,
	routingVersion func() string, now func() time.Time,
) *Service {
	if routingVersion == nil {
		routingVersion = func() string { return "" }
	}
	return &Service{pool: pool, activities: activities, view: view, lane: lane, routingVersion: routingVersion, now: now}
}

// WithEmailSummaries binds the reader that opens a cited message for this reader.
func (s *Service) WithEmailSummaries(reader briefevidence.Reader) *Service {
	s.emailRows = reader
	return s
}

// storedVersion is the cached payload's shape; another one reads as a miss.
const storedVersion = 1

type stored struct {
	Fingerprint string              `json:"-"`
	Version     int                 `json:"version"`
	GeneratedAt time.Time           `json:"generated_at"`
	GeneratedBy commonapi.WrittenBy `json:"generated_by"`
	Sentences   []claims.Sentence   `json:"sentences"`
}

// Get serves one task's explanation, rewriting it when its input moved.
func (s *Service) Get(ctx context.Context, taskID ids.ActivityID) (activitiesapi.TaskExplanation, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return activitiesapi.TaskExplanation{}, err
	}
	reader, err := actingUser(ctx)
	if err != nil {
		return activitiesapi.TaskExplanation{}, err
	}
	lang := identity.ReaderLanguageForPrompt(ctx, s.pool)
	in, fingerprint, err := s.read(ctx, taskID, lang)
	if err != nil {
		return activitiesapi.TaskExplanation{}, err
	}
	cached, found, err := s.cached(ctx, reader, taskID)
	if err != nil {
		return activitiesapi.TaskExplanation{}, err
	}
	if found && cached.Version == storedVersion && cached.Fingerprint == fingerprint {
		return s.wire(ctx, taskID, in, cached)
	}
	lane, withheld := ai.ReadLane(ctx, s.lane)
	sentences, by, laneFailed := Write(ai.WithSubject(ctx, taskID.Ref(), ""), lane, in, lang)
	written := stored{
		Fingerprint: fingerprint, Version: storedVersion,
		GeneratedAt: s.now().UTC(), GeneratedBy: by, Sentences: sentences,
	}
	if !laneFailed && !withheld {
		standing := func(ctx context.Context) (string, error) {
			_, current, err := s.read(ctx, taskID, lang)
			return current, err
		}
		if err := s.save(ctx, reader, taskID, written, standing); err != nil {
			return activitiesapi.TaskExplanation{}, err
		}
	}
	return s.wire(ctx, taskID, in, written)
}

// read assembles what the explanation is written from and what that
// fingerprints as. The save runs it again, so both derive it the same way.
func (s *Service) read(ctx context.Context, taskID ids.ActivityID, lang string) (Input, string, error) {
	in, err := s.assemble(ctx, taskID)
	if err != nil {
		return Input{}, "", err
	}
	fingerprint, err := Fingerprint(in, s.routingVersion(), lang)
	return in, fingerprint, err
}

// assemble reads the task, its source and its contact, each through the
// caller's own gates. A source or contact the caller may not open is left out.
func (s *Service) assemble(ctx context.Context, taskID ids.ActivityID) (Input, error) {
	task, err := s.activities.GetActivity(ctx, taskID, storekit.LiveOnly)
	if err != nil {
		return Input{}, err
	}
	if task.Kind != commonapi.ActivityKindTask {
		return Input{}, fmt.Errorf("only a task has an explanation: %w", apperrors.ErrNotFound)
	}
	in := Input{Task: FromTask(task, s.now())}
	var original commonapi.Activity
	if task.SourceActivityId != nil {
		source, err := s.activities.GetActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(*task.SourceActivityId)), storekit.IncludeArchived)
		switch {
		case err == nil:
			original = source
			in.Source, in.SourceText = FromSource(source)
		case !unreadable(err):
			return Input{}, err
		}
	}
	if contactID, ok := taskContact(task); ok {
		view, err := s.view.AssembleScoped(ctx, contactID, contact360.AssembleOptions{WrittenByHumanOnly: true})
		switch {
		case err == nil:
			if task.SourceActivityId != nil && view.Activities != nil {
				view.Activities.Data = threadReplies(original, view.Activities.Data)
				in.replies = make(map[string]bool, len(view.Activities.Data))
				for _, a := range view.Activities.Data {
					in.replies[a.Id.String()] = true
				}
			}
			relationship, err := contactbrief.ReadInput(ctx, s.pool, view, s.now().UTC())
			if err != nil {
				return Input{}, err
			}
			in.SetRelationship(relationship, task.SourceActivityId != nil)
		case !unreadable(err):
			return Input{}, err
		}
	}
	return in, nil
}

// SetRelationship keeps unrelated claims out even if the task source is unreadable.
func (in *Input) SetRelationship(relationship contactbrief.Input, sourced bool) {
	if sourced {
		relationship.Claims = nil
		relationship.Changes = nil
		relationship.Moment = nil
		if len(in.replies) == 0 {
			relationship.Recent = nil
		}
	}
	in.Relationship = &relationship
}

func threadReplies(source commonapi.Activity, rows []commonapi.Activity) []commonapi.Activity {
	if source.ThreadKey == nil || *source.ThreadKey == "" {
		return nil
	}
	var replies []commonapi.Activity
	for _, a := range rows {
		if a.ThreadKey != nil && *a.ThreadKey == *source.ThreadKey && a.Id != source.Id && a.Kind == source.Kind && a.OccurredAt.After(source.OccurredAt) {
			replies = append(replies, a)
		}
	}
	return replies
}

func unreadable(err error) bool {
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied)
}

// taskContact is the contact the task is with: its contact link, else the
// contact it offers to write to.
func taskContact(task commonapi.Activity) (ids.ContactID, bool) {
	if task.Links != nil {
		for _, link := range *task.Links {
			if link.EntityType == commonapi.ActivityLinkEntityTypeContact {
				return ids.From[ids.ContactKind](ids.UUID(link.EntityId)), true
			}
		}
	}
	if target := task.EmailTarget; target != nil && target.EntityType == commonapi.ActivityEmailTargetEntityTypeContact {
		return ids.From[ids.ContactKind](ids.UUID(target.EntityId)), true
	}
	return ids.ContactID{}, false
}

func (s *Service) wire(ctx context.Context, taskID ids.ActivityID, in Input, written stored) (activitiesapi.TaskExplanation, error) {
	out := activitiesapi.TaskExplanation{
		TaskId:      openapi_types.UUID(taskID.UUID),
		GeneratedAt: written.GeneratedAt,
		GeneratedBy: written.GeneratedBy,
		Sentences:   wireSentences(written.Sentences),
	}
	if in.Source != nil {
		for i, sentence := range written.Sentences {
			if sentence.Nature == natureFact && citesSource(sentence, in.Source.ID) && len(out.Sentences) == len(written.Sentences) {
				first := out.Sentences[i]
				copy(out.Sentences[1:], out.Sentences[:i])
				out.Sentences[0] = first
				break
			}
		}
	}
	if in.Relationship != nil && in.Relationship.OpenDeal != nil {
		deal := in.Relationship.OpenDeal
		for _, sentence := range out.Sentences {
			for i, ref := range sentence.Evidence {
				if string(ref.EntityType) == citeDeal && ref.EntityId.String() == deal.ID {
					sentence.Evidence[i].Name = &deal.Name
				}
			}
		}
	}
	if err := briefevidence.Attach(ctx, s.emailRows, briefevidence.FromSentences(out.Sentences)); err != nil {
		return activitiesapi.TaskExplanation{}, err
	}
	return out, nil
}

// wireSentences drops a whole sentence when any citation is not an id, so no
// claim stands on part of its evidence.
func wireSentences(in []claims.Sentence) []commonapi.CompanyBriefSentence {
	out := make([]commonapi.CompanyBriefSentence, 0, len(in))
	for _, sentence := range in {
		evidence := make([]commonapi.CompanyBriefEvidence, 0, len(sentence.Evidence))
		for _, cited := range sentence.Evidence {
			parsed, err := ids.Parse(cited.EntityID)
			if err != nil {
				evidence = nil
				break
			}
			evidence = append(evidence, commonapi.CompanyBriefEvidence{
				EntityId:   openapi_types.UUID(parsed),
				EntityType: commonapi.CompanyBriefEvidenceEntityType(cited.EntityType),
			})
		}
		if len(evidence) == 0 {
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

func (s *Service) cached(ctx context.Context, reader ids.UserID, taskID ids.ActivityID) (stored, bool, error) {
	row, found, err := generatedsummary.ReadTaskExplanation(ctx, s.pool, reader, taskID)
	if err != nil || !found {
		return stored{}, false, err
	}
	out := stored{Fingerprint: row.Fingerprint}
	if err := json.Unmarshal(row.Payload, &out); err != nil {
		//nolint:nilerr // an unreadable cache entry is a miss; the caller rewrites it
		return stored{}, false, nil
	}
	return out, true, nil
}

func (s *Service) save(
	ctx context.Context, reader ids.UserID, taskID ids.ActivityID, written stored, standing generatedsummary.Standing,
) error {
	payload, err := json.Marshal(written)
	if err != nil {
		return fmt.Errorf("encode the task explanation: %w", err)
	}
	return generatedsummary.SaveTaskExplanation(ctx, s.pool, reader, taskID, generatedsummary.Entry{
		Fingerprint: written.Fingerprint,
		GeneratedAt: written.GeneratedAt,
		GeneratedBy: string(written.GeneratedBy),
		Payload:     payload,
	}, standing)
}

// actingUser is the human the explanation is cached for. It is written from
// what that human may see, so a call with no user has none.
func actingUser(ctx context.Context) (ids.UserID, error) {
	p, ok := principal.Actor(ctx)
	if !ok || p.UserID == (ids.UUID{}) {
		return ids.UserID{}, fmt.Errorf("a task explanation is per reader and this call carries no user: %w",
			apperrors.ErrPermissionDenied)
	}
	return ids.From[ids.UserKind](p.UserID), nil
}

func citesSource(sentence claims.Sentence, id string) bool {
	for _, ref := range sentence.Evidence {
		if ref.EntityType == citeActivity && ref.EntityID == id {
			return true
		}
	}
	return false
}
