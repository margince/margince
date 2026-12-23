// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command contract-imports points every use of a generated contract name at
// the package that declares it now. split-contract moves a model to its tag's
// package; this rewrites `crmcontracts.Contact` in the files under the given
// directories to `contactsapi.Contact`, imports, and drops an import left
// unused. Run it from backend/ on a branch cut before a move:
//
//	go run ./tools/contract-imports . ../extensions
//
// It never touches the contract packages or a generated *_gen.go file, whose
// own generator owns them.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"

	"github.com/margince/margince/backend/tools/internal/contractpkg"
)

const contractsDir = "internal/contracts"

func main() {
	contracts := flag.String("contracts", contractsDir, "the contract packages' directory")
	flag.Parse()
	index, err := contractpkg.Read(*contracts)
	if err != nil {
		log.Fatalf("contract-imports: %v", err)
	}
	roots := flag.Args()
	if len(roots) == 0 {
		roots = []string{"."}
	}
	changed := 0
	for _, root := range roots {
		n, err := rewriteTree(root, *contracts, index)
		if err != nil {
			log.Fatalf("contract-imports: %v", err)
		}
		changed += n
	}
	fmt.Printf("contract-imports: %d file(s) rewritten\n", changed)
}

func rewriteTree(root, contracts string, index *contractpkg.Index) (int, error) {
	skip, err := filepath.Abs(contracts)
	if err != nil {
		return 0, err
	}
	changed := 0
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			abs, absErr := filepath.Abs(path)
			if absErr != nil {
				return absErr
			}
			name := entry.Name()
			if abs == skip || name == "node_modules" || name == "testdata" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_gen.go") {
			return nil
		}
		wrote, err := rewriteFile(path, index)
		if wrote {
			changed++
		}
		return err
	})
	return changed, err
}

func rewriteFile(path string, index *contractpkg.Index) (bool, error) {
	source, err := os.ReadFile(path) // #nosec G304 -- a file under the tree the caller named
	if err != nil {
		return false, err
	}
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, source, parser.ParseComments)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	alias := rootAlias(file)
	if alias == "" {
		return false, nil
	}
	moved := map[string]contractpkg.Package{}
	stays := false
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := sel.X.(*ast.Ident)
		if !ok || x.Name != alias || x.Obj != nil {
			return true
		}
		to, found := index.Lookup(sel.Sel.Name)
		if !found {
			stays = true
			return true
		}
		x.Name = to.Name
		moved[to.Name] = to
		return true
	})
	if len(moved) == 0 {
		return false, nil
	}
	for _, to := range moved {
		astutil.AddNamedImport(set, file, to.Name, to.Path)
	}
	if !stays {
		astutil.DeleteNamedImport(set, file, importName(file, alias), contractpkg.RootImport)
	}
	var out bytes.Buffer
	if err := format.Node(&out, set, file); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, os.WriteFile(path, out.Bytes(), 0o600) // #nosec G703 -- rewrites the file it read
}

// rootAlias is the name a file uses for the root contract package, or "".
func rootAlias(file *ast.File) string {
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path != contractpkg.RootImport {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return contractpkg.RootName
	}
	return ""
}

// importName is the explicit name on the root import, "" when it has none.
func importName(file *ast.File, alias string) string {
	for _, spec := range file.Imports {
		if spec.Name != nil && spec.Name.Name == alias {
			return alias
		}
	}
	return ""
}
