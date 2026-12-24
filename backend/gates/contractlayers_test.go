// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

import (
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// platformContractPackages are the contract packages production platform and
// shared code may import. Every module imports a store kit, so a tag package
// imported here would make a change to that tag recompile every module.
var platformContractPackages = map[string]bool{
	contractImportPath + "/common": true,
	contractImportPath + "/events": true,
}

// Platform and shared code import no contract package but common and events.
func TestPlatformCodeImportsOnlyTheSharedContractPackages(t *testing.T) {
	t.Parallel()
	imports := 0
	for _, root := range []string{"internal/platform", "internal/shared"} {
		err := gatekit.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			for _, imported := range contractImportsOf(t, path) {
				imports++
				if !platformContractPackages[imported] {
					t.Errorf("%s imports %s; platform code may use only common and events. "+
						"Mark the schema it needs `x-shared-model: true` in api/crm.yaml and run make gen", path, imported)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if imports == 0 {
		t.Fatal("no platform file imports a contract package; the walk or the import path is broken")
	}
}

func contractImportsOf(t *testing.T, path string) []string {
	t.Helper()
	file, err := gatekit.ParseFileWithoutComments(filepath.Clean(path))
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	var out []string
	for _, spec := range file.Imports {
		imported, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr == nil && (imported == contractImportPath || strings.HasPrefix(imported, contractImportPath+"/")) {
			out = append(out, imported)
		}
	}
	return out
}
