// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
)

func confirmRequestWith(e *channelConsentEnv, h Handlers, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/contacts/x/consent/confirm-request", strings.NewReader(body)).
		WithContext(e.ctx)
	h.RequestDetailsConfirmation(rec, req, commonapi.Id(e.contact.UUID), complianceapi.RequestDetailsConfirmationParams{})
	return rec
}

func TestAConfirmRequestBodyPicksTheLanguageOfTheMail(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	stager := &recordingStager{}

	if rec := confirmRequestWith(e, withLane(e, stager, &recordingVault{}), `{"language":"vi"}`); rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	if stager.seen.Rendered.Language != "vi" {
		t.Errorf("the mail was rendered in %q, want the picked vi", stager.seen.Rendered.Language)
	}
}

func TestThePreviewAnswersTheMailWithEveryLanguageOnOffer(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	stager := &recordingStager{}
	h := withLane(e, stager, &recordingVault{})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/contacts/x/consent/mail-preview", nil).WithContext(e.ctx)
	german := commonapi.MailLanguage("de")
	h.PreviewControllerMail(rec, req, commonapi.Id(e.contact.UUID), complianceapi.PreviewControllerMailParams{
		Kind: complianceapi.PreviewControllerMailParamsKind(LinkPrivacyNotice), Language: &german,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var got complianceapi.ControllerMailPreview
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Language != "de" || got.Kind != complianceapi.ControllerMailPreviewKind(LinkPrivacyNotice) {
		t.Errorf("preview %s in %s, want the privacy notice in de", got.Kind, got.Language)
	}
	if got.ToAddress != "subject-"+e.contact.String()+"@example.test" {
		t.Errorf("to_address %q, want the subject's own address", got.ToAddress)
	}
	var carried []commonapi.MailLanguage
	for _, language := range mailcopy.Languages() {
		carried = append(carried, commonapi.MailLanguage(language))
	}
	if !slices.Equal(got.Languages, carried) {
		t.Errorf("languages %v, want every language the catalog carries %v", got.Languages, carried)
	}
	if !strings.Contains(got.Text, mailcopy.For("de").PreviewLinkMarker) {
		t.Errorf("the preview text carries no link marker:\n%s", got.Text)
	}
	if stager.calls != 0 {
		t.Error("opening a preview staged a mail")
	}
}

func TestThePageALinkOpensAsksInTheLanguageItsMailWasWrittenIn(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	vault := &recordingVault{}
	h := withLane(e, &recordingStager{}, vault)
	if rec := confirmRequestWith(e, h, `{"language":"de"}`); rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	token, _ := sealedConfirmToken(vault.sealed)
	// The link carries the language too, so an expired link that the server
	// answers with nothing still opens a German page.
	if !strings.HasSuffix(vault.sealed, "#/confirm/"+token+"?lang=de") {
		t.Errorf("the sealed link %q does not carry the mail's language", vault.sealed)
	}

	rec := httptest.NewRecorder()
	h.GetConfirmDetails(rec, httptest.NewRequest(http.MethodGet, "/public/confirm/x", nil).WithContext(e.ctx), token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var page publicapi.RecordConfirmationPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Language == nil || *page.Language != "de" {
		t.Errorf("the page names language %v, want de, the language its mail was written in", page.Language)
	}
}
