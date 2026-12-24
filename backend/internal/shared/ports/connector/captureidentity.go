// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"slices"
	"strings"

	"github.com/margince/margince/backend/pkg/extension"
)

// captureSourceSystems are the natural-key namespaces capture files under,
// besides mail: calendars and chat networks. A client able to write one could
// take a key before the message it names arrives.
//
// Held by: TestEveryCaptureProviderIsAReservedIdentity
// (backend/internal/modules/capture/captureidentity_test.go)
var captureSourceSystems = []string{"gcal", "graphcal", "telegram", "telegram_business", "whatsapp", "zalo_oa"}

// IsCaptureSourceSystem reports whether capture keys records on sourceSystem,
// a unit's own sources included. No client may claim one.
func IsCaptureSourceSystem(sourceSystem string) bool {
	return sourceSystem == EmailSourceSystem || slices.Contains(captureSourceSystems, sourceSystem) ||
		strings.HasPrefix(sourceSystem, extension.QualifiedPrefix)
}
