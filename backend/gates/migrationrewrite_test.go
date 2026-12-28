// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// Applied migrations are immutable; the ratchet starts after the task ledger exists.
const migrationRewriteBaseline = "1792499838"

type rewriteToken struct {
	text   string
	quoted bool
}

func rewriteTokens(sql string) ([]rewriteToken, error) {
	var out []rewriteToken
	for i := 0; i < len(sql); {
		if n, closed := gatekit.SQLSpanAt(sql, i); n > 0 {
			if !closed {
				return nil, errors.New("unterminated SQL span")
			}
			if len(out) > 0 && out[len(out)-1].text == "do" && readOnlyMigrationGuard(sql[i:i+n]) {
				out = out[:len(out)-1]
			}
			i += n
			continue
		}
		c := sql[i]
		if c == '"' {
			var name strings.Builder
			i++
			closed := false
			for i < len(sql) {
				if sql[i] == '"' {
					i++
					if i == len(sql) || sql[i] != '"' {
						closed = true
						break
					}
				}
				name.WriteByte(sql[i])
				i++
			}
			if !closed {
				return nil, errors.New("unterminated SQL identifier")
			}
			out = append(out, rewriteToken{text: name.String(), quoted: true})
			continue
		}
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			start := i
			i++
			for i < len(sql) && (sql[i] == '_' || sql[i] == '$' || sql[i] >= 'a' && sql[i] <= 'z' || sql[i] >= 'A' && sql[i] <= 'Z' || sql[i] >= '0' && sql[i] <= '9') {
				i++
			}
			out = append(out, rewriteToken{text: strings.ToLower(sql[start:i])})
			continue
		}
		if c == '.' || c == ';' || c == '(' || c == ')' {
			out = append(out, rewriteToken{text: string(c)})
		}
		i++
	}
	return out, nil
}

func rewriteTable(tokens []rewriteToken, at int) string {
	if at < len(tokens) && tokens[at].text == "only" && !tokens[at].quoted {
		at++
	}
	if at >= len(tokens) || tokens[at].text == "(" {
		return "*"
	}
	var name strings.Builder
	name.WriteString(tokens[at].text)
	for at+2 < len(tokens) && tokens[at+1].text == "." {
		name.WriteString(".")
		name.WriteString(tokens[at+2].text)
		at += 2
	}
	return name.String()
}

var bareSelectOne = regexp.MustCompile(`(?i)^\s*(SET\s+LOCAL\s+lock_timeout\s*=\s*'[0-9]+(ms|s|min)?'\s*;\s*)?SELECT\s+1\s*;?\s*$`)

// rewriteTokens drops numbers and strings, so SELECT 1 and SELECT 12 differ only in the text.
func changesNothing(sql string) bool {
	var statements strings.Builder
	for i := 0; i < len(sql); {
		n, _ := gatekit.SQLSpanAt(sql, i)
		switch {
		case n == 0:
			statements.WriteByte(sql[i])
			n = 1
		case strings.HasPrefix(sql[i:], "--"), strings.HasPrefix(sql[i:], "/*"):
			statements.WriteByte(' ')
		default:
			statements.WriteString(sql[i : i+n])
		}
		i += n
	}
	return bareSelectOne.MatchString(statements.String())
}

func migrationRewrites(sql string) ([]string, error) {
	tokens, err := rewriteTokens(sql)
	if err != nil {
		return nil, err
	}
	if changesNothing(sql) {
		return nil, nil
	}
	found := map[string]bool{}
	start := 0
	triggerCreated := false
	for i, token := range tokens {
		if !token.quoted && token.text == ";" {
			if triggerCreated && i > start {
				found["*"] = true
			}
			triggerCreated = triggerCreated || createsTrigger(tokens[start:i])
			collectRewrites(tokens[start:i], found)
			start = i + 1
		}
	}
	if triggerCreated && start < len(tokens) {
		found["*"] = true
	}
	collectRewrites(tokens[start:], found)
	out := make([]string, 0, len(found))
	for table := range found {
		out = append(out, table)
	}
	slices.Sort(out)
	return out, nil
}

