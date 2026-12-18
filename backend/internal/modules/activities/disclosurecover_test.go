// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

const (
	coverName    = "Beispiel GmbH"
	coverAddress = "Hauptstraße 1\n10115 Berlin\nGermany"
	coverContact = "datenschutz@beispiel.test"
)

func coverLines() []DisclosureLine {
	return []DisclosureLine{
		{Kind: "controller_identity", Text: coverName + "\n" + coverAddress},
		{Kind: "privacy_contact", Text: coverContact},
	}
}

func TestASignatureThatStatesTheIdentityLeavesOnlyThePrivacyContact(t *testing.T) {
	sign := SignOff{Text: "Anna Beispiel\nBeispiel GmbH\nHauptstraße 1, 10115 Berlin\nGermany"}
	got, trimmed := withoutStatedBySignature(coverLines(), sign)
	if !trimmed || len(got) != 1 || got[0].Kind != "privacy_contact" {
		t.Fatalf("want only the privacy contact, got %+v (trimmed %v)", got, trimmed)
	}
}

func TestASignatureWithPartOfTheIdentityKeepsTheRest(t *testing.T) {
	for name, tc := range map[string]struct {
		signature string
		want      string
	}{
		"name only":    {"Anna\nBeispiel GmbH", coverAddress},
		"address only": {"Anna\nHauptstraße 1\n10115 Berlin\nGermany", coverName},
		"another address": {
			"Anna\nBeispiel GmbH\nAndere Gasse 9\n80331 München", coverAddress,
		},
		"street without the city": {"Anna\nBeispiel GmbH\nHauptstraße 1", coverAddress},
		"street and city but no country": {
			"Anna\nBeispiel GmbH\nHauptstraße 1\n10115 Berlin", "Germany",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, trimmed := withoutStatedBySignature(coverLines(), SignOff{Text: tc.signature})
			if !trimmed || len(got) != 2 || got[0].Text != tc.want || got[1].Text != coverContact {
				t.Fatalf("got %+v (trimmed %v), want identity %q and the contact", got, trimmed, tc.want)
			}
		})
	}
}

func TestOnlyAWholeValueOfTheSignatureCountsAsStated(t *testing.T) {
	for name, signature := range map[string]string{
		"a longer company name":        "Anna\nOld Beispiel GmbH Holdings",
		"a street containing the city": "Anna\nBeispiel GmbH Berlin\nBerliner Hauptstraße 1 A\n10115 Berlin Mitte",
		"a postcode in a phone number": "Anna\nTel +49 10115 Berlin 12\nFax 10115 Berlin",
		"another company":              "Anna\nAndere AG\nHauptstraße 1 Hof\n10115 Berlin 2",
	} {
		t.Run(name, func(t *testing.T) {
			got, _ := withoutStatedBySignature(coverLines(), SignOff{Text: signature})
			if len(got) != 2 || !strings.Contains(got[0].Text, coverName) || !strings.Contains(got[0].Text, "10115 Berlin") {
				t.Fatalf("a partial match dropped a legal line: %+v", got)
			}
		})
	}
}

func TestAnEntityEncodedSignatureStatesTheIdentity(t *testing.T) {
	lines := []DisclosureLine{{Kind: "controller_identity", Text: "Müller & Söhne GmbH\nHauptstraße 1\n10115 Berlin"}}
	sign := SignOff{Text: "Anna\nM&uuml;ller &amp; S&ouml;hne GmbH\nHauptstra&szlig;e 1\n10115 Berlin"}
	if got, _ := withoutStatedBySignature(lines, sign); len(got) != 0 {
		t.Fatalf("the encoded signature states the identity: %+v", got)
	}
	other := SignOff{Text: "Anna\nM&uuml;ller &amp; S&ouml;hne AG\nHauptstra&szlig;e 1\n10115 Berlin"}
	if got, _ := withoutStatedBySignature(lines, other); len(got) != 1 || !strings.HasPrefix(got[0].Text, "Müller & Söhne GmbH") {
		t.Fatalf("another company must leave the name: %+v", got)
	}
}

func TestASignatureWithNoneOfItLeavesTheBlockWhole(t *testing.T) {
	for _, sign := range []SignOff{{}, {Text: "Anna\nSales"}, {Text: "Anna", HTML: "<p>Anna</p>"}} {
		got, trimmed := withoutStatedBySignature(coverLines(), sign)
		if trimmed || len(got) != 2 || got[0].Text != coverLines()[0].Text {
			t.Fatalf("signature %+v changed the block: %+v", sign, got)
		}
	}
}

