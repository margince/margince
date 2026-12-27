// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func splitFixture(t *testing.T, name string) Split {
	t.Helper()
	out, err := SplitItems(fixture(t, name))
	if err != nil {
		t.Fatalf("SplitItems(%s): %v", name, err)
	}
	return out
}

func TestSplitItemsKeepsTheGoodItemsOfAMixedBatch(t *testing.T) {
	out := splitFixture(t, "mixed_batch.json")
	var keys []string
	for _, item := range out.Items {
		keys = append(keys, item.PhoneNumberID+" "+item.Key)
	}
	want := []string{"PNID1 inbound:wamid.OK1", "PNID1 inbound:wamid.OK2", "PNID2 outbound:wamid.ECHO3"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("items = %v, want %v", keys, want)
	}
	var paths []string
	for _, e := range out.Errors {
		paths = append(paths, e.Path)
		if !errors.Is(e.Err, ErrMalformedItem) {
			t.Errorf("item error %s cause = %v", e.Path, e.Err)
		}
	}
	wantPaths := []string{
		"entry[0].changes[0].value.messages[1]",
		"entry[0].changes[0].value.messages[2]",
		"entry[0].changes[2].value",
		"entry[1]",
	}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Errorf("error paths = %v, want %v", paths, wantPaths)
	}
	if len(out.UnhandledFields) != 3 {
		t.Errorf("unhandled = %v, want 3 fields", out.UnhandledFields)
	}
}

func TestSplitItemBodyDecodesToTheSameMessage(t *testing.T) {
	whole := decodeFixture(t, "inbound_text.json")
	out := splitFixture(t, "inbound_text.json")
	if len(out.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(out.Items))
	}
	again, err := Decode(out.Items[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Messages, whole.Messages) {
		t.Errorf("decoded item = %+v, want %+v", again.Messages, whole.Messages)
	}
}

