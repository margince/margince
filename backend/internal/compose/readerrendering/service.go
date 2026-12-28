// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package readerrendering

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const (
	renderSubject = "subject"
	renderBody    = "body"
)

// Activities is the content read a rendering is made from. It answers
// ErrNotFound for a row whose words the caller may not read.
type Activities interface {
	GetActivityContent(ctx context.Context, id ids.ActivityID, archived storekit.ArchivedFilter) (commonapi.Activity, error)
}

// Completer is the reader_rendering model lane.
type Completer = ai.Completer

// ErrNoModel is a deployment with no model bound: there is no rendering to
// fall back to.
var ErrNoModel = errors.New("readerrendering: no model is bound to render text")

// ErrTooLong is text past what one answer can carry back.
var ErrTooLong = fmt.Errorf("readerrendering: the text is longer than %d characters", MaxSourceRunes)

// Service renders one activity for one reader and writes nothing.
type Service struct {
	pool       *pgxpool.Pool
	activities Activities
	lane       Completer
	now        func() time.Time
}

// NewService binds the rendering to the content read, with no model lane
// until WithLane binds one.
func NewService(pool *pgxpool.Pool, activities Activities, now func() time.Time) *Service {
	return &Service{pool: pool, activities: activities, now: now}
}

// WithLane binds the reader_rendering lane.
func (s *Service) WithLane(lane Completer) *Service {
	s.lane = lane
	return s
}

// Render shows one activity in the reader's language. locale is the language
// the client asked for, nil for the reader's own.
func (s *Service) Render(ctx context.Context, id ids.ActivityID, locale *string) (activitiesapi.ActivityReaderRendering, error) {
	return s.RenderPart(ctx, id, locale, nil, nil)
}

// RenderPart admits automatic prose rendering only for a verified source component.
func (s *Service) RenderPart(ctx context.Context, id ids.ActivityID, locale, part *string, expected *int64) (activitiesapi.ActivityReaderRendering, error) {
	// A reading aid for the member at the screen; an agent reads the original.
	if err := auth.RequireHuman(ctx); err != nil {
		return activitiesapi.ActivityReaderRendering{}, err
	}
	activity, err := s.loadSelection(ctx, id, part, expected)
	if err != nil {
		return activitiesapi.ActivityReaderRendering{}, err
	}
	in, err := s.input(ctx, selectedActivity(activity, part), locale)
	if err != nil {
		return activitiesapi.ActivityReaderRendering{}, err
	}
	// Before either answer: text past the limit is refused even when it is
	// already in the reader's language, so the two paths cannot disagree.
	if in.TooLong() {
		return activitiesapi.ActivityReaderRendering{}, ErrTooLong
	}
	out := activitiesapi.ActivityReaderRendering{
		ActivityId:     activity.Id,
		SourceLanguage: sourceLanguage(in.Source),
		TargetLanguage: activitiesapi.ActivityReaderRenderingTargetLanguage(in.Target),
		GeneratedAt:    s.now().UTC(),
	}
	if activity.Version != nil {
		version := int64(*activity.Version)
		out.SourceVersion = &version
	}
	if part != nil {
		selected := activitiesapi.ActivityReaderRenderingPart(*part)
		out.Part = &selected
	}
	if in.Source == in.Target {
		return unchanged(out, in), nil
	}
	if s.lane == nil {
		return activitiesapi.ActivityReaderRendering{}, ErrNoModel
	}
	res, err := ai.Ask(ai.WithSubject(ctx, id.Ref(), in.Subject), s.lane, Request(in), func(raw string) error {
		reply, err := Parse(raw)
		if err != nil {
			return err
		}
		return Check(in, reply)
	})
	if err != nil {
		return activitiesapi.ActivityReaderRendering{}, err
	}
	// Judged again: a lane that cannot re-ask hands back the reply unchecked.
	reply, err := Parse(res.Text)
	if err == nil {
		err = Check(in, reply)
	}
	if err != nil {
		return activitiesapi.ActivityReaderRendering{}, fmt.Errorf("%w: %w", ai.ErrOutputRejected, err)
	}
	if err := s.stillReadable(ctx, activity, part); err != nil {
		return activitiesapi.ActivityReaderRendering{}, err
	}
	out.ModelUsed = &res.ServedModel
	if reply.AlreadyInTarget {
		return unchanged(out, in), nil
	}
	out.Subject, out.Body = present(reply.Subject), present(reply.Body)
	return out, nil
}