func collectRewrites(tokens []rewriteToken, found map[string]bool) {
	if len(tokens) == 0 || tokens[0].text == "grant" || tokens[0].text == "revoke" {
		return
	}
	insertTable := ""
	storedResult := createsStoredResult(tokens)
	for i, token := range tokens {
		if token.quoted {
			continue
		}
		switch token.text {
		case "do", "call", "truncate", "with", "values", "(", "copy", "refresh":
			// Procedural calls and bulk removal need review even when their target is indirect.
			if i == 0 {
				found["*"] = true
			}
		case "insert", "merge":
			if i+1 < len(tokens) && tokens[i+1].text == "into" {
				insertTable = rewriteTable(tokens, i+2)
				if token.text == "merge" {
					found[insertTable] = true
				}
			}
		case "select":
			if i == 0 || storedResult {
				found["*"] = true
			}
			if insertTable != "" {
				found[insertTable] = true
			}
		case "table":
			if storedResult && i > 0 && tokens[i-1].text == "as" {
				found["*"] = true
			}
		case "update":
			if table := updatedTable(tokens, i, insertTable); table != "" {
				found[table] = true
			}
		case "delete":
			if i+1 < len(tokens) && tokens[i+1].text == "from" {
				found[rewriteTable(tokens, i+2)] = true
			}
		}
	}
}

func updatedTable(tokens []rewriteToken, at int, insertTable string) string {
	if at > 0 && slices.Contains([]string{"for", "on", "before", "after", "or", "of"}, tokens[at-1].text) {
		return ""
	}
	if at > 2 && tokens[at-3].text == "for" && tokens[at-2].text == "no" && tokens[at-1].text == "key" {
		return ""
	}
	table := rewriteTable(tokens, at+1)
	if table == "set" && insertTable != "" {
		return insertTable
	}
	return table
}

type rewriteWaiver struct{ tables []string }

func rewriteWaivers(body string) (map[string]rewriteWaiver, error) {
	out := map[string]rewriteWaiver{}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, "|", 3)
		if len(fields) != 3 {
			return nil, errors.New("expected migration filename | tables | bounded reason")
		}
		file, tables, reason := strings.TrimSpace(fields[0]), strings.TrimSpace(fields[1]), strings.TrimSpace(fields[2])
		if filepath.Base(file) != file || !strings.HasSuffix(file, ".sql") || tables == "" || len(strings.Fields(reason)) < 5 {
			return nil, fmt.Errorf("incomplete bounded rewrite waiver: %s", line)
		}
		if _, exists := out[file]; exists {
			return nil, fmt.Errorf("duplicate rewrite waiver: %s", file)
		}
		names := strings.Split(tables, ",")
		for i := range names {
			names[i] = strings.TrimSpace(names[i])
		}
		slices.Sort(names)
		if slices.Contains(names, "") || len(slices.Compact(slices.Clone(names))) != len(names) {
			return nil, fmt.Errorf("empty or duplicate waiver table: %s", file)
		}
		out[file] = rewriteWaiver{tables: names}
	}
	return out, nil
}

func TestCoreMigrationsKeepLargeCorrectionsInDataTasks(t *testing.T) {
	t.Parallel()
	raw, err := gatekit.ReadText("migrationrewrites.txt")
	if err != nil {
		t.Fatal(err)
	}
	waivers, err := rewriteWaivers(raw)
	if err != nil {
		t.Fatal(err)
	}
	files, err := gatekit.Glob("migrations/core/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("core migration census: %d files, %v", len(files), err)
	}
	findings, err := migrationRewriteErrors(files, waivers)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		t.Error(finding)
	}
}