func TestThePrivacyContactIsDroppedOnlyWhenTheCompleteAddressAppears(t *testing.T) {
	for _, signature := range []string{
		"Privacy: datenschutz@other.test",
		"assistant-datenschutz@beispiel.test.invalid",
		"datenschutz@beispiel.test.invalid",
		"xdatenschutz@beispiel.test",
	} {
		if got, _ := withoutStatedBySignature(coverLines(), SignOff{Text: signature}); len(got) != 2 {
			t.Fatalf("%q must not count as the contact: %+v", signature, got)
		}
	}
	exact := SignOff{HTML: `<p>Data protection: <a href="mailto:DATENSCHUTZ@beispiel.test">DATENSCHUTZ@beispiel.test</a></p>`}
	if got, _ := withoutStatedBySignature(coverLines(), exact); len(got) != 1 || got[0].Kind != "controller_identity" {
		t.Fatalf("the complete address in the signature's markup counts as stated: %+v", got)
	}
}

func TestAMissingLineStaysMissingUnderASignature(t *testing.T) {
	lines := []DisclosureLine{{Kind: "controller_identity"}}
	got, trimmed := withoutStatedBySignature(lines, SignOff{Text: coverName})
	if trimmed || len(got) != 1 || !got[0].Missing() {
		t.Fatalf("an unmeetable obligation must keep its finding: %+v", got)
	}
}

func TestTextAndMarkupDropTheSameLinesUnderASignature(t *testing.T) {
	stub := &stubDisclosures{lines: coverLines()}
	store := (&Store{}).WithDisclosures(stub)
	sign := SignOff{Text: "Anna\n" + coverName + "\nHauptstraße 1\n10115 Berlin\nGermany", Kind: SignOffSignature}
	derived, err := store.deliverability(context.Background(), sign, "As discussed.", "Subject",
		[]string{"anna@example.test"}, nil, unsubscribeSurface{category: commsauthz.CategoryReplyToInbound}, ids.Nil, "")
	if err != nil {
		t.Fatal(err)
	}
	markup := signedHTML("<p>As discussed.</p>", sign, derived)
	for part, got := range map[string]string{"text": derived.transmitted, "markup": markup} {
		if strings.Contains(got, "<hr>") || strings.Contains(got, "\n--\n") {
			t.Errorf("%s repeats the address or keeps the separator:\n%s", part, got)
		}
		if !strings.Contains(got, coverContact) {
			t.Errorf("%s lost the privacy contact:\n%s", part, got)
		}
		if strings.Contains(got, "Beispiel GmbH\n") && strings.Count(got, "Beispiel GmbH") > 1 || strings.Count(got, "10115 Berlin") > 1 {
			t.Errorf("%s printed the identity the signature states:\n%s", part, got)
		}
	}
	if len(derived.disclosures) != 2 {
		t.Fatalf("the assessment must still see both owed lines: %+v", derived.disclosures)
	}
	assertPreviewAndEvidenceMatchTheMail(t, stub, sign, derived)
}

func assertPreviewAndEvidenceMatchTheMail(t *testing.T, stub *stubDisclosures, sign SignOff, derived sendDeliverability) {
	t.Helper()
	ctx := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:fixture", Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"activity": {Create: true}}}})
	preview, err := (&Store{}).WithDisclosures(stub).PreviewMailFooter(ctx, SendOrigin{}, nil, SendEmailInput{
		Context: commsauthz.CategoryReplyToInbound, Recipients: []string{"anna@example.test"},
	}, sign, nil)
	if err != nil {
		t.Fatal(err)
	}
	var previewed []string
	for _, line := range preview.Disclosures {
		previewed = append(previewed, line.Text)
	}
	evidence := footerEvidence(commsauthz.Evidence{}, derived, "")
	if !slices.Equal(previewed, evidence.FooterPreview) || !slices.Equal(previewed, []string{coverContact}) {
		t.Fatalf("preview %q and evidence %q must both list the lines the mail prints", previewed, evidence.FooterPreview)
	}
	if strings.Count(derived.transmitted, coverContact) != 1 {
		t.Fatalf("the mail disagrees with the preview:\n%s", derived.transmitted)
	}
}

func TestASignatureWithNoneOfItKeepsTheFullBlockInBothParts(t *testing.T) {
	stub := &stubDisclosures{lines: coverLines()}
	store := (&Store{}).WithDisclosures(stub)
	sign := SignOff{Text: "Anna", Kind: SignOffSignature}
	derived, err := store.deliverability(context.Background(), sign, "As discussed.", "Subject",
		[]string{"anna@example.test"}, nil, unsubscribeSurface{category: commsauthz.CategoryReplyToInbound}, ids.Nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(derived.transmitted, "\n\n--\n"+coverName+"\n"+coverAddress+"\n\n"+coverContact) {
		t.Errorf("text block changed:\n%s", derived.transmitted)
	}
	if got := signedHTML("<p>x</p>", sign, derived); !strings.Contains(got, "<hr>") || !strings.Contains(got, "<p>"+coverName+"<br>Hauptstraße 1") {
		t.Errorf("markup block changed:\n%s", got)
	}
}
