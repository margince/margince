// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// A messaging account's row and System health must agree on which failures only
// an admin ends. Both wait for any other failure to run out of retries. A class
// on one side only makes the row ask for new credentials while System health
// stays silent, or the reverse.

import (
	"regexp"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const frontendBusinessHealth = "../frontend/src/features/capture/connectors.businesshealth.ts"

var (
	tsCredentialClasses = regexp.MustCompile(`CREDENTIAL_ERROR_CLASSES: ReadonlySet<string> = new Set\(\[([^\]]*)\]\)`)
	tsQuotedClass       = regexp.MustCompile(`["']([a-z_]+)["']`)
)

func TestTheRowsCredentialChatClassesMatchTheServers(t *testing.T) {
	t.Parallel()
	source, err := gatekit.ReadText(frontendBusinessHealth)
	if err != nil {
		t.Fatalf("reading the business row's health rules: %v", err)
	}
	set := tsCredentialClasses.FindStringSubmatch(gatekit.TSWithoutComments(source))
	if set == nil {
		t.Fatalf("%s no longer declares CREDENTIAL_ERROR_CLASSES as a Set literal; this gate reads a shape that is gone", frontendBusinessHealth)
	}
	var inTS []string
	for _, m := range tsQuotedClass.FindAllStringSubmatch(set[1], -1) {
		inTS = append(inTS, m[1])
	}
	if len(inTS) == 0 {
		t.Fatal("no class parsed out of the frontend set; a gate that reads nothing agrees with everything")
	}
	inGo := capture.CredentialChatClasses()
	for _, class := range inGo {
		if !slices.Contains(inTS, class) {
			t.Errorf("%s is a credential fault on the server and not on the row: System health asks an admin while the row waits for retries", class)
		}
	}
	for _, class := range inTS {
		if !slices.Contains(inGo, class) {
			t.Errorf("%s is a credential fault on the row and not on the server: the row asks an admin while System health waits for retries", class)
		}
	}
}
