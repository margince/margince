// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package requestkey

import "testing"

func TestOfNamesTheCallAskInEachLanguage(t *testing.T) {
	t.Parallel()
	asks := map[string]Action{
		"Please call me before 11:00, we want to sign this week.": ActionCall,
		"Bitte rufen Sie mich vor 11 Uhr an.":                     ActionCall,
		"Wir brauchen einen Rückruf bis 11:00.":                   ActionCall,
		"Hallo, bitte call me heute noch.":                        ActionCall,
		"Bạn gọi cho tôi trước 11 giờ nhé.":                       ActionCall,
		"Could you send me the quote? Thanks.":                    ActionNone,
		"Bitte senden Sie auch den Vertrag bis 14:00 Uhr.":        ActionNone,
		"Recall the shipment, it is the wrong lot.":               ActionNone,
	}
	for text, want := range asks {
		if got := Of(text); got != want {
			t.Errorf("Of(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestOfNamesNoActionWhenTheCallIsDenied(t *testing.T) {
	t.Parallel()
	denied := []string{
		"Don't call; email the quote.",
		"No need to call, I will sign online.",
		"Please do not call us before we write.",
		"Bitte nicht anrufen, schicken Sie das Angebot.",
		"Kein Anruf nötig, ich unterschreibe online.",
		"Đừng gọi, hãy gửi báo giá.",
	}
	for _, text := range denied {
		if got := Of(text); got != ActionNone {
			t.Errorf("Of(%q) = %q, want no action", text, got)
		}
	}
	if got := Of("No need to send the quote. Please call me before 11:00."); got != ActionCall {
		t.Errorf("a denied quote and an asked call give %q, want the call", got)
	}
}
