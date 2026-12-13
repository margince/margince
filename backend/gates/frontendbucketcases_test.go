// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// The Home rail sorts a Focus card into the summary's buckets as bucketOf does.
// The attention package runs bucketOf over its bucketcases.json and checks the
// table reaches every bucket; this holds the browser's twin to the same table.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const frontendBucketTwin = "../frontend/src/features/brief/brief.horizon.test.tsx"

func TestTheRailsBucketTwinReadsTheSharedCases(t *testing.T) {
	t.Parallel()
	source, err := gatekit.ReadText(frontendBucketTwin)
	if err != nil {
		t.Fatalf("reading the rail's bucket twin: %v", err)
	}
	code := gatekit.TSWithoutComments(source)
	for _, needed := range []string{
		"backend/internal/compose/attention/testdata/bucketcases.json",
		"it.each(bucketCases)",
		"pressureOf(item)",
	} {
		if !strings.Contains(code, needed) {
			t.Errorf("%s no longer has %q: the browser's reading of a row's bucket is unchecked against bucketOf", frontendBucketTwin, needed)
		}
	}
}
