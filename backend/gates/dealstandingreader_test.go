// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

import (
	"go/ast"
	"path/filepath"
	"strings"
	"testing"
)

// standingDocumentReaders are the files allowed to call ReadStandingsTx.
// The document it returns was computed as the deal's owner and cites records
// the actual reader may not open. compose/dealstatus's ReadAsTx admits each
// cited activity and named contact under that reader, so it is the only file listed here.
var standingDocumentReaders = map[string]bool{
	"internal/compose/dealstatus/storedread.go": true,
}

func TestOnlyTheStandingReaderOpensTheStoredDocument(t *testing.T) {
	t.Parallel()
	for _, root := range []string{"internal", "cmd"} {
		fset, files := parseGoFilesUnder(t, root)
		for _, file := range files {
			name := filepath.ToSlash(fset.Position(file.Pos()).Filename)
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == "ReadStandingsTx" && !standingDocumentReaders[name] {
					t.Errorf("%s reads the raw stored deal standing; read it through StoredStandings.ReadAsTx, which admits it under the reader", fset.Position(call.Pos()))
				}
				return true
			})
		}
	}
}
