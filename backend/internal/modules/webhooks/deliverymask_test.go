// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
)

func TestWithheldKeysLeaveTheEventDataAtAnyDepth(t *testing.T) {
	const data = `{"changed_fields":{"amount_minor":1,"currency":"EUR","name":"n","products":[{"known_amount_minor":2,"kind":"k"}]},"fx_rate_to_base":"1"}`
	for name, tc := range map[string]struct {
		subject, field, want string
	}{
		"amount on a deal":   {"deal", fieldmask.DealAmountMinor, `{"changed_fields":{"name":"n","products":[{"kind":"k"}]}}`},
		"currency on a deal": {"deal", fieldmask.DealCurrency, `{"changed_fields":{"amount_minor":1,"name":"n","products":[{"known_amount_minor":2,"kind":"k"}]}}`},
		"amount on an offer": {"offer", fieldmask.DealAmountMinor, `{"changed_fields":{"currency":"EUR","name":"n","products":[{"kind":"k"}]}}`},
		"a reference masked": {"deal", fieldmask.DealCompanyID, data},
	} {
		var node any
		if err := json.Unmarshal([]byte(data), &node); err != nil {
			t.Fatal(err)
		}
		dropWithheld(node, tc.subject, fieldmask.Withheld(fieldmask.Deal, []string{tc.field}))
		got, err := json.Marshal(node)
		if err != nil {
			t.Fatal(err)
		}
		var want any
		if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
			t.Fatal(err)
		}
		wantJSON, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(wantJSON) {
			t.Errorf("%s: %s, want %s", name, got, wantJSON)
		}
	}
}
