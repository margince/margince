// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Inbound says the other side wrote it, which the row's voice answers where it
// names a side. A colleague's mail can arrive inbound, and reading the
// transport alone credits it to the contact.
func TestAColleaguesInboundMailIsNotTheContactsWord(t *testing.T) {
	inbound := commonapi.ActivityDirectionInbound
	colleague := commonapi.ActivityAuthorKindColleague
	contact := commonapi.ActivityAuthorKindContactRecord

	for _, tc := range []struct {
		name string
		kind *commonapi.ActivityAuthorKind
		want bool
	}{
		{"a colleague wrote it", &colleague, false},
		{"the contact wrote it", &contact, true},
		{"nobody named a side", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			act := commonapi.Activity{
				Id:        openapi_types.UUID(ids.New[ids.ActivityKind]().UUID),
				Kind:      commonapi.ActivityKindEmail,
				Direction: &inbound,
			}
			if tc.kind != nil {
				act.Voice = &commonapi.ActivityVoice{
					Author: &commonapi.ActivityAuthor{Kind: *tc.kind},
				}
			}
			if got := foldAbout(act, clocktest.Now(t), time.UTC).Inbound; got != tc.want {
				t.Errorf("Inbound = %v, want %v for an inbound row %s", got, tc.want, tc.name)
			}
		})
	}
}
