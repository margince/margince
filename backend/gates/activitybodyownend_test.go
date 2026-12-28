// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// bodyWriterFloor is the number of text-writing clauses the tree held when this
// gate was written. A reader that stops seeing statements reports fewer.
const bodyWriterFloor = 14

// activityWrite is a statement that writes the activity table.
var activityWrite = regexp.MustCompile(`(?i)\bUPDATE\s+activity\b|\bINSERT\s+INTO\s+activity\b`)

// Search cuts a mail body at activity.body_own_end, which Go computes from the
// body and subject. A writer that changes either and leaves the end cuts the
// text at the old place. The same writers carry closes_thread, which Go decides
// from the same text. The census reads the Go statements outside test files.
func TestEveryWriterOfAnActivityBodySetsWhereTheSendersTextEnds(t *testing.T) {
	t.Parallel()
	writers := 0
	for _, path := range handWrittenGoSources(t) {
		where := filepath.ToSlash(path)
		if strings.HasSuffix(where, "_test.go") {
			continue
		}
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", where, err)
		}
		for _, statement := range gatekit.SQLStatementsOf(file) {
			found, unpaired := gatekit.ActivityTextWrites(statement)
			writers += found
			if activityWrite.MatchString(statement) && strings.Contains(statement, "body_own_end") && !strings.Contains(statement, "closes_thread") {
				t.Errorf("%s writes activity.body_own_end and not closes_thread, so the stored closing answer is read against text it was not decided from. "+
					"Set it from salutation.ClosesThread, or to NULL beside a rewritten body:\n  %s",
					where, gatekit.FirstLineOf(strings.TrimSpace(statement)))
			}
			if unpaired > 0 {
				t.Errorf("%s writes activity.body or subject and not body_own_end, so search cuts the text where the old one ended. "+
					"Set it from mailquote.OwnEnd, or to NULL beside a cleared body:\n  %s",
					where, gatekit.FirstLineOf(strings.TrimSpace(statement)))
			}
		}
	}
	if writers < bodyWriterFloor {
		t.Fatalf("read %d writers of activity text, under the %d the tree held: the census no longer sees them",
			writers, bodyWriterFloor)
	}
}
