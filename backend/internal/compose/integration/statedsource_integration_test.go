// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	"github.com/margince/margince/backend/internal/modules/consent"
)

// TestAHandCreatedContactsPrivacyPageNamesTheStatedSource. A user creating a
// contact by hand states its source. That source reaches the privacy page.
func TestAHandCreatedContactsPrivacyPageNamesTheStatedSource(t *testing.T) {
	t.Parallel()
	e := apptest.SetupAppWithOptions(t, compose.WithOperatorMail(apptest.DiscardingMailer{}))
	apptest.BootstrapWorkspaceSession(t, e, "Stated Source", "dpo@stated.test", "Admin")
	var contact struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{
		"source": "manual", "full_name": "Card Holder",
		"emails":             []AnyMap{{"email": "card@stated.test"}},
		"acquisition_source": "business_card",
		"acquisition_note":   "Trade fair in Hanoi",
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("creating the contact → %d", status)
	}
	if status := e.Call(t, "POST", "/v1/contacts/"+contact.ID+"/consent/privacy-notice",
		AnyMap{}, nil, nil); status >= 400 {
		t.Fatalf("sending the privacy notice → %d", status)
	}

	var page publicapi.PrivacyInformationPage
	if status := publicCall(t, e, "GET", "/v1/public/confirm/"+confirmLinkToken(t, e), nil, nil, &page); status != http.StatusOK {
		t.Fatalf("opening the privacy page → %d", status)
	}
	if page.StatedSource == nil || *page.StatedSource != commonapi.ContactStatedSourceBusinessCard ||
		page.StatedSourceNote == nil || *page.StatedSourceNote != "Trade fair in Hanoi" {
		t.Errorf("the page states source %v / %v, want business_card / the note", page.StatedSource, page.StatedSourceNote)
	}
}

// TestAStatedSourceDecidesTheNoticeDuty. The source a user states when creating
// a contact by hand sets how it was acquired, through POST /v1/contacts. Direct
// contact owes no notice, a referral or a website owes Art. 14, and only
// "other" or no answer leaves the source for a privacy officer to review. No
// stated source is a request a send could rest on.
func TestAStatedSourceDecidesTheNoticeDuty(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	cases := []struct {
		stated, note, kind string
		rule               consent.NoticeRule
		state              consent.NoticeState
	}{
		{stated: "met_in_person", kind: "in_person_permission"},
		{stated: "business_card", kind: "in_person_permission"},
		{stated: "referral", kind: "referral", rule: consent.RuleArt14, state: consent.NoticeOpen},
		{stated: "website", kind: "public_or_business_source", rule: consent.RuleArt14, state: consent.NoticeOpen},
		{stated: "other", note: "A podcast", kind: "unknown_legacy", rule: consent.RuleUnassessed, state: consent.NoticeSourceReview},
		{kind: "unknown_legacy", rule: consent.RuleUnassessed, state: consent.NoticeSourceReview},
	}
	for i, tc := range cases {
		body := AnyMap{
			"source": "manual", "full_name": fmt.Sprintf("Stated %d", i),
			"emails": []AnyMap{{"email": fmt.Sprintf("stated%d@stated.test", i)}},
		}
		if tc.stated != "" {
			body["acquisition_source"] = tc.stated
		}
		if tc.note != "" {
			body["acquisition_note"] = tc.note
		}
		var contact commonapi.Contact
		if status := e.Call(t, "POST", "/v1/contacts", body, nil, &contact); status != http.StatusCreated {
			t.Fatalf("%q: creating the contact → %d", tc.stated, status)
		}
		var kind string
		if err := e.Owner.QueryRow(context.Background(),
			`SELECT kind FROM contact_acquisition_evidence WHERE contact_id = $1`, contact.Id).Scan(&kind); err != nil {
			t.Fatal(err)
		}
		if kind != tc.kind {
			t.Errorf("%q: acquisition kind %q, want %q", tc.stated, kind, tc.kind)
		}
		apptest.DriveNoticeCase(t, e, contact.Id.String())
		rule, state, _, _ := noticeCaseFor(t, e, contact.Id.String())
		if rule != string(tc.rule) || state != string(tc.state) {
			t.Errorf("%q: notice case %q/%q, want %q/%q", tc.stated, rule, state, tc.rule, tc.state)
		}
		var read commonapi.Contact
		if status := e.Call(t, "GET", "/v1/contacts/"+contact.Id.String(), nil, nil, &read); status != http.StatusOK {
			t.Fatalf("%q: reading the contact → %d", tc.stated, status)
		}
		if read.AcquisitionRequest != nil {
			t.Errorf("%q: the stated source reads as a request to hear from us: %+v", tc.stated, *read.AcquisitionRequest)
		}
	}
}
