// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestEveryCaptureProviderIsAReservedIdentity(t *testing.T) {
	keyed := slices.Concat(chatSeatProviderNames, []string{
		telegram.Provider, telegram.BusinessProvider, whatsapp.Provider, zalo.Provider,
		providerGcal, "graphcal", connector.EmailSourceSystem, "ext:unit:chat",
	})
	for _, system := range keyed {
		if !connector.IsCaptureSourceSystem(system) {
			t.Errorf("%q is a capture identity a client could claim", system)
		}
	}
	for _, ordinary := range []string{"gmail", "hubspot", "transcript"} {
		if connector.IsCaptureSourceSystem(ordinary) {
			t.Errorf("%q is a client's own name and must stay writable", ordinary)
		}
	}
}
