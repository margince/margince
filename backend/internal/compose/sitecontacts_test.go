// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// The site-lead identity contract: the cross-read natural key is company +
// normalized name (+ published email), stable across page moves and
// reflow. The published-only contacts GATE rules live with the corpus gate
// (sitecorpusread_test.go).

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestSiteLeadSourceIDIsCompanyStableAcrossPagesAndNameReflow(t *testing.T) {
	company := ids.NewV7()
	// The key is the COMPANY + name, not the page: the same contact found on
	// /team or /about, or after a re-crawl moved the page, is one lead.
	teamPage := siteLeadSourceID(company, "Anna Muster", "")
	aboutPage := siteLeadSourceID(company, "  anna   MUSTER ", "")
	if teamPage != aboutPage {
		t.Fatal("the lead natural key changed on a whitespace/case reflow, or across pages of the same site")
	}
	if teamPage == siteLeadSourceID(ids.NewV7(), "Anna Muster", "") {
		t.Fatal("the same name at two companies collapsed to one lead key")
	}
	if siteLeadSourceID(company, "Anna Muster", "anna1@acme.example") ==
		siteLeadSourceID(company, "Anna Muster", "anna2@acme.example") {
		t.Fatal("two contacts sharing a name but not an email share one key")
	}
	if teamPage == siteLeadSourceID(company, "Bernd Beispiel", "") {
		t.Fatal("two different contacts share one lead natural key")
	}
	if strings.Contains(teamPage, "@") || len(teamPage) != 64 {
		t.Fatalf("source id = %q, want a bare sha256 hex digest (no PII in the key)", teamPage)
	}
}

// Stored leads carry ids hashed from the name key from before a dash read as a
// space. A crawl that hashed the new key would mint each hyphenated contact again.
func TestSiteLeadSourceIDKeepsTheStoredKeyForAHyphenatedName(t *testing.T) {
	const stored = "ca922ea13b0c09bd4eeda252305881a5336a1d808e2a6259e86cb274a0033cf2"
	company := ids.MustParse("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	if got := siteLeadSourceID(company, "Karl-Heinz Fischer", ""); got != stored {
		t.Errorf("source id for Karl-Heinz Fischer = %s, want the stored %s", got, stored)
	}
	if siteContactIdentity("Karl-Heinz Fischer", "") != siteContactIdentity("Karl Heinz Fischer", "") {
		t.Error("the read's own fold stopped reading a dash as a space")
	}
}

// The two dimensions a contact key has to fold. A key that has one and not the
// other still mints a duplicate lead.
func TestSiteLeadSourceIDFoldsTheDACHPairAndReflowedWhitespace(t *testing.T) {
	company := ids.NewV7()
	for _, c := range []struct {
		what  string
		left  string
		right string
	}{
		// strings.ToLower leaves ß alone, so a casefold-only key mints a
		// second lead for the pair the DACH market prints daily.
		{"a full Unicode fold", "Straße Müller", "STRASSE MULLER"},
		// A page that reflows a name across a line break prints the same
		// contact; a key that keeps the second space mints them again.
		{"an internal-whitespace collapse", "Anna Muster", "Anna  Muster"},
	} {
		if siteLeadSourceID(company, c.left, "") != siteLeadSourceID(company, c.right, "") {
			t.Errorf("%q and %q took two lead keys — the key lost %s", c.left, c.right, c.what)
		}
	}
}

// The identity every step of a site read folds on is name plus address. Two
// colleagues whose names differ only by an accent are two published contacts.
func TestSiteContactIdentityKeepsTwoContactsTheAddressesTellApart(t *testing.T) {
	// The contact key unaccents, which is what makes one contact spelled two
	// ways one contact — and exactly why the address has to be part of this.
	if contacts.NormalizeContactName("José Silva") != contacts.NormalizeContactName("Jose Silva") {
		t.Fatal("the contact key stopped unaccenting, so this test no longer plants the case it was written for")
	}
	if siteContactIdentity("José Silva", "jose@acme.example") ==
		siteContactIdentity("Jose Silva", "silva@acme.example") {
		t.Error("two published contacts with different printed addresses folded into one — the page lane " +
			"discards one of them before the lead key can tell them apart")
	}
	if siteContactIdentity("José Silva", "jose@acme.example") !=
		siteContactIdentity("Jose Silva", "  JOSE@acme.example ") {
		t.Error("one contact listed twice under two spellings took two identities")
	}
	company := ids.NewV7()
	if (siteLeadSourceID(company, "José Silva", "jose@acme.example") ==
		siteLeadSourceID(company, "Jose Silva", "silva@acme.example")) !=
		(siteContactIdentity("José Silva", "jose@acme.example") ==
			siteContactIdentity("Jose Silva", "silva@acme.example")) {
		t.Error("the lead key and the read's own fold disagree about one pair")
	}
}
