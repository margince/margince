// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A post is named by its first delivered item. A post that carried only items
// filed elsewhere takes the first one it carried. An item left pending never names it.
func TestANativePostIsNamedByItsFirstFiledCarriedItem(t *testing.T) {
	unfiled, filed, alone := ids.NewV7(), ids.NewV7(), ids.NewV7()
	for name, tc := range map[string]struct {
		lines outboundLines
		want  ids.UUID
	}{
		"a filed item after an unfiled one": {
			outboundLines{carried: []ids.UUID{unfiled, filed}, unfiled: []chatlinks.Item{{ID: unfiled}}}, filed,
		},
		"only unfiled items": {
			outboundLines{carried: []ids.UUID{alone}, unfiled: []chatlinks.Item{{ID: alone}}}, alone,
		},
	} {
		if got := tc.lines.postID(); got != tc.want {
			t.Errorf("%s: post named %s, want %s", name, got, tc.want)
		}
	}
}
