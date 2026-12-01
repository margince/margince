// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The pre-meeting brief, as the agent surface reads it.
//
// meetingbrief is a compose subpackage and agents is a module, so the edge
// between them is wired here like every other cross-module edge (ADR-0054 §9).
// What crosses is one function: assemble the brief for one meeting.
//
// It exists because there were TWO answers to "prepare me for this meeting".
// A contact read eight cited sections; an agent asking the same question got a
// separate context walk with its open tasks pulled forward, sharing no code
// with the brief. Both were individually reasonable, which is why the drift
// went unnoticed. One engine, two surfaces.

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/meetingbrief"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// meetingBriefReader binds the tool to the same service the contact page calls.
//
// Nothing about the read changes here — the service applies the caller's own
// object grants and row scope, refuses a non-meeting with not-found, and
// assembles fresh on every call because a cached brief is the one thing a
// pre-meeting read must not be. The only difference between the two surfaces
// is who is asking.
//
// It takes the SERVER's service rather than building a second one. This used to
// construct its own contact360 and its own meetingbrief.Service from the pool,
// which was one engine in name only: WithMeetingBriefWriter binds the model
// lane to the server's instance, so the human surface would have got model
// prose while the agent surface silently kept the deterministic floor —
// "one brief, both surfaces" is the rule this seam exists to hold, and two
// services is how it would have been broken without anything failing.
//
// A nil service means this role wired no brief at all; the tool then degrades
// to the assembled picture, which is what RegisterIntentTools already does.
func meetingBriefReader(service *meetingbrief.Service) agents.MeetingBriefReader {
	if service == nil {
		return nil
	}
	return func(ctx context.Context, activityID ids.UUID) (agents.MeetingBriefResult, error) {
		brief, filed, err := service.GetFiled(ctx, activityID)
		if err != nil {
			return agents.MeetingBriefResult{}, err
		}
		out := agentMeetingBrief(brief)
		out.ProjectID = filed
		return out, nil
	}
}

// agentMeetingBrief maps the wire brief into the tool surface's own shape.
//
// The citations survive the crossing, and that is the point of mapping rather
// than flattening: the brief drops any sentence whose citations do not
// resolve, so what arrives here is a set of claims each naming records the
// caller can open. Prose alone would hand an agent something it cannot act on.
func agentMeetingBrief(brief crmcontracts.MeetingBrief) agents.MeetingBriefResult {
	out := agents.MeetingBriefResult{
		ActivityID:      ids.UUID(brief.ActivityId),
		GeneratedAt:     brief.GeneratedAt.UTC().Format(time.RFC3339),
		GeneratedBy:     string(brief.GeneratedBy),
		DurationSeconds: brief.DurationSeconds,
	}
	if brief.StartsAt != nil {
		out.StartsAt = brief.StartsAt.UTC().Format(time.RFC3339)
	}
	if brief.DateOnly != nil {
		out.DateOnly = *brief.DateOnly
	}
	for _, section := range brief.Sections {
		part := agents.MeetingBriefPart{Kind: string(section.Kind)}
		for _, sentence := range section.Sentences {
			part.Sentences = append(part.Sentences, agentBriefLine(sentence))
		}
		out.Sections = append(out.Sections, part)
	}
	out.Plan = agentMeetingPlan(brief.Plan)
	return out
}

func agentBriefLine(sentence crmcontracts.CompanyBriefSentence) agents.MeetingBriefLine {
	line := agents.MeetingBriefLine{Text: sentence.Text}
	if sentence.Nature != nil {
		line.Nature = string(*sentence.Nature)
	}
	for _, cited := range sentence.Evidence {
		line.Evidence = append(line.Evidence, agents.MeetingBriefCite{
			RecordType: string(cited.EntityType),
			RecordID:   ids.UUID(cited.EntityId),
		})
	}
	return line
}

// newMeetingBriefService composes a brief for a role that has NO SERVER to
// borrow one from: the harnesses and the non-server registries built through
// NewRegistryFor, where the tool would otherwise degrade to the assembled
// picture and prep_for_meeting would answer without a brief at all.
//
// This is not the second engine the seam above refuses. That refusal is about
// one PROCESS holding two, where WithMeetingBriefWriter binds the model lane to
// the server's instance and the agent surface would silently keep the
// deterministic floor. A composition with no server has no instance to diverge
// from; this is the only one, and the api role still passes its own.
func newMeetingBriefService(db *database.DB) *meetingbrief.Service {
	contactsStore := contacts.NewStore(db)
	return meetingbrief.NewService(db.Pool(), newContact360Service(db, contactsStore), contactsStore, time.Now).
		WithEmailSummaries(activities.NewStore(db))
}

// newContact360Service composes the contact 360 for a role with no server to
// borrow it from.
func newContact360Service(db *database.DB, contactsStore *contacts.Store) *contact360.Service {
	pool := db.Pool()
	return contact360.NewService(pool, contactsStore, deals.NewStore(db, DealsInstallation()), ProjectsStore(pool),
		consent.NewStore(db),
		comms.NewStore(db, time.Now, activities.NewStore(db)),
		ai.NewFeedbackStore(db), time.Now).WithMailCoverage(mailCaptureCoverageReader(db))
}
