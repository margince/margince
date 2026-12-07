// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package migrations

// A migration that waits for a data task says only what nothing later can need.
//
// dbmigrate defers such a file until its task finished, then applies it after
// every version above it. That order is safe only for a file that creates
// nothing a later migration or the code could build on. Anything else would
// make an installation's schema depend on when its task finished.

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
)

// terminalStatements are the only statements a gated up-migration may say.
var terminalStatements = []*regexp.Regexp{
	regexp.MustCompile(`(?is)^alter\s+table\s+(if\s+exists\s+)?(only\s+)?[\w".]+\s+validate\s+constraint\s+[\w"]+$`),
	regexp.MustCompile(`(?is)^alter\s+table\s+(if\s+exists\s+)?(only\s+)?[\w".]+\s+drop\s+(column|constraint)\s+(if\s+exists\s+)?[\w"]+(\s+restrict)?$`),
	regexp.MustCompile(`(?is)^drop\s+index\s+(concurrently\s+)?(if\s+exists\s+)?[\w".]+(\s+restrict)?$`),
	regexp.MustCompile(`(?is)^drop\s+table\s+(if\s+exists\s+)?[\w".]+(\s+restrict)?$`),
	regexp.MustCompile(`(?is)^set\s+local\s+lock_timeout\s*=\s*'\w+'$`),
}

// TestEveryGatedMigrationSaysOnlyTerminalStatements reads every embedded
// namespace, so a gated file in a namespace added later is judged too.
func TestEveryGatedMigrationSaysOnlyTerminalStatements(t *testing.T) {
	t.Parallel()
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		t.Fatalf("reading the embedded migration namespaces: %v", err)
	}
	seen, gated := 0, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		loaded, err := dbmigrate.Load(files, entry.Name())
		if err != nil {
			t.Fatalf("loading %s: %v", entry.Name(), err)
		}
		for _, m := range loaded {
			seen++
			task, err := m.AfterDataTask()
			if err != nil {
				t.Fatal(err)
			}
			if task != "" {
				gated++
				checkTerminalStatements(t, entry.Name(), m)
			}
		}
	}
	// The ai_call token floors are the first gated file. A count below it means
	// this gate stopped reading the tree, or the marker stopped being read.
	if seen < 300 || gated < 1 {
		t.Fatalf("this gate judged %d migration(s), %d of them gated; it expects at least 300 and 1", seen, gated)
	}
}

func checkTerminalStatements(t *testing.T, namespace string, m dbmigrate.Migration) {
	t.Helper()
	for statement := range strings.SplitSeq(m.UpSQL, ";") {
		bare := strings.TrimSpace(stripSQLComments(statement))
		if bare == "" || matchesAny(terminalStatements, bare) {
			continue
		}
		t.Errorf("%s %s_%s waits for a data task and says:\n\t%s\nIt may apply after migrations "+
			"above it, so it may only validate a constraint, drop a column, constraint, index or table "+
			"without CASCADE, or set its lock wait. Move the rest to a migration of its own.",
			namespace, m.Version, m.Name, bare)
	}
}

func matchesAny(patterns []*regexp.Regexp, statement string) bool {
	for _, p := range patterns {
		if p.MatchString(statement) {
			return true
		}
	}
	return false
}

// The gate refuses each statement that something later could build on, and a
// CASCADE that could drop more than the file names.
func TestTheGatedShapeRefusesWhatALaterMigrationCouldNeed(t *testing.T) {
	t.Parallel()
	for _, refused := range []string{
		"ALTER TABLE ai_call ADD CONSTRAINT x CHECK (tokens_in >= 0)",
		"ALTER TABLE ai_call ADD COLUMN x int",
		"ALTER TABLE ai_call DROP COLUMN x CASCADE",
		"ALTER TABLE ai_call VALIDATE CONSTRAINT x, ADD COLUMN y int",
		"DROP TABLE ai_call CASCADE",
		"UPDATE ai_call SET tokens_in = 0",
		"CREATE INDEX x ON ai_call (id)",
		"SET lock_timeout = '3s'",
	} {
		if matchesAny(terminalStatements, refused) {
			t.Errorf("a gated migration may say %q", refused)
		}
	}
	for _, admitted := range []string{
		"ALTER TABLE ai_call VALIDATE CONSTRAINT ai_call_tokens_in_not_negative",
		"ALTER TABLE activity DROP COLUMN IF EXISTS legacy_duration",
		"ALTER TABLE ONLY activity DROP CONSTRAINT activity_old_check",
		"DROP INDEX IF EXISTS idx_old",
		"DROP TABLE IF EXISTS retired_cache",
		"SET LOCAL lock_timeout = '3s'",
	} {
		if !matchesAny(terminalStatements, admitted) {
			t.Errorf("a gated migration may not say %q", admitted)
		}
	}
}
