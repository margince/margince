// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestPreviewReadingUsesTheCardLabelsAndValues(t *testing.T) {
	preview := commonapi.ApprovalPreview{Version: 2, State: "ready", Details: new([]commonapi.ApprovalPreviewDetail{
		{Field: "promotion_contact_name", Value: commonapi.ApprovalPreviewValue{Kind: "text", Text: "Demo Contact"}},
		{Field: "promotion_trigger", Value: commonapi.ApprovalPreviewValue{Kind: "text", Text: "human_qualify"}},
	})}
	for _, lang := range textlang.Shipped {
		got := ReadPreview(lang, &preview)
		if got.Details[0].Label != PreviewFieldLabel(lang, "promotion_contact_name") || got.Details[0].Label == "Promotion contact name" {
			t.Fatalf("%s: detail label %q", lang, got.Details[0].Label)
		}
		if got.Details[1].Value.Text == "human_qualify" {
			t.Fatalf("%s: coded trigger was not translated", lang)
		}
	}
}

func TestPreviewReadingCarriesAllAuthorizedSections(t *testing.T) {
	preview := commonapi.ApprovalPreview{
		Version: 2, State: "ready",
		Conflicts:  new([]commonapi.ApprovalPreviewConflict{{Kind: "pending", Summary: "Another proposal remains separate"}}),
		Files:      new([]commonapi.ApprovalPreviewFile{{Filename: "Offer.pdf", ByteSize: 120, ContentType: "application/pdf"}}),
		ImportRows: new([]commonapi.ApprovalPreviewImportRow{{Line: 2, Object: "company", Outcome: "create", SourceKey: "company-1", Details: []commonapi.ApprovalPreviewDetail{{Field: "name", Value: commonapi.ApprovalPreviewValue{Kind: "text", Text: "Demo Company"}}}}}),
	}
	got := ReadPreview(textlang.English, &preview)
	if len(got.Conflicts) != 1 || len(got.Files) != 1 || len(got.ImportRows) != 1 || len(got.ImportRows[0].Details) != 1 {
		t.Fatalf("sections = %+v", got)
	}
	preview.State = "withheld"
	got = ReadPreview(textlang.English, &preview)
	if len(got.Conflicts)+len(got.Files)+len(got.ImportRows) != 0 {
		t.Fatal("a withheld preview disclosed sections")
	}
}

func TestPreviewReadingTranslatesLocaleCodesWithRegionNames(t *testing.T) {
	for _, code := range []string{"de-DE", "en-US"} {
		for _, lang := range textlang.Shipped {
			preview := commonapi.ApprovalPreview{Version: 2, State: "ready", Details: new([]commonapi.ApprovalPreviewDetail{{Field: "locale", Value: commonapi.ApprovalPreviewValue{Kind: "text", Text: code}}})}
			got := ReadPreview(lang, &preview)
			if got.Details[0].Value.Text == code {
				t.Fatalf("%s: locale %s was not translated", lang, code)
			}
		}
	}
}

// A company's status and a deal's share the field name `status`; the value's
// kind tells the two vocabularies apart.
func TestACompanyStatusChangeReadsInWordsBesideADealStatus(t *testing.T) {
	preview := commonapi.ApprovalPreview{Version: 2, State: "ready", Changes: []commonapi.ApprovalPreviewChange{
		{
			Field:  "status",
			Before: commonapi.ApprovalPreviewValue{Kind: "lifecycle", Text: "customer"},
			After:  commonapi.ApprovalPreviewValue{Kind: "lifecycle", Text: "former_customer"},
		},
		{
			Field:  "status",
			Before: commonapi.ApprovalPreviewValue{Kind: "text", Text: "open"},
			After:  commonapi.ApprovalPreviewValue{Kind: "text", Text: "won"},
		},
	}}
	english := ReadPreview(textlang.English, &preview)
	if got := english.Changes[0].After.Text; got != "Former customer" {
		t.Errorf("a company moving to former_customer reads %q, want Former customer", got)
	}
	if got := english.Changes[1].After.Text; got != "Won" {
		t.Errorf("a deal moving to won reads %q, want Won", got)
	}
	for _, lang := range textlang.Shipped {
		got := ReadPreview(lang, &preview).Changes[0]
		if got.Before.Text == "customer" || got.After.Text == "former_customer" {
			t.Errorf("%s: the company status reads as its codes %q to %q", lang, got.Before.Text, got.After.Text)
		}
	}
}
