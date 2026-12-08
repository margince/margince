// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// The workspace table no longer exists. A statement that reads or writes it
// fails only when it runs, and a path that no test reaches would ship broken.
// This gate reads every production Go string and every non-historical .sql file
// for such a statement, so the failure shows at the commit.
//
// Shipped migrations are exempt by location (backend/migrations/), because they
// describe the schema as it was and never run against a later one on their own.
// That covers the two migrations that copy the table and drop it, which must
// name it.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// workspaceStatement matches a statement that names the dropped table. The word
// boundary after "workspace" keeps workspace_email_domain and its siblings out.
var workspaceStatement = regexp.MustCompile(`(?i)\b(from|join|into|update|delete\s+from)\s+(public\.)?workspace\b`)

// companyKeyName is what database.InstallationCompanyKey resolves to, so a
// statement built from the constant is read as the text it produces.
const companyKeyName = "installation_company"

var droppedTableRoots = []string{".", "../scripts", "../extensions"}

// qualifiedCompanyKey is the exported constant spelled with its package. The
// string reader resolves bare names, so the qualifier is dropped before it reads.
var qualifiedCompanyKey = regexp.MustCompile(`\b\w+\.InstallationCompanyKey\b`)

// workspaceStatementsInGo returns each statement of src, `+` chains and
// constants folded, that names the dropped table.
func workspaceStatementsInGo(t *testing.T, name, src string) []string {
	t.Helper()
	src = qualifiedCompanyKey.ReplaceAllString(src, "InstallationCompanyKey")
	file, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", name, err)
	}
	return workspaceStatementsOf(file)
}

// workspaceStatementsInFile is workspaceStatementsInGo for a file of the tree.
// A file with no qualified key to rewrite is read from the tree gates share.
func workspaceStatementsInFile(t *testing.T, path, body string) []string {
	t.Helper()
	if qualifiedCompanyKey.MatchString(body) {
		return workspaceStatementsInGo(t, path, body)
	}
	file, err := gatekit.ParseFile(path, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	return workspaceStatementsOf(file)
}

func workspaceStatementsOf(file *ast.File) []string {
	consts := map[string]string{"InstallationCompanyKey": companyKeyName}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Names) != len(spec.Values) {
			return true
		}
		for i, value := range spec.Values {
			if text, isString := gatekit.StringExpr(value, consts, gatekit.FoldStrict); isString {
				consts[spec.Names[i].Name] = text
			}
		}
		return true
	})
	var found []string
	for _, statement := range gatekit.SQLStatementsWithConstants(file, consts) {
		if workspaceStatement.MatchString(statement) {
			found = append(found, statement)
		}
	}
	return found
}

// workspaceStatementsInSQL returns the lines of a SQL file that name the dropped
// table in a statement, leaving out -- comments.
func workspaceStatementsInSQL(src string) []string {
	var found []string
	for line := range strings.SplitSeq(src, "\n") {
		code, _, _ := strings.Cut(line, "--")
		if workspaceStatement.MatchString(code) {
			found = append(found, strings.TrimSpace(code))
		}
	}
	return found
}

func TestNothingReadsOrWritesTheDroppedWorkspaceTable(t *testing.T) {
	t.Parallel()
	read := 0
	for _, root := range droppedTableRoots {
		err := gatekit.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			slashed := filepath.ToSlash(path)
			if d.IsDir() {
				switch d.Name() {
				case ".git", "node_modules", "vendor":
					return fs.SkipDir
				}
				if slashed == "migrations" {
					return fs.SkipDir
				}
				return nil
			}
			isGo := strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
			if !isGo && !strings.HasSuffix(path, ".sql") {
				return nil
			}
			body, err := gatekit.ReadText(path)
			if err != nil {
				return err
			}
			read++
			var found []string
			if isGo {
				found = workspaceStatementsInFile(t, path, body)
			} else {
				found = workspaceStatementsInSQL(body)
			}
			for _, statement := range found {
				t.Errorf("%s names the dropped workspace table in %q. The installation's company is the installation_company row of installation_state; read it through database.LiveWorkspace.", slashed, statement)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if read < 1000 {
		t.Fatalf("read %d files, want at least 1000: the walk lost the tree", read)
	}
}

func TestTheDroppedTableGateSeesWhatItIsMeantToSee(t *testing.T) {
	t.Parallel()
	goRed := map[string]string{
		"a read":             "package p\nconst q = `SELECT id FROM workspace WHERE archived_at IS NULL`\n",
		"a write in a call":  "package p\nfunc f() { exec(\"INSERT INTO workspace DEFAULT VALUES\") }\n",
		"a qualified update": "package p\nvar q = \"UPDATE public.workspace SET archived_at = now()\"\n",
		"a concatenation":    "package p\nconst table = \"workspace\"\nvar q = \"DELETE FROM \" + table\n",
		"built from the key": "package p\nvar q = \"SELECT 1 FROM installation_state WHERE key = '\" + database.InstallationCompanyKey + \"' AND x IN (SELECT 1 FROM \" + \"workspace)\"\n",
	}
	for name, src := range goRed {
		if len(workspaceStatementsInGo(t, "fixture.go", src)) == 0 {
			t.Errorf("%s: the gate stayed green over a Go string that touches the dropped table", name)
		}
	}
	goGreen := map[string]string{
		"a sibling table": "package p\nconst q = `SELECT * FROM workspace_email_domain`\n",
		"prose":           "package p\n// reads FROM workspace rows\nvar q = \"the workspace is one company\"\n",
		"the company key": "package p\nvar q = \"SELECT 1 FROM installation_state WHERE key = '\" + database.InstallationCompanyKey + \"'\"\n",
	}
	for name, src := range goGreen {
		if found := workspaceStatementsInGo(t, "fixture.go", src); len(found) != 0 {
			t.Errorf("%s: the gate turned red over %v", name, found)
		}
	}
	if len(workspaceStatementsInSQL("BEGIN;\nINSERT INTO workspace (id) VALUES (uuidv7());\nCOMMIT;\n")) == 0 {
		t.Error("the gate stayed green over a .sql file that writes the dropped table")
	}
	if found := workspaceStatementsInSQL("-- SELECT id FROM workspace\nSELECT 1 FROM workspace_email_domain;\n"); len(found) != 0 {
		t.Errorf("the gate turned red over a comment or a sibling table: %v", found)
	}
}
