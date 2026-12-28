// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// The app has a sentence for every reason a delivery can stop, so a sender never reads the neutral one for a known cause.
//
// The table also holds the consent engine's codes, so only the server's list is checked against it.

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
)

const (
	frontendDeliveryReasons  = "../frontend/src/lib/deliveryreason.ts"
	deliveryReasonTable      = "const REASON_KEYS: Readonly<Record<string, MessageKey>> = {"
	minDeliveryReasonsServed = 20
)

var tsDeliveryReasonEntry = regexp.MustCompile(`(?m)^\s*([a-z_]+):\s*"deliveryReason\.\w+"`)

func TestTheAppWordsEveryReasonADeliveryStops(t *testing.T) {
	t.Parallel()
	source, err := gatekit.ReadText(frontendDeliveryReasons)
	if err != nil {
		t.Fatalf("reading the delivery reason table: %v", err)
	}
	start := indexAfter(source, deliveryReasonTable)
	if start < 0 {
		t.Fatalf("%s no longer declares %q, so this gate reads nothing", frontendDeliveryReasons, deliveryReasonTable)
	}
	end := indexAfter(source[start:], "};")
	if end < 0 {
		t.Fatalf("%s: the delivery reason table is unterminated", frontendDeliveryReasons)
	}
	worded := map[string]bool{}
	for _, entry := range tsDeliveryReasonEntry.FindAllStringSubmatch(gatekit.TSWithoutComments(source[start:start+end]), -1) {
		worded[entry[1]] = true
	}

	codes := gatekit.PackageStringConstants(t, filepath.Join(gatekit.ModuleRoot(t), "internal", "shared", "kernel", "deliveryreason"))
	if len(codes) < minDeliveryReasonsServed {
		t.Fatalf("read %d delivery reason codes, want at least %d", len(codes), minDeliveryReasonsServed)
	}
	for name, code := range codes {
		// Unknown is the one code whose sentence is the neutral one.
		if code != deliveryreason.Unknown && !worded[code] {
			t.Errorf("deliveryreason.%s (%q) has no sentence in %s, so the app shows its neutral one. Add the code there with a key in en.ts, de.ts and vi.ts", name, code, frontendDeliveryReasons)
		}
	}
}
