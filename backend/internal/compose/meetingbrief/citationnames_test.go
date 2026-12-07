// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestTheWordForAnUnknownConversationKindCoversEveryLanguage(t *testing.T) {
	langcopytest.Census(t, map[string]langcopy.Phrase{"unknownKindWord": unknownKindWord})
}

// Every citation reads as the record it is. A chat message has no subject, so
// it is named by its kind and day; a contact and a deal by their names. A chip
// reading "activity" or "contact" told the reader nothing.
func TestEveryCitationIsNamedForTheReader(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	in.Deal = &DealIn{ID: dealID, Name: "newgen staffing"}
	cite := func(kind crmcontracts.CompanyBriefEvidenceEntityType, id string) *crmcontracts.CompanyBriefEvidence {
		return &crmcontracts.CompanyBriefEvidence{EntityType: kind, EntityId: openapi_types.UUID(ids.MustParse(id))}
	}
	message := cite(crmcontracts.CompanyBriefEvidenceEntityTypeActivity, messageID)
	meeting := cite(crmcontracts.CompanyBriefEvidenceEntityTypeActivity, meetingID)
	contact := cite(crmcontracts.CompanyBriefEvidenceEntityTypeContact, contactID)
	deal := cite(crmcontracts.CompanyBriefEvidenceEntityTypeDeal, dealID)
	nameCitations([]*crmcontracts.CompanyBriefEvidence{message, meeting, contact, deal}, in)

	for label, want := range map[*crmcontracts.CompanyBriefEvidence]string{
		message: "Message, 09/08/2026",
		meeting: "Call with Lars Jankowfsky",
		contact: "Daniel Terwersche",
		deal:    "newgen staffing",
	} {
		if label.Name == nil || *label.Name != want {
			t.Errorf("a %s citation is named %v, want %q", label.EntityType, label.Name, want)
		}
	}

	german := in
	german.Language = "de"
	unnamed := cite(crmcontracts.CompanyBriefEvidenceEntityTypeActivity, messageID)
	nameCitations([]*crmcontracts.CompanyBriefEvidence{unnamed}, german)
	if unnamed.Name == nil || !strings.HasPrefix(*unnamed.Name, "Nachricht, ") {
		t.Errorf("a German brief names a message %v, want it in German", unnamed.Name)
	}

	// A cited task and meeting read with the kind words the rest of the brief uses.
	for _, tc := range []struct{ kind, language, want string }{
		{"task", "en", "Task, "}, {"task", "de", "Aufgabe, "}, {"meeting", "de", "Besprechung, "},
	} {
		kinded := in
		kinded.Language = tc.language
		kinded.History = []HistoryIn{{ID: messageID, Kind: tc.kind, At: at(9)}}
		kinded.Excerpts = nil
		named := cite(crmcontracts.CompanyBriefEvidenceEntityTypeActivity, messageID)
		nameCitations([]*crmcontracts.CompanyBriefEvidence{named}, kinded)
		if named.Name == nil || !strings.HasPrefix(*named.Name, tc.want) {
			t.Errorf("a cited %s in %s is named %v, want it to start %q", tc.kind, tc.language, named.Name, tc.want)
		}
	}

	// A row logged by day keeps its day in the name.
	dayOnly := in
	dayOnly.History = []HistoryIn{{ID: messageID, Kind: "message", At: at(9), DateOnly: true}}
	logged := cite(crmcontracts.CompanyBriefEvidenceEntityTypeActivity, messageID)
	nameCitations([]*crmcontracts.CompanyBriefEvidence{logged}, dayOnly)
	if logged.Name == nil || *logged.Name != "Message, 09/08/2026" {
		t.Errorf("a day-only message is named %v, want its kind and day", logged.Name)
	}
}
