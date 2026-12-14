// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package migration

// A link the run drops is said in two tenses. A test run has written nothing,
// so its row will be imported without the link; a run that has written says
// the row was. Each tense is its own code, so a screen words either one.

import (
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Reason codes for a link a test run says it will drop.
const (
	ReasonLinkNotFoundWillDrop          ReasonCode = "link_not_found_will_drop"
	ReasonContactNotFoundWillDrop       ReasonCode = "contact_not_found_will_drop"
	ReasonLinkAmbiguousWillDrop         ReasonCode = "link_ambiguous_will_drop"
	ReasonEmployerColumnEmptyWillDrop   ReasonCode = "employer_column_empty_will_drop"
	ReasonEmployerNotFoundWillDrop      ReasonCode = "employer_not_found_will_drop"
	ReasonLeadNotFoundWillDrop          ReasonCode = "lead_not_found_will_drop"
	ReasonDealNotFoundWillDrop          ReasonCode = "deal_not_found_will_drop"
	ReasonLinkRowSkippedWillDrop        ReasonCode = "link_row_skipped_will_drop"
	ReasonActivityLinkAmbiguousWillDrop ReasonCode = "activity_link_ambiguous_will_drop"
)

// willDropTwin names, for each dropped-link code, the code that says the same
// before the run has written.
var willDropTwin = map[ReasonCode]ReasonCode{
	ReasonLinkNotFoundDropped:          ReasonLinkNotFoundWillDrop,
	ReasonContactNotFoundDropped:       ReasonContactNotFoundWillDrop,
	ReasonLinkAmbiguousDropped:         ReasonLinkAmbiguousWillDrop,
	ReasonEmployerColumnEmptyDropped:   ReasonEmployerColumnEmptyWillDrop,
	ReasonEmployerNotFoundDropped:      ReasonEmployerNotFoundWillDrop,
	ReasonLeadNotFoundDropped:          ReasonLeadNotFoundWillDrop,
	ReasonDealNotFoundDropped:          ReasonDealNotFoundWillDrop,
	ReasonLinkRowSkippedDropped:        ReasonLinkRowSkippedWillDrop,
	ReasonActivityLinkAmbiguousDropped: ReasonActivityLinkAmbiguousWillDrop,
}

// willDropText is each test-run twin's own sentence. A preview names what
// will happen, so it is worded for that.
var willDropText = map[ReasonCode]map[textlang.Lang]string{
	"link_not_found_will_drop": {
		textlang.English:    "No company with “{ref}” in this upload, in an earlier import, or in Margince. The row will be imported without the link.",
		textlang.German:     "Kein Unternehmen mit „{ref}“ in diesem Upload, in einem früheren Import oder in Margince. Die Zeile wird ohne Verknüpfung importiert.",
		textlang.Vietnamese: "Không có công ty nào với “{ref}” trong tệp này, trong lần nhập trước hoặc trong Margince. Hàng sẽ được nhập mà không có liên kết.",
	},
	"contact_not_found_will_drop": {
		textlang.English:    "No contact with “{ref}” in this upload, in an earlier import, or in Margince. The row will be imported without the link.",
		textlang.German:     "Kein Kontakt mit „{ref}“ in diesem Upload, in einem früheren Import oder in Margince. Die Zeile wird ohne Verknüpfung importiert.",
		textlang.Vietnamese: "Không có liên hệ nào với “{ref}” trong tệp này, trong lần nhập trước hoặc trong Margince. Hàng sẽ được nhập mà không có liên kết.",
	},
	"link_ambiguous_will_drop": {
		textlang.English:    "Several matches for “{name}”. Will import without a company link.",
		textlang.German:     "Mehrere Unternehmen heißen „{name}“. Wird ohne Unternehmenszuordnung importiert.",
		textlang.Vietnamese: "Có nhiều công ty tên “{name}”. Dữ liệu sẽ được nhập mà không gắn với công ty nào.",
	},
	"employer_column_empty_will_drop": {
		textlang.English:    "Company blank. Will import without an employer.",
		textlang.German:     "Firmenname fehlt. Der Kontakt wird ohne Arbeitgeber importiert.",
		textlang.Vietnamese: "Thiếu tên công ty. Khi nhập liên hệ, mục nơi làm việc sẽ để trống.",
	},
	"employer_not_found_will_drop": {
		textlang.English:    "“{name}” not found. Will import without a company.",
		textlang.German:     "„{name}“ nicht gefunden. Der Kontakt wird ohne Unternehmen importiert.",
		textlang.Vietnamese: "Không tìm thấy “{name}”. Liên hệ sẽ được nhập mà không gắn với công ty.",
	},
	"lead_not_found_will_drop": {
		textlang.English:    "No lead with “{ref}” in this upload, in an earlier import, or in Margince. The row will be imported without the link.",
		textlang.German:     "Kein Lead mit „{ref}“ in diesem Upload, in einem früheren Import oder in Margince. Die Zeile wird ohne Verknüpfung importiert.",
		textlang.Vietnamese: "Không có lead nào với “{ref}” trong tệp này, trong lần nhập trước hoặc trong Margince. Hàng sẽ được nhập mà không có liên kết.",
	},
	"deal_not_found_will_drop": {
		textlang.English:    "No deal with “{ref}” in this upload, in an earlier import, or in Margince. The row will be imported without the link.",
		textlang.German:     "Kein Deal mit „{ref}“ in diesem Upload, in einem früheren Import oder in Margince. Die Zeile wird ohne Verknüpfung importiert.",
		textlang.Vietnamese: "Không có deal nào với “{ref}” trong tệp này, trong lần nhập trước hoặc trong Margince. Hàng sẽ được nhập mà không có liên kết.",
	},
	"link_row_skipped_will_drop": {
		textlang.English:    "“{ref}” skipped. Will import without a link.",
		textlang.German:     "Zeile „{ref}“ übersprungen. Wird ohne Verknüpfung importiert.",
		textlang.Vietnamese: "Đã bỏ qua dòng “{ref}”. Dữ liệu sẽ được nhập mà không tạo liên kết.",
	},
	"activity_link_ambiguous_will_drop": {
		textlang.English:    "Several matches for “{name}”. Will import without a company link.",
		textlang.German:     "Mehrere Unternehmen heißen „{name}“. Wird ohne Unternehmenszuordnung importiert.",
		textlang.Vietnamese: "Có nhiều công ty tên “{name}”. Dữ liệu sẽ được nhập mà không gắn với công ty nào.",
	},
}

// withWillDropReasons adds each test-run twin with its own sentence and the
// parameters of the dropped-link reason it mirrors.
func withWillDropReasons(catalog map[ReasonCode]reasonEntry) map[ReasonCode]reasonEntry {
	for dropped, willDrop := range willDropTwin {
		catalog[willDrop] = reasonEntry{params: catalog[dropped].params, text: willDropText[willDrop]}
	}
	return catalog
}

// Told is the reason in the tense of its run. A dropped link reads as done once
// the run has written, and as still to come before.
func (r Reason) Told(written bool) Reason {
	for dropped, willDrop := range willDropTwin {
		switch {
		case written && r.Code == willDrop:
			r.Code = dropped
		case !written && r.Code == dropped:
			r.Code = willDrop
		}
	}
	return r
}
