// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H1

//go:build !integration

package gates

// Every event type a mutation emits is read back by an integration test that
// sees its outbox row and the ledger row beside it.
//
// The emitted types come from the ownership census. A type is read back when one
// integration test file names it and reads event_outbox and audit_log or system_log.
// unreadeventtypes.txt holds the rest; the unit is the type, not the emit site.

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const unreadEventRegisterPath = "unreadeventtypes.txt"

// readbackFloor sits below the files that read both tables today. Fewer means
// the walk or a table pattern stopped seeing tests, and every type would land
// in the register for that reason alone.
const readbackFloor = 150

var (
	outboxReadPattern = gatekit.TableReadPattern("event_outbox")
	ledgerReadPattern = regexp.MustCompile(gatekit.TableReadPattern("audit_log").String() + "|" +
		gatekit.TableReadPattern("system_log").String())
)

func TestEveryEmittedEventTypeIsReadBackByAnIntegrationTest(t *testing.T) {
	t.Parallel()
	emitted := slices.Sorted(maps.Keys(collectEmitSites(t)))
	files := integrationReadbackLiterals(t)
	if len(files) < readbackFloor {
		t.Fatalf("found %d integration test files that read event_outbox and a ledger table, under the "+
			"floor of %d: the walk or a table pattern has stopped seeing the tests", len(files), readbackFloor)
	}
	readBack := readBackEventTypes(emitted, files)
	unread := map[string]bool{}
	for _, eventType := range emitted {
		if !readBack[eventType] {
			unread[eventType] = true
		}
	}
	t.Logf("%d of %d emitted event types are read back by %d integration test files",
		len(readBack), len(emitted), len(files))
	assertUnreadRegisterMatches(t, unread, emitted)
}

// assertUnreadRegisterMatches holds the register equal to the unread set, so
// a new type cannot join it unseen and a tested one cannot stay in it.
func assertUnreadRegisterMatches(t *testing.T, unread map[string]bool, emitted []string) {
	t.Helper()
	recorded := registerEntries(t, unreadEventRegisterPath)
	if !slices.IsSorted(recorded) || len(slices.Compact(slices.Clone(recorded))) != len(recorded) {
		t.Errorf("%s must be sorted with one line per type", unreadEventRegisterPath)
	}
	for _, eventType := range recorded {
		switch {
		case !slices.Contains(emitted, eventType):
			t.Errorf("%s lists %s, which nothing emits: remove the line", unreadEventRegisterPath, eventType)
		case !unread[eventType]:
			t.Errorf("%s lists %s, which an integration test now reads back: remove the line, so the "+
				"type cannot lose its test again unseen", unreadEventRegisterPath, eventType)
		}
	}
	for _, eventType := range slices.Sorted(maps.Keys(unread)) {
		if !slices.Contains(recorded, eventType) {
			t.Errorf("event type %s is emitted, and no integration test reads it back. Write one that "+
				"runs the mutation, then reads its event_outbox row naming %q and the audit_log row "+
				"its trace names. Adding the type to %s is a hand edit a reviewer has to agree to",
				eventType, eventType, unreadEventRegisterPath)
		}
	}
}

// integrationReadbackLiterals answers the string literals of each test file
// the integration lane runs, in backend and the extensions, that reads both
// tables.
func integrationReadbackLiterals(t *testing.T) [][]string {
	t.Helper()
	var files [][]string
	for _, root := range []string{".", "../extensions"} {
		err := gatekit.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") || !isIntegrationTagged(path) {
				return err
			}
			raw, err := gatekit.ReadFile(path)
			if err != nil {
				return err
			}
			// A file that never spells the outbox cannot match its pattern, so
			// parsing it would change no answer.
			if !bytes.Contains(raw, []byte("event_outbox")) {
				return nil
			}
			file, err := gatekit.ParseFile(path, 0)
			if err != nil {
				return err
			}
			if readsBothTables(path, file) {
				files = append(files, stringLiteralsOf(file))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func readsBothTables(path string, file *ast.File) bool {
	return gatekit.FileReadsTable(path, file, outboxReadPattern) && gatekit.FileReadsTable(path, file, ledgerReadPattern)
}

func stringLiteralsOf(file *ast.File) []string {
	var literals []string
	ast.Inspect(file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok {
			if text, isString := gatekit.LiteralText(lit); isString {
				literals = append(literals, text)
			}
		}
		return true
	})
	return literals
}

// readBackEventTypes answers which emitted types the files' literals name. A
// literal counts wherever it sits, prose included. A helper's read in another
// file does not count, and nothing looks for the domain row.
func readBackEventTypes(emitted []string, files [][]string) map[string]bool {
	readBack := map[string]bool{}
	for _, literals := range files {
		for _, text := range literals {
			for _, word := range eventTypeWords(text) {
				if slices.Contains(emitted, word) {
					readBack[word] = true
				}
			}
		}
	}
	return readBack
}

// eventTypeWords splits a literal at every rune an event type cannot hold, so
// deal.updated_at never reads as deal.updated.
func eventTypeWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return r != '_' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func TestTheReadbackCensusCreditsOnlyAFileReadingBothTables(t *testing.T) {
	t.Parallel()
	emitted := []string{"deal.updated", "lead.created"}
	cases := []struct {
		name, body string
		want       []string
	}{
		{"the types in the outbox query, the audit row read beside it",
			"q(`SELECT envelope FROM event_outbox WHERE envelope->>'type' = ANY('{deal.updated,lead.created}')`)\n" +
				"q(`SELECT count(*) FROM audit_log WHERE entity_id = $1`)", []string{"deal.updated", "lead.created"}},
		{"the type handed to a helper that reads the outbox, system_log as the ledger",
			"readOutbox(\"lead.created\")\nq(`SELECT envelope FROM event_outbox WHERE envelope->>'type' = $1`)\n" +
				"q(`SELECT id FROM system_log`)", []string{"lead.created"}},
		{"no ledger read", "q(`SELECT envelope FROM event_outbox WHERE envelope->>'type' = 'deal.updated'`)", nil},
		{"no outbox read", "q(`SELECT count(*) FROM audit_log a WHERE a.action = 'deal.updated'`)", nil},
		{"a column whose name starts with the type",
			"q(`SELECT deal.updated_at FROM event_outbox JOIN audit_log ON true`)", nil},
	}
	for _, c := range cases {
		source := "package fixture\n\nfunc f() {\n" + c.body + "\n}\n"
		file, err := parser.ParseFile(token.NewFileSet(), "fixture_test.go", source, 0)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		if readsBothTables("fixture_test.go", file) {
			got = slices.Sorted(maps.Keys(readBackEventTypes(emitted, [][]string{stringLiteralsOf(file)})))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: credited %v, want %v", c.name, got, c.want)
		}
	}
}
