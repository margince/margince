// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package initiatives

import (
	"errors"
	"net/http"
	"testing"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

func TestAMemberListPastItsCapIsRefused(t *testing.T) {
	over := make([]reportsapi.SalesInitiativeMemberRef, maxMemberRefs+1)
	for field, lists := range map[string][2][]reportsapi.SalesInitiativeMemberRef{
		"picked": {over, nil}, "excluded": {nil, over},
	} {
		err := refuseTooManyRefs(lists[0], lists[1])
		refused, ok := errors.AsType[*httperr.DetailedError](err)
		if !ok || refused.Status != http.StatusUnprocessableEntity || refused.Fields[0].Field != field {
			t.Errorf("%s past the cap answered %v", field, err)
		}
	}
	if err := refuseTooManyRefs(over[:maxMemberRefs], over[:maxMemberRefs]); err != nil {
		t.Errorf("lists at the cap were refused: %v", err)
	}
}
