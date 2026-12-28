// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// The dossier's field labels, in each language the product speaks.
//
// The dossier's deterministic floor states a stored value behind a label, and
// the label was English whatever the installation's base language was — so a
// German installation read a German dossier when the model answered and an
// English one when it did not, both stored and both surfacing as the same
// object.
//
// Label and value are joined with a colon and never grammatically: the values
// are whatever a human accepted off a site read, often in the company's OWN
// language, and a colon is the only join that is true of both a noun phrase and
// a whole sentence.

import (
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// phrase is one label in every language; the primitive it is built from is
// shared, because six private copies of one three-field struct is six places
// for a fallback to differ.
type phrase = langcopy.Phrase

// dossierLabels answers every profile field the floor can state, in all three
// languages. Held by TestEveryShippedLanguageLabelsTheDossier — fieldSentence
// SKIPS a field it has no label for, so a missing translation carries one
// statement fewer rather than one statement in English.
var dossierLabels = map[companiesapi.CompanyProfileFieldField]phrase{
	companiesapi.CompanyProfileFieldFieldIcp: {
		En: "Ideal customer", De: "Idealer Kunde", Vi: "Khách hàng lý tưởng",
	},
	companiesapi.CompanyProfileFieldFieldIndustry: {
		En: "Industry", De: "Branche", Vi: "Ngành",
	},
	companiesapi.CompanyProfileFieldFieldCustomerPains: {
		En: "Customer pains", De: "Probleme der Kunden", Vi: "Vấn đề của khách hàng",
	},
	companiesapi.CompanyProfileFieldFieldDesiredOutcomes: {
		En: "Desired outcomes", De: "Gewünschte Ergebnisse", Vi: "Kết quả mong muốn",
	},
	companiesapi.CompanyProfileFieldFieldOfferSummary: {
		En: "What they offer", De: "Was sie anbieten", Vi: "Họ cung cấp gì",
	},
	companiesapi.CompanyProfileFieldFieldBuyingCenter: {
		En: "Buying center", De: "Buying Center", Vi: "Nhóm quyết định mua",
	},
	companiesapi.CompanyProfileFieldFieldBuyingIntents: {
		En: "Buying intents", De: "Kaufabsichten", Vi: "Ý định mua",
	},
	companiesapi.CompanyProfileFieldFieldSalesMotion: {
		En: "How they sell", De: "Wie sie verkaufen", Vi: "Họ bán theo cách nào",
	},
	companiesapi.CompanyProfileFieldFieldCommonObjections: {
		En: "Common objections", De: "Häufige Einwände", Vi: "Phản đối thường gặp",
	},
	companiesapi.CompanyProfileFieldFieldUsp: {
		En: "What sets them apart", De: "Was sie auszeichnet", Vi: "Điều làm họ nổi bật",
	},
	companiesapi.CompanyProfileFieldFieldValueProposition: {
		En: "Value proposition", De: "Nutzenversprechen", Vi: "Giá trị mang lại",
	},
	companiesapi.CompanyProfileFieldFieldLegalName: {
		En: "Legal name", De: "Eingetragener Name", Vi: "Tên pháp lý",
	},
	companiesapi.CompanyProfileFieldFieldRegisterVat: {
		En: "Registration", De: "Registereintrag", Vi: "Đăng ký kinh doanh",
	},
	companiesapi.CompanyProfileFieldFieldRegisteredAddress: {
		En: "Registered address", De: "Eingetragene Anschrift", Vi: "Địa chỉ đăng ký",
	},
	companiesapi.CompanyProfileFieldFieldHistory: {
		En: "History", De: "Historie", Vi: "Lịch sử",
	},
}

// unconfirmedOfferingCap is why a band stops at moderate. Assess states it in
// English, and WriteGrowthFit puts it in the reader's language.
var unconfirmedOfferingCap = phrase{
	En: "the offering this fit is measured against is not confirmed yet, so a stronger fit than moderate cannot be justified",
	De: "eine bessere Passung als teilweise lässt sich nicht begründen, weil das Angebot, an dem diese Passung gemessen wird, noch nicht bestätigt ist",
	Vi: "sản phẩm hoặc dịch vụ dùng để đánh giá mức phù hợp này chưa được xác nhận, nên không có cơ sở để xếp mức phù hợp cao hơn mức vừa",
}

// standingLabels names what the floor states from the company record itself.
var standingLabels = struct {
	Description, Lifecycle, Contacts, OpenDeals, Employees phrase
}{
	Description: phrase{En: "What they do", De: "Was sie tun", Vi: "Họ làm gì"},
	Lifecycle:   phrase{En: "Lifecycle", De: "Lebenszyklus", Vi: "Giai đoạn"},
	Contacts:    phrase{En: "Contacts", De: "Kontakte", Vi: "Liên hệ"},
	OpenDeals:   phrase{En: "Open deals", De: "Offene Deals", Vi: "Deal đang mở"},
	Employees:   phrase{En: "Employees", De: "Mitarbeitende", Vi: "Nhân viên"},
}

// lifecycleWords names each stage a company can be at, in the words the
// company page uses. Unknown is absent: it says nothing about the company.
// Held by TestEveryLifecycleButUnknownIsWorded.
var lifecycleWords = map[companiesapi.CompanyStatus]phrase{
	companiesapi.CompanyStatusTarget:         {En: "Target", De: "Zielunternehmen", Vi: "Mục tiêu"},
	companiesapi.CompanyStatusProspect:       {En: "Prospect", De: "Interessent", Vi: "Tiềm năng"},
	companiesapi.CompanyStatusOpportunity:    {En: "Opportunity", De: "Chance", Vi: "Cơ hội"},
	companiesapi.CompanyStatusOnboarding:     {En: "Onboarding", De: "Onboarding", Vi: "Đang triển khai"},
	companiesapi.CompanyStatusLive:           {En: "Live", De: "Live", Vi: "Đang vận hành"},
	companiesapi.CompanyStatusCustomer:       {En: "Customer", De: "Kunde", Vi: "Khách hàng"},
	companiesapi.CompanyStatusFormerCustomer: {En: "Former customer", De: "Ehemaliger Kunde", Vi: "Khách hàng cũ"},
	companiesapi.CompanyStatusDisqualified:   {En: "Disqualified", De: "Disqualifiziert", Vi: "Đã loại"},
}

// labelFor answers one field's label in a language, falling back to English for
// one this build does not speak.
func labelFor(field companiesapi.CompanyProfileFieldField, lang string) (string, bool) {
	p, ok := dossierLabels[field]
	if !ok {
		return "", false
	}
	if textlang.Known(lang) {
		return p.In(textlang.Lang(lang)), true
	}
	return p.In(textlang.English), true
}
