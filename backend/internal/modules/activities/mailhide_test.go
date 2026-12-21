// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestMailHideSelectorNamesOneScope(t *testing.T) {
	arg := func(any) int { return 1 }
	for name, sel := range map[string]MailHideSelect{
		"none":       {},
		"two":        {Sender: "a@b.example", Domain: "b.example"},
		"bad":        {Sender: "nobody"},
		"bad domain": {Domain: "local"},
	} {
		if _, err := sel.selector("a", arg); err != apperrors.ErrInvalidArgument {
			t.Errorf("%s: err = %v, want invalid argument", name, err)
		}
	}
	sql, err := MailHideSelect{Domain: "@Acme.example"}.selector("a", arg)
	if err != nil || !strings.Contains(sql, "address_domain_folded") {
		t.Errorf("domain selector = %q, %v", sql, err)
	}
}

func TestMailHideDigestChangesWithProtection(t *testing.T) {
	open := []MailThread{{ThreadKey: "b"}, {ThreadKey: "a"}}
	same := []MailThread{{ThreadKey: "a"}, {ThreadKey: "b"}}
	if MailHideDigest(false, MailHideScopeSender, open) != MailHideDigest(false, MailHideScopeSender, same) {
		t.Error("digest depends on page order")
	}
	protected := []MailThread{{ThreadKey: "a", Protected: true}, {ThreadKey: "b"}}
	if MailHideDigest(false, MailHideScopeSender, open) == MailHideDigest(false, MailHideScopeSender, protected) {
		t.Error("digest ignores a protection change")
	}
	if MailHideDigest(false, MailHideScopeSender, open) == MailHideDigest(true, MailHideScopeSender, open) {
		t.Error("digest ignores the action")
	}
}
