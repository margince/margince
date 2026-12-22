// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"strings"
	"testing"
)

// A hidden outbound mail is no evidence that a request was answered.
func TestAHiddenMailIsNoOffThreadAnswer(t *testing.T) {
	t.Parallel()
	for _, arm := range offThreadAnswerArms("inbound", "$2") {
		if strings.Contains(arm.from, "answer_mail") && !strings.Contains(arm.from, "answer_mail.hidden_at IS NULL") {
			t.Errorf("an answer arm reads mail without excluding hidden mail:\n%s", arm.from)
		}
	}
	if !strings.Contains(answerMailColumns, "answer_mail.hidden_at") {
		t.Error("the answer mail columns do not carry hidden_at")
	}
}
