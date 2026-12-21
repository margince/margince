// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package migration

// The reasons a deal row is skipped or warned about: its pipeline, stage, money,
// close date and links. They sit apart from the other objects' catalog to keep
// each file under the length cap, and withDealReasons joins the two.

import (
	"maps"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Reason codes for deal rows, each with its reasons text in the catalog below.
const (
	ReasonCannotReadPipelines     ReasonCode = "cannot_read_pipelines"
	ReasonStageUnnamed            ReasonCode = "stage_unnamed"
	ReasonPipelineUnnamed         ReasonCode = "pipeline_unnamed"
	ReasonPipelineUnknown         ReasonCode = "pipeline_unknown"
	ReasonStageUnknown            ReasonCode = "stage_unknown"
	ReasonCurrencyNotACode        ReasonCode = "currency_not_a_code"
	ReasonCurrencyNotMoney        ReasonCode = "currency_not_money"
	ReasonCloseDateFar            ReasonCode = "close_date_far"
	ReasonAmountNegative          ReasonCode = "amount_negative"
	ReasonCloseDatePast           ReasonCode = "close_date_past"
	ReasonCloseDateFuture         ReasonCode = "close_date_future"
	ReasonLostReasonMissing       ReasonCode = "lost_reason_missing"
	ReasonDealPipelineFixed       ReasonCode = "deal_pipeline_fixed"
	ReasonDealAlreadyClosed       ReasonCode = "deal_already_closed"
	ReasonDealCompanyContracts    ReasonCode = "deal_company_has_contracts"
	ReasonFxRateMissing           ReasonCode = "fx_rate_missing"
	ReasonDealFieldNotForPipeline ReasonCode = "deal_field_not_for_pipeline"
	ReasonDealLegalGate           ReasonCode = "deal_legal_gate"
	ReasonPipelineNoOpenStage     ReasonCode = "pipeline_no_open_stage"
	ReasonCannotLinkStakeholders  ReasonCode = "cannot_link_stakeholders"
	ReasonContactNotFound         ReasonCode = "contact_not_found"
	ReasonContactNotFoundDropped  ReasonCode = "contact_not_found_dropped"
)

// withDealReasons adds the deal reasons to the catalog the other objects
// declare, and answers it.
func withDealReasons(catalog map[ReasonCode]reasonEntry) map[ReasonCode]reasonEntry {
	maps.Copy(catalog, dealReasons)
	return catalog
}

var dealReasons = map[ReasonCode]reasonEntry{
	ReasonCannotReadPipelines: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "You cannot read pipelines, so a deal row naming its stage is skipped.",
		textlang.German:     "Du darfst keine Pipelines lesen, daher wird eine Zeile übersprungen, die eine Phase nennt.",
		textlang.Vietnamese: "Bạn không có quyền xem pipeline nên hàng deal nêu giai đoạn bị bỏ qua.",
	}},
	ReasonStageUnnamed: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "Name the deal’s stage.",
		textlang.German:     "Nenne die Phase des Deals.",
		textlang.Vietnamese: "Hãy nêu giai đoạn của deal.",
	}},
	ReasonPipelineUnnamed: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "Name the pipeline: this CRM has no default pipeline.",
		textlang.German:     "Nenne die Pipeline: Dieses CRM hat keine Standard-Pipeline.",
		textlang.Vietnamese: "Hãy nêu pipeline: CRM này không có pipeline mặc định.",
	}},
	ReasonPipelineUnknown: {params: []string{paramValue, paramNames}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is not a pipeline. The pipelines are: {names}.",
		textlang.German:     "„{value}“ ist keine Pipeline. Es gibt: {names}.",
		textlang.Vietnamese: "“{value}” không phải pipeline. Các pipeline hiện có: {names}.",
	}},
	ReasonStageUnknown: {params: []string{paramValue, "pipeline", paramNames}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is not a stage of pipeline “{pipeline}”. Its stages are: {names}.",
		textlang.German:     "„{value}“ ist keine Phase der Pipeline „{pipeline}“. Mögliche Phasen: {names}.",
		textlang.Vietnamese: "“{value}” không phải giai đoạn của pipeline “{pipeline}”. Các giai đoạn: {names}.",
	}},
	ReasonCurrencyNotACode: {params: []string{paramValue}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is not a currency code. Write its three letters, like EUR.",
		textlang.German:     "„{value}“ ist kein Währungscode. Schreibe die drei Buchstaben, etwa EUR.",
		textlang.Vietnamese: "“{value}” không phải mã tiền tệ. Hãy viết ba chữ cái, ví dụ EUR.",
	}},
	ReasonCurrencyNotMoney: {params: []string{paramValue}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is the code for no currency or for tests, so it prices no deal. Write the deal’s currency, like EUR.",
		textlang.German:     "„{value}“ ist der Code für keine Währung oder für Tests und gibt keinem Deal einen Preis. Schreibe die Währung des Deals, etwa EUR.",
		textlang.Vietnamese: "“{value}” là mã cho “không có tiền tệ” hoặc để thử nghiệm, nên không định giá được deal. Hãy viết loại tiền của deal, ví dụ EUR.",
	}},
	ReasonCloseDateFar: {params: []string{paramValue, "years"}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is more than {years} years away. Check that this close date is right.",
		textlang.German:     "„{value}“ liegt mehr als {years} Jahre in der Zukunft. Prüfe, ob dieses Abschlussdatum stimmt.",
		textlang.Vietnamese: "“{value}” cách hơn {years} năm nữa. Hãy kiểm tra lại ngày chốt này.",
	}},
	ReasonAmountNegative: {params: []string{paramValue}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is below zero, and an imported amount cannot be.",
		textlang.German:     "„{value}“ liegt unter null, und ein importierter Betrag darf das nicht sein.",
		textlang.Vietnamese: "“{value}” nhỏ hơn 0, mà số tiền nhập vào thì không được âm.",
	}},
	ReasonCloseDatePast: {params: []string{paramValue}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is in the past, and an open deal’s close date cannot be.",
		textlang.German:     "„{value}“ liegt in der Vergangenheit, und das Abschlussdatum eines offenen Deals darf das nicht sein.",
		textlang.Vietnamese: "“{value}” đã qua, mà ngày chốt của deal đang mở thì không được ở quá khứ.",
	}},
	ReasonCloseDateFuture: {params: []string{paramValue}, text: map[textlang.Lang]string{
		textlang.English:    "“{value}” is in the future, and a closed deal’s close date cannot be.",
		textlang.German:     "„{value}“ liegt in der Zukunft, und das Abschlussdatum eines abgeschlossenen Deals darf das nicht sein.",
		textlang.Vietnamese: "“{value}” ở tương lai, mà ngày chốt của deal đã đóng không được ở tương lai.",
	}},
	ReasonLostReasonMissing: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "A lost deal needs the reason it was lost.",
		textlang.German:     "Ein verlorener Deal braucht den Grund, warum er verloren ging.",
		textlang.Vietnamese: "Deal thất bại cần có lý do thất bại.",
	}},
	ReasonDealPipelineFixed: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "This deal is in another pipeline than the file names. An import does not move a deal between pipelines, so the row is skipped.",
		textlang.German:     "Dieser Deal liegt in einer anderen Pipeline als in der Datei angegeben. Ein Import verschiebt keinen Deal zwischen Pipelines, daher wird die Zeile übersprungen.",
		textlang.Vietnamese: "Deal này nằm trong pipeline khác với pipeline trong tệp. Nhập không chuyển deal giữa các pipeline nên hàng bị bỏ qua.",
	}},
	ReasonDealFieldNotForPipeline: {params: []string{"field"}, text: map[textlang.Lang]string{
		textlang.English:    "Skipped. Clear {field} or choose a compatible pipeline.",
		textlang.German:     "Zeile übersprungen. Leere {field} oder wähle eine Pipeline mit diesem Feld.",
		textlang.Vietnamese: "Dòng này bị bỏ qua. Xóa giá trị ở {field} hoặc chọn pipeline có trường này.",
	}},
	ReasonDealAlreadyClosed: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "Skipped. Deal already closed.",
		textlang.German:     "Deal bereits abgeschlossen. Zeile übersprungen.",
		textlang.Vietnamese: "Dòng này bị bỏ qua vì deal đã đóng.",
	}},
	ReasonDealCompanyContracts: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "This deal has contracts that name a company other than the one in this row, so the row is skipped. Archived contracts also count. Ask an administrator to correct the contract links, then import again.",
		textlang.German:     "Für diesen Deal sind Verträge hinterlegt, die ein anderes Unternehmen als das in dieser Zeile nennen, daher wird die Zeile übersprungen. Auch archivierte Verträge zählen. Bitte wende dich an einen Admin, um die Vertragsverknüpfungen zu korrigieren. Importiere danach erneut.",
		textlang.Vietnamese: "Deal này có hợp đồng thuộc một công ty khác với công ty trong hàng này nên hàng bị bỏ qua. Hợp đồng trong kho lưu trữ cũng được tính. Liên hệ quản trị viên để sửa liên kết hợp đồng rồi nhập lại.",
	}},
	ReasonFxRateMissing: {params: []string{"currency"}, text: map[textlang.Lang]string{
		textlang.English:    "No exchange rate for {currency} is on file for the day this deal closed, so the row is skipped. Add the rate, then import again.",
		textlang.German:     "Für {currency} liegt kein Wechselkurs für den Abschlusstag dieses Deals vor, daher wird die Zeile übersprungen. Hinterlege den Kurs und importiere erneut.",
		textlang.Vietnamese: "Chưa có tỷ giá {currency} cho ngày deal này đóng nên hàng bị bỏ qua. Hãy thêm tỷ giá rồi nhập lại.",
	}},
	ReasonDealLegalGate: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "A stage before this deal’s stage needs a legal review, so the deal cannot be imported as past that stage.",
		textlang.German:     "Eine Phase vor der Phase dieses Deals erfordert eine rechtliche Prüfung, daher kann der Deal nicht über diese Phase hinaus importiert werden.",
		textlang.Vietnamese: "Một giai đoạn trước giai đoạn của deal này cần được rà soát pháp lý nên không thể nhập deal vượt qua giai đoạn đó.",
	}},
	ReasonPipelineNoOpenStage: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "The pipeline has no open stage to start a closed deal on.",
		textlang.German:     "Die Pipeline hat keine offene Phase, in der ein abgeschlossener Deal beginnen kann.",
		textlang.Vietnamese: "Pipeline không có giai đoạn đang mở để bắt đầu một deal đã đóng.",
	}},
	ReasonCannotLinkStakeholders: {params: nil, text: map[textlang.Lang]string{
		textlang.English:    "You cannot add stakeholders to deals, so this row’s contact is not linked.",
		textlang.German:     "Du kannst keine Stakeholder zu Deals hinzufügen, daher wird der Kontakt dieser Zeile nicht verknüpft.",
		textlang.Vietnamese: "Bạn không thể thêm bên liên quan vào deal nên liên hệ của hàng này không được liên kết.",
	}},
	ReasonContactNotFound: {params: []string{paramRef}, text: map[textlang.Lang]string{
		textlang.English:    "No contact with “{ref}” in this upload, in an earlier import, or in Margince.",
		textlang.German:     "Kein Kontakt mit „{ref}“ in diesem Upload, in einem früheren Import oder in Margince.",
		textlang.Vietnamese: "Không có liên hệ nào với “{ref}” trong tệp này, trong lần nhập trước hoặc trong Margince.",
	}},
	ReasonContactNotFoundDropped: {params: []string{paramRef}, text: map[textlang.Lang]string{
		textlang.English:    "No contact with “{ref}” in this upload, in an earlier import, or in Margince. The row was imported without the link.",
		textlang.German:     "Kein Kontakt mit „{ref}“ in diesem Upload, in einem früheren Import oder in Margince. Die Zeile wurde ohne Verknüpfung importiert.",
		textlang.Vietnamese: "Không có liên hệ nào với “{ref}” trong tệp này, trong lần nhập trước hoặc trong Margince. Hàng đã được nhập mà không có liên kết.",
	}},
}
