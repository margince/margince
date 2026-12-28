// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// One brief, two surfaces.
//
// There were two answers to "prepare me for this meeting": a contact read eight
// cited sections, and an agent got a separate context walk with its open tasks
// pulled forward. Both were individually reasonable, which is exactly why the
// drift went unnoticed — nobody put the two answers side by side.
//
// The mapping below is the whole crossing, so it is where the two can silently
// stop agreeing again: a section dropped, a citation flattened, a judgment
// served as a fact.

func newMeetingID() openapi_types.UUID { return openapi_types.UUID(ids.NewV7()) }

// wireBrief is a brief as the HTTP surface serves it, carrying one of each
// thing the crossing has to preserve: a plain fact, a labelled judgment, and a
// line citing two records.
func wireBrief() activitiesapi.MeetingBrief {
	assessment := commonapi.CompanyBriefSentenceNatureAssessment
	deal, activity := newMeetingID(), newMeetingID()
	return activitiesapi.MeetingBrief{
		ActivityId:  newMeetingID(),
		GeneratedAt: time.Date(2026, time.August, 22, 9, 0, 0, 0, time.UTC),
		GeneratedBy: commonapi.WrittenByDeterministic,
		Sections: []activitiesapi.MeetingBriefSection{{
			Kind: activitiesapi.MeetingBriefSectionKindHeader,
			Sentences: []commonapi.CompanyBriefSentence{{
				Text:     "Cutover review with Northwind, Mon 24 Aug 09:00 UTC.",
				Evidence: []commonapi.CompanyBriefEvidence{{EntityType: "activity", EntityId: activity}},
			}},
		}, {
			Kind: activitiesapi.MeetingBriefSectionKindDealState,
			Sentences: []commonapi.CompanyBriefSentence{{
				Text:     "The security pack is four days past its promise.",
				Nature:   &assessment,
				Evidence: []commonapi.CompanyBriefEvidence{{EntityType: "deal", EntityId: deal}, {EntityType: "activity", EntityId: activity}},
			}},
		}},
	}
}

func TestTheAgentReadsEverySectionTheContactReads(t *testing.T) {
	wire := wireBrief()
	got := AgentResult(wire)

	if len(got.Sections) != len(wire.Sections) {
		t.Fatalf("sections: agent %d, contact %d — the two surfaces would disagree about one meeting",
			len(got.Sections), len(wire.Sections))
	}
	for i, section := range wire.Sections {
		if got.Sections[i].Kind != string(section.Kind) {
			t.Errorf("section %d: agent %q, contact %q", i, got.Sections[i].Kind, section.Kind)
		}
		if len(got.Sections[i].Sentences) != len(section.Sentences) {
			t.Errorf("section %s: agent %d lines, contact %d", section.Kind,
				len(got.Sections[i].Sentences), len(section.Sentences))
		}
		for j, sentence := range section.Sentences {
			if got.Sections[i].Sentences[j].Text != sentence.Text {
				t.Errorf("section %s line %d: agent %q, contact %q", section.Kind, j,
					got.Sections[i].Sentences[j].Text, sentence.Text)
			}
		}
	}
	if got.ActivityID != ids.UUID(wire.ActivityId) {
		t.Errorf("the agent was told the brief is about %s, want %s", got.ActivityID, wire.ActivityId)
	}
	if got.GeneratedBy != string(wire.GeneratedBy) {
		t.Errorf("generated_by = %q, want %q — an agent that cannot tell a written brief from a "+
			"deterministic floor cannot weigh what it read", got.GeneratedBy, wire.GeneratedBy)
	}
}

func TestEveryCitationSurvivesTheCrossing(t *testing.T) {
	// The citations are the half an agent acts on. Prose alone would hand it
	// claims it cannot follow up, and the brief's own rule — every sentence
	// cited or dropped whole — would be silently undone at the boundary.
	got := AgentResult(wireBrief())

	risks := got.Sections[1].Sentences[0]
	if len(risks.Evidence) != 2 {
		t.Fatalf("the risk line cites %d records, want 2", len(risks.Evidence))
	}
	if risks.Evidence[0].RecordType != "deal" || risks.Evidence[1].RecordType != "activity" {
		t.Errorf("citation kinds = %q, %q; want deal then activity, in the order the line cites them",
			risks.Evidence[0].RecordType, risks.Evidence[1].RecordType)
	}
	for _, cited := range risks.Evidence {
		if cited.RecordID.IsZero() {
			t.Error("a citation crossed with no record id, which is the only part an agent can act on")
		}
	}
}

func TestAJudgmentReachesTheAgentLabelledAsOne(t *testing.T) {
	// A reading served as a record is the one error a grounding rule cannot
	// recover from downstream: the agent repeats it as something the record
	// says.
	got := AgentResult(wireBrief())

	if got.Sections[0].Sentences[0].Nature != "" {
		t.Errorf("a plain fact was labelled %q; empty is the contract's default and means fact",
			got.Sections[0].Sentences[0].Nature)
	}
	if got.Sections[1].Sentences[0].Nature != string(commonapi.CompanyBriefSentenceNatureAssessment) {
		t.Errorf("nature = %q, want %q", got.Sections[1].Sentences[0].Nature, commonapi.CompanyBriefSentenceNatureAssessment)
	}
}

func TestAWithheldDealRoomReachesTheAgent(t *testing.T) {
	wire := wireBrief()
	wire.Omitted = &[]commonapi.MeetingBriefOmission{{Source: "deal_room", Reason: "The deal room is not yours to read."}}
	got := AgentResult(wire)

	if len(got.Omitted) != 1 || got.Omitted[0].Source != "deal_room" || got.Omitted[0].Reason != "The deal room is not yours to read." {
		t.Errorf("omitted = %+v, want the withheld deal room with its reason", got.Omitted)
	}
	if AgentResult(wireBrief()).Omitted != nil {
		t.Error("a brief that leaves nothing out told the agent it did")
	}
}