func (s *Service) loadSelection(ctx context.Context, id ids.ActivityID, part *string, expected *int64) (commonapi.Activity, error) {
	activity, err := s.activities.GetActivityContent(ctx, id, storekit.LiveOnly)
	if err != nil {
		return commonapi.Activity{}, err
	}
	if expected != nil && (activity.Version == nil || int64(*activity.Version) != *expected) {
		return commonapi.Activity{}, apperrors.ErrVersionSkew
	}
	if part != nil {
		if expected == nil {
			return commonapi.Activity{}, apperrors.ErrVersionSkew
		}
		if *part != renderSubject && *part != renderBody {
			return commonapi.Activity{}, apperrors.ErrNotFound
		}
		if !generatedPart(activity, *part) {
			return commonapi.Activity{}, apperrors.ErrNotFound
		}
	}
	return activity, nil
}

// input is the text a reader sees and the two languages, or ErrNotFound for a
// row with no words to render.
func (s *Service) input(ctx context.Context, activity commonapi.Activity, locale *string) (Input, error) {
	withheld := activity.ContentState != nil && *activity.ContentState == commonapi.ActivityContentStateWithheld
	if withheld || !rendersKind(activity.Kind) {
		return Input{}, apperrors.ErrNotFound
	}
	in := Input{Subject: strings.TrimSpace(optional.OrEmpty(activity.Subject)), Body: ReadableBody(activity.Kind, optional.OrEmpty(activity.Body))}
	if in.Subject == "" && in.Body == "" {
		return Input{}, apperrors.ErrNotFound
	}
	in.Target = s.target(ctx, locale)
	// The text as it stands wins over a stored label, which an older writer may
	// have read from other words. The label decides only where detection cannot.
	in.Source = textlang.OfMessage(in.Body, in.Subject)
	if in.Source == textlang.Unknown && activity.Language != nil && textlang.Known(string(*activity.Language)) {
		in.Source = textlang.Lang(*activity.Language)
	}
	return in, nil
}

// stillReadable reads the activity again after the model answered. A row the
// caller lost, archived or held meanwhile, or whose words changed, answers
// ErrNotFound. Else the rendering would show text the caller may no longer
// read, or words nobody wrote.
func (s *Service) stillReadable(ctx context.Context, before commonapi.Activity, part *string) error {
	after, err := s.activities.GetActivityContent(ctx, ids.From[ids.ActivityKind](ids.UUID(before.Id)), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	withheld := after.ContentState != nil && *after.ContentState == commonapi.ActivityContentStateWithheld
	if withheld || (part != nil && !generatedPart(after, *part)) || optional.OrEmpty(after.Subject) != optional.OrEmpty(before.Subject) || optional.OrEmpty(after.Body) != optional.OrEmpty(before.Body) ||
		!sameVersion(after.Version, before.Version) {
		return apperrors.ErrNotFound
	}
	return nil
}

func sameVersion(a, b *commonapi.RowVersion) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// ReadableBody is the text of an activity a rendering is made from. A mail
// loses its quoted history, which is somebody else's earlier message.
func ReadableBody(kind commonapi.ActivityKind, body string) string {
	body = strings.TrimSpace(body)
	if kind == commonapi.ActivityKindEmail {
		return textlang.CurrentMessage(body)
	}
	return body
}

// target is the language asked for, else the reader's own.
func (s *Service) target(ctx context.Context, locale *string) textlang.Lang {
	if locale != nil && textlang.Known(*locale) {
		return textlang.Lang(*locale)
	}
	return textlang.Lang(identity.ReaderLanguageForPrompt(ctx, s.pool))
}

// rendersKind names the kinds a member writes words into.
func rendersKind(kind commonapi.ActivityKind) bool {
	switch kind {
	case commonapi.ActivityKindNote, commonapi.ActivityKindEmail,
		commonapi.ActivityKindMeeting, commonapi.ActivityKindCall, commonapi.ActivityKindTask:
		return true
	default:
		return false
	}
}

// unchanged answers the original text, marked as already in the target.
func unchanged(out activitiesapi.ActivityReaderRendering, in Input) activitiesapi.ActivityReaderRendering {
	out.Unchanged = true
	out.Subject, out.Body = present(in.Subject), present(in.Body)
	return out
}

func sourceLanguage(lang textlang.Lang) *activitiesapi.ActivityReaderRenderingSourceLanguage {
	if lang == textlang.Unknown {
		return nil
	}
	out := activitiesapi.ActivityReaderRenderingSourceLanguage(lang)
	return &out
}

// present is nil for text the activity does not have, so the wire says null
// rather than an empty string somebody wrote.
func present(text string) *string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return &text
}

func generatedPart(activity commonapi.Activity, part string) bool {
	if activity.SystemDisplay == nil || activity.SystemDisplay.GeneratedParts == nil {
		return false
	}
	for _, known := range *activity.SystemDisplay.GeneratedParts {
		if string(known) == part {
			return true
		}
	}
	return false
}

func selectedActivity(activity commonapi.Activity, part *string) commonapi.Activity {
	if part == nil {
		return activity
	}
	if *part == renderSubject {
		activity.Body = nil
	} else {
		activity.Subject = nil
	}
	activity.Language = nil
	return activity
}