func TestSplitStatusKeysSeparateTheStatesOfOneMessage(t *testing.T) {
	out := splitFixture(t, "statuses.json")
	var keys []string
	for _, item := range out.Items {
		keys = append(keys, item.Key)
		again, err := Decode(item.Body)
		if err != nil || len(again.Statuses) != 1 {
			t.Fatalf("item %s decodes to %+v, %v", item.Key, again, err)
		}
		// The receiver trusts an item only under the account its number was
		// connected with, so a status names its entry's account as a message does.
		if !item.Status || item.WABAID == "" {
			t.Errorf("item %s: status=%v account=%q, want a status naming its account", item.Key, item.Status, item.WABAID)
		}
	}
	want := []string{"status:wamid.OUT1:delivered", "status:wamid.OUT2:failed"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
}

func TestSplitItemKeepsOnlyTheCustomersContact(t *testing.T) {
	body := `{"object":"whatsapp_business_account","entry":[{"id":"W","changes":[{"field":"messages","value":{
	"metadata":{"display_phone_number":"1","phone_number_id":"P"},
	"contacts":[{"profile":{"name":"Ada"},"wa_id":"491701234567"},{"profile":{"name":"Bob"},"wa_id":"4930999"}],
	"messages":[{"from":"491701234567","id":"wamid.A","timestamp":"1764000300","type":"text","text":{"body":"hi"}}]}}]}]}`
	out, err := SplitItems([]byte(body))
	if err != nil || len(out.Items) != 1 {
		t.Fatalf("SplitItems = %+v, %v", out, err)
	}
	stored := string(out.Items[0].Body)
	if !strings.Contains(stored, "Ada") || strings.Contains(stored, "Bob") || strings.Contains(stored, "4930999") {
		t.Errorf("stored item = %s, want Ada's contact only", stored)
	}
}

func TestSplitItemNamesThePhoneOfABSUIDOnlyMessageFromItsContact(t *testing.T) {
	body := `{"object":"whatsapp_business_account","entry":[{"id":"W","changes":[{"field":"messages","value":{
	"metadata":{"display_phone_number":"1","phone_number_id":"P"},
	"contacts":[{"profile":{"name":"Decoy"},"user_id":"OTHER"},{"profile":{"name":"Ada"},"wa_id":"+491701234567","user_id":"BSUID.A"}],
	"messages":[{"from_user_id":"BSUID.A","id":"wamid.A","timestamp":"1764000300","type":"text","text":{"body":"hi"}}]}}]}]}`
	out, err := SplitItems([]byte(body))
	if err != nil || len(out.Items) != 1 {
		t.Fatalf("SplitItems = %+v, %v", out, err)
	}
	want := []Identity{{UserID: "491701234567"}, {Scope: "W", UserID: "BSUID.A"}}
	if got := out.Items[0].Identities; !reflect.DeepEqual(got, want) {
		t.Errorf("identities = %v, want %v", got, want)
	}
	if stored := string(out.Items[0].Body); !strings.Contains(stored, "Ada") || strings.Contains(stored, "Decoy") {
		t.Errorf("stored item = %s, want Ada's contact only", stored)
	}
}

// A repeated metadata or contacts key leaves the typed read holding fields the
// stored bytes lack. An item must be accepted only as its stored body reads.
func TestSplitItemsReadsAnItemAsItsStoredBodyDoes(t *testing.T) {
	const head = `{"object":"whatsapp_business_account","entry":[{"id":"W","changes":[{"field":"messages","value":{`
	const tail = `"messages":[{"from":"222","id":"wamid.A","timestamp":"1764000300","type":"text","text":{"body":"hi"}}]}}]}]}`
	t.Run("a repeated metadata key", func(t *testing.T) {
		out, err := SplitItems([]byte(head + `"metadata":{"phone_number_id":"P"},"metadata":{"display_phone_number":"1"},` + tail))
		if err != nil || len(out.Items) != 0 || len(out.Errors) != 1 {
			t.Fatalf("items = %d, errors = %d, err = %v, want the item refused", len(out.Items), len(out.Errors), err)
		}
	})
	t.Run("a repeated contacts key", func(t *testing.T) {
		out, err := SplitItems([]byte(head + `"metadata":{"phone_number_id":"P"},` +
			`"contacts":[{"wa_id":"111","user_id":"A"}],"contacts":[{"wa_id":"222"}],` + tail))
		if err != nil || len(out.Items) != 1 {
			t.Fatalf("SplitItems = %+v, %v", out, err)
		}
		if got, want := out.Items[0].Identities, []Identity{{UserID: "222"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("identities = %v, want %v", got, want)
		}
	})
}

// A batch of n messages from n contacts must cost a fixed amount of work per
// message. Reading the whole contacts array again for every message would cost n
// times n, which the allocation count shows long before the time does.
func TestSplitItemsCostsTheSamePerMessageHoweverManyContactsTheBatchHolds(t *testing.T) {
	const n = 2000
	var contacts, messages []string
	for i := range n {
		contacts = append(contacts, fmt.Sprintf(`{"profile":{"name":"C%d"},"wa_id":"4917%07d"}`, i, i))
		messages = append(messages, fmt.Sprintf(`{"from":"4917%07d","id":"wamid.%d","timestamp":"1764000300","type":"text","text":{"body":"hi"}}`, i, i))
	}
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"W","changes":[{"field":"messages","value":{` +
		`"metadata":{"display_phone_number":"1","phone_number_id":"P"},"contacts":[` + strings.Join(contacts, ",") +
		`],"messages":[` + strings.Join(messages, ",") + `]}}]}]}`)

	var out Split
	allocs := testing.AllocsPerRun(1, func() {
		var err error
		if out, err = SplitItems(body); err != nil {
			t.Fatal(err)
		}
	})
	if len(out.Items) != n || len(out.Errors) != 0 {
		t.Fatalf("items = %d, errors = %d, want %d items", len(out.Items), len(out.Errors), n)
	}
	if perMessage := allocs / n; perMessage > 100 {
		t.Errorf("%.0f allocations per message, want a count that does not grow with the %d contacts", perMessage, n)
	}
	for i, item := range out.Items {
		stored := string(item.Body)
		if !strings.Contains(stored, fmt.Sprintf(`"name":"C%d"`, i)) || strings.Count(stored, `"wa_id"`) != 1 {
			t.Fatalf("item %d stored %s, want its own contact only", i, stored)
		}
	}
}

func TestSplitItemsRejectsAnotherPayload(t *testing.T) {
	for _, body := range []string{`{"object":"page","entry":[]}`, `nope`} {
		if _, err := SplitItems([]byte(body)); !errors.Is(err, ErrMalformedPayload) {
			t.Errorf("SplitItems(%q) error = %v, want ErrMalformedPayload", body, err)
		}
	}
}

func TestCustomerIdentityPrefersThePhoneAndScopesABSUID(t *testing.T) {
	cases := []struct {
		name              string
		msg               Message
		wantScope, wantID string
	}{
		{"phone", Message{WABAID: "W", CounterpartyPhone: "4917", CounterpartyUserID: "B"}, "", "4917"},
		{"bsuid only", Message{WABAID: "W", CounterpartyUserID: "B"}, "W", "B"},
		{"neither", Message{WABAID: "W"}, "", ""},
	}
	for _, tc := range cases {
		if scope, id := CustomerIdentity(tc.msg); scope != tc.wantScope || id != tc.wantID {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", tc.name, scope, id, tc.wantScope, tc.wantID)
		}
	}
}

func TestAChangeWhoseRepeatedPartsAreOversizedCutsNoItem(t *testing.T) {
	long := strings.Repeat("a", maxRepeatedBytes+1)
	for name, body := range map[string]string{
		"metadata":   `{"object":"whatsapp_business_account","entry":[{"id":"w","changes":[{"field":"messages","value":{"metadata":{"p":"` + long + `"},"statuses":[{"id":"a","status":"sent","timestamp":"1"}]}}]}]}`,
		"account id": `{"object":"whatsapp_business_account","entry":[{"id":"` + long + `","changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"P"},"statuses":[{"id":"a","status":"sent","timestamp":"1"}]}}]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			out, err := SplitItems([]byte(body))
			if err != nil || len(out.Items) != 0 || len(out.Errors) != 1 {
				t.Fatalf("SplitItems = %d items, %d errors, %v; want 0, 1, nil", len(out.Items), len(out.Errors), err)
			}
		})
	}
}

func TestNamedNumbersListsEachNumberWithItemsOnce(t *testing.T) {
	change := func(number, items string) string {
		return `{"field":"messages","value":{"metadata":{"phone_number_id":"` + number + `"},` + items + `}}`
	}
	body := `{"object":"whatsapp_business_account","entry":[{"id":"w","changes":[` +
		change("P", `"messages":[{},{}]`) + `,` + change("P", `"statuses":[{}]`) + `,` + change("Q", `"messages":[]`) + `]}]}`
	got := NamedNumbers([]byte(body))
	if want := []Named{{PhoneNumberID: "P", WABAID: "w"}}; !slices.Equal(got, want) {
		t.Fatalf("NamedNumbers = %+v, want %+v", got, want)
	}
	if got := NamedNumbers([]byte(`{"object":"page"}`)); len(got) != 0 {
		t.Fatalf("NamedNumbers of another payload = %+v, want none", got)
	}
}