func TestOnlyABareSelectOneNeedsNoRewriteWaiver(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, sql string
		exempt    bool
	}{
		{"bare", "SELECT 1;", true},
		{"no semicolon", "select 1\n", true},
		{"commented", "-- keeps the rows; DELETE FROM t\n/* a; /* b */ */ SELECT 1; -- done", true},
		{"lock timeout", "SET LOCAL lock_timeout = '5s';\n\nSELECT 1;", true},
		{"lock timeout in milliseconds", "SET LOCAL lock_timeout='500ms'; SELECT 1;", true},
		{"table read", "SELECT 1 FROM t;", false},
		{"function call", "SELECT f();", false},
		{"call beside the one", "SELECT 1, f();", false},
		{"second statement", "SELECT 1; DELETE FROM t;", false},
		{"second statement after a comment", "SELECT 1; -- done\nDELETE FROM t;", false},
		{"second statement after a carriage return", "SELECT 1; -- done\rDELETE FROM t;", false},
		{"statement before", "DELETE FROM t; SELECT 1;", false},
		{"second select", "SELECT 1; SELECT 1;", false},
		{"longer number", "SELECT 12;", false},
		{"decimal", "SELECT 1.5;", false},
		{"string", "SELECT '1';", false},
		{"quoted name holding a comment mark", `SELECT 1 "--"; DELETE FROM t;`, false},
		{"other parameter", "SET LOCAL statement_timeout = '5s'; SELECT 1;", false},
		{"session-wide lock timeout", "SET lock_timeout = '5s'; SELECT 1;", false},
		{"two parameters", "SET LOCAL lock_timeout = '5s'; SET LOCAL role = 'x'; SELECT 1;", false},
		{"lock timeout before a table read", "SET LOCAL lock_timeout = '5s'; SELECT 1 FROM t;", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			name := rewriteFixtureName(t, "noop")
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(tc.sql), 0o600); err != nil {
				t.Fatal(err)
			}
			unwaived, err := migrationRewriteErrors([]string{path}, map[string]rewriteWaiver{})
			if err != nil || (len(unwaived) == 0) != tc.exempt {
				t.Errorf("without a row: findings=%v error=%v, want exempt=%v", unwaived, err, tc.exempt)
			}
			if !tc.exempt {
				return
			}
			waived, err := migrationRewriteErrors([]string{path}, map[string]rewriteWaiver{name: {tables: []string{"*"}}})
			if err != nil || len(waived) != 1 || !strings.Contains(waived[0], "waiver is stale") {
				t.Errorf("with a row: findings=%v error=%v, want the row reported as stale", waived, err)
			}
		})
	}
}

func migrationRewriteErrors(files []string, waivers map[string]rewriteWaiver) ([]string, error) {
	var findings []string
	for _, file := range files {
		name := filepath.Base(file)
		version, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("migration has no version: %s", name)
		}
		if version <= migrationRewriteBaseline {
			continue
		}
		raw, err := gatekit.ReadText(file)
		if err != nil {
			return nil, err
		}
		tables, err := migrationRewrites(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		waiver, waived := waivers[name]
		if waived {
			if !slices.Equal(tables, waiver.tables) {
				findings = append(findings, fmt.Sprintf("%s rewrite waiver is stale: declares %v, found %v", name, waiver.tables, tables))
			}
			delete(waivers, name)
		} else if len(tables) > 0 {
			findings = append(findings, fmt.Sprintf("%s rewrites %v: use a bounded data task, or declare why these tables are small in migrationrewrites.txt", name, tables))
		}
	}
	for file := range waivers {
		findings = append(findings, "stale migration rewrite waiver: "+file)
	}
	return findings, nil
}

func createsTrigger(tokens []rewriteToken) bool {
	if len(tokens) < 2 || tokens[0].text != "create" {
		return false
	}
	at := 1
	if len(tokens) > 3 && tokens[at].text == "or" && tokens[at+1].text == "replace" {
		at += 2
	}
	if tokens[at].text == "event" {
		at++
	}
	return at < len(tokens) && !tokens[at].quoted && tokens[at].text == "trigger"
}

func createsStoredResult(tokens []rewriteToken) bool {
	if len(tokens) < 2 || tokens[0].text != "create" {
		return false
	}
	at := 1
	for at < len(tokens) && slices.Contains([]string{"global", "local", "temp", "temporary", "unlogged"}, tokens[at].text) {
		at++
	}
	if at >= len(tokens) || tokens[at].quoted {
		return false
	}
	return tokens[at].text == "table" || tokens[at].text == "materialized" && at+1 < len(tokens) && tokens[at+1].text == "view"
}
