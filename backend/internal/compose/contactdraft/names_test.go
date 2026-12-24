// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/contactdraft"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	formal   = crmcontracts.ContactGreetingRegisterFormal
	familiar = crmcontracts.ContactGreetingRegisterFamiliar
)

// draftBody is the German draft to one contact, whose stored register decides how it opens.
func draftBody(t *testing.T, lane contactdraft.Completer, contact crmcontracts.Contact, register crmcontracts.ContactGreetingRegister) string {
	t.Helper()
	id, addressed := contactAt("weiss@customer.test")
	addressed.FullName, addressed.FirstName, addressed.LastName = contact.FullName, contact.FirstName, contact.LastName
	addressed.Salutation, addressed.GreetingRegister = contact.Salutation, &register
	draft, _, err := contactdraft.NewService(pathContact{addressed}, lane).
		Draft(humanCaller(), id, contactdraft.Request{Language: textlang.German})
	if err != nil {
		t.Fatalf("drafting: %v", err)
	}
	return draft.Body
}

func opening(body string) string {
	line, _, _ := strings.Cut(body, "\n")
	return line
}

func TestAContactDraftNeverGreetsATitleAsAFirstName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ full, familiar, formal string }{
		{"Dr. Weiss", "Guten Tag,", "Guten Tag Dr. Weiss,"},
		{"Dr Weiss", "Guten Tag,", "Guten Tag Dr Weiss,"},
		{"Dr. Anne Weiss", "Hallo Anne,", "Guten Tag Dr. Anne Weiss,"},
		{"Prof. Dr. Weiss", "Guten Tag,", "Guten Tag Prof. Dr. Weiss,"},
		{"Dr. van Dijk", "Guten Tag,", "Guten Tag Dr. van Dijk,"},
		{"van Dijk", "Guten Tag,", "Guten Tag van Dijk,"},
		{"Dr med Weiss", "Guten Tag,", "Guten Tag Dr med Weiss,"},
		{"Dr. van der Meer", "Guten Tag,", "Guten Tag Dr. van der Meer,"},
		{"Dr. von und zu Weiss", "Guten Tag,", "Guten Tag Dr. von und zu Weiss,"},
		{"Dr. Anne van Dijk", "Hallo Anne,", "Guten Tag Dr. Anne van Dijk,"},
		{"Mag Olsen", "Hallo Mag,", "Guten Tag Mag Olsen,"},
		{"Mag. Olsen", "Guten Tag,", "Guten Tag Mag. Olsen,"},
		{"Dr. Anna Maria Weber", "Hallo Anna Maria Weber,", "Guten Tag Dr. Anna Maria Weber,"},
		{"Lê Thị Mai", "Hallo Lê Thị Mai,", "Hallo Lê Thị Mai,"},
		{"Dr.", "Guten Tag,", "Guten Tag,"},
	} {
		contact := contactNamed(tc.full, nil, nil)
		if got := opening(draftBody(t, nil, contact, familiar)); got != tc.familiar {
			t.Errorf("%q, familiar: opens %q, want %q", tc.full, got, tc.familiar)
		}
		if got := opening(draftBody(t, nil, contact, formal)); got != tc.formal {
			t.Errorf("%q, formal: opens %q, want %q", tc.full, got, tc.formal)
		}
	}
}

func TestAStoredNameWinsOverTheSplitOfATitledName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		full             string
		first, last      *string
		familiar, formal string
	}{
		{"Dr. Weiss", new("Anne"), new("Weiss"), "Hallo Anne,", "Guten Tag Anne Weiss,"},
		{"Dr. Weiss", nil, new("Weiss"), "Guten Tag,", "Guten Tag Dr. Weiss,"},
		{"Prof Dr Weiss", new("Dr"), new("Weiss"), "Guten Tag,", "Guten Tag Prof Dr Weiss,"},
		{"Anne Weiss", new("Dr. Anne"), new("Weiss"), "Hallo Anne,", "Guten Tag Dr. Anne Weiss,"},
	} {
		contact := contactNamed(tc.full, tc.first, tc.last)
		if got := opening(draftBody(t, nil, contact, familiar)); got != tc.familiar {
			t.Errorf("%q, familiar: opens %q, want %q", tc.full, got, tc.familiar)
		}
		if got := opening(draftBody(t, nil, contact, formal)); got != tc.formal {
			t.Errorf("%q, formal: opens %q, want %q", tc.full, got, tc.formal)
		}
	}
}

func TestAChosenSalutationTakesTheSurnameAfterATitle(t *testing.T) {
	t.Parallel()
	contact := contactNamed("Dr. Weiss", nil, nil)
	contact.Salutation = new(crmcontracts.SalutationMs)
	if got := opening(draftBody(t, nil, contact, formal)); got != "Sehr geehrte Frau Weiss," {
		t.Errorf("opens %q, want the salutation and the surname", got)
	}
}

// answeringLane gives one fixed answer and keeps what it was asked.
type answeringLane struct {
	promptTap
	answer string
}

func (l *answeringLane) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	_, err := l.promptTap.Complete(ctx, req)
	return model.Response{Text: l.answer}, err
}

func TestAModelGreetingToATitledContactIsHeldToTheirNames(t *testing.T) {
	t.Parallel()
	const message = "wie besprochen melde ich mich zu den offenen Punkten."
	for _, tc := range []struct {
		register       crmcontracts.ContactGreetingRegister
		greeting, want string
	}{
		{formal, "Guten Tag Dr. Weiss,", "Guten Tag Dr. Weiss,"},
		{familiar, "Hallo Dr.,", "Guten Tag,"},
	} {
		answer, err := json.Marshal(map[string]string{"subject": "Offene Punkte", "body": tc.greeting + "\n\n" + message})
		if err != nil {
			t.Fatal(err)
		}
		lane := &answeringLane{answer: string(answer)}
		if got := draftBody(t, lane, contactNamed("Dr. Weiss", nil, nil), tc.register); got != tc.want+"\n\n"+message {
			t.Errorf("%s: %q was served as %q, want it to open %q", tc.register, tc.greeting, got, tc.want)
		}
		if asked := strings.Join(lane.asked, "\n"); !strings.Contains(asked, `"first_name":""`) {
			t.Errorf("%s: the model was not told there is no first name: %s", tc.register, asked)
		}
	}
}
