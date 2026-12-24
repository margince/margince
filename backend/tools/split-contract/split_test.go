// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/oapi-codegen/oapi-codegen/v2/pkg/codegen"
)

// twoTags is a contract with one model per tag and one model both tags use.
// That shared model uses a model of its own, and one more is pinned to common.
const twoTags = `openapi: 3.0.3
info: { title: t, version: "1" }
paths:
  /deals:
    get:
      operationId: listDeals
      tags: [Deals]
      parameters:
        - { name: stage, in: query, schema: { type: string } }
      responses:
        "200":
          description: ok
          content: { application/json: { schema: { $ref: "#/components/schemas/DealList" } } }
  /contacts:
    get:
      operationId: listContacts
      tags: [Contacts]
      responses:
        "200":
          description: ok
          content: { application/json: { schema: { $ref: "#/components/schemas/Contact" } } }
components:
  schemas:
    DealList:
      type: object
      properties:
        data: { type: array, items: { $ref: "#/components/schemas/Deal" } }
    Deal:
      type: object
      properties:
        owner: { $ref: "#/components/schemas/Owner" }
        note: { $ref: "#/components/schemas/Note" }
    Contact:
      type: object
      properties:
        owner: { $ref: "#/components/schemas/Owner" }
    Owner:
      type: object
      properties:
        address: { $ref: "#/components/schemas/Address" }
    Address:
      type: object
      properties:
        city: { type: string }
    Note:
      type: object
      x-shared-model: true
      properties:
        text: { type: string }
`

func TestEachModelLandsInTheTagThatUsesIt(t *testing.T) {
	files := splitOf(t, twoTags)
	want := map[string][]string{
		"deals/api_gen.go":    {"Deal", "DealList", "ListDealsParams"},
		"contacts/api_gen.go": {"Contact"},
		"common/api_gen.go":   {"Address", "Note", "Owner"},
	}
	for file, names := range want {
		got := typesIn(t, files[file])
		for _, name := range names {
			if !slices.Contains(got, name) {
				t.Errorf("%s declares %v, want %s among them", file, got, name)
			}
		}
	}
	if root := typesIn(t, files[generatedFile]); !slices.Contains(root, "ServerInterface") || slices.Contains(root, "Deal") {
		t.Errorf("the root declares %v, want the server and no model", root)
	}
}

func TestCommonImportsNoTagPackage(t *testing.T) {
	files := splitOf(t, twoTags)
	if got := importsOf(t, files["common/api_gen.go"]); slices.ContainsFunc(got, isTagImport) {
		t.Errorf("common imports %v; a model there that used a tag's model would bring that tag to every importer", got)
	}
	deals := importsOf(t, files["deals/api_gen.go"])
	if !slices.Contains(deals, modulePath+"/common") {
		t.Errorf("deals imports %v, want common for Owner and Note", deals)
	}
}

func TestSplitWritesTheSameBytesTwice(t *testing.T) {
	first, second := splitOf(t, twoTags), splitOf(t, twoTags)
	for name, body := range first {
		if !bytes.Equal(body, second[name]) {
			t.Errorf("%s differs between two runs over one contract, so drift would flap", name)
		}
	}
}

func TestAPinnedSchemaTheCodeLacksIsRefused(t *testing.T) {
	source := generatedFrom(t, twoTags)
	spec, err := readContract([]byte(twoTags))
	if err != nil {
		t.Fatal(err)
	}
	spec.shared = append(spec.shared, "Missing")
	if _, err := split(source, spec); err == nil || !strings.Contains(err.Error(), "Missing") {
		t.Errorf("split accepted a pinned schema with no generated type; err = %v", err)
	}
}

func TestAStaleTagPackageIsRemoved(t *testing.T) {
	out := t.TempDir()
	stale := filepath.Join(out, "retired", generatedFile)
	if err := os.MkdirAll(filepath.Dir(stale), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("package retiredapi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeStalePackages(out, map[string][]byte{"deals/" + generatedFile: nil}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a tag the contract dropped kept its package: stat err = %v", err)
	}
}

func splitOf(t *testing.T, spec string) map[string][]byte {
	t.Helper()
	contract, err := readContract([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	files, err := split(generatedFrom(t, spec), contract)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// generatedFrom runs the generator as internal/contracts/oapi.yaml configures it.
func generatedFrom(t *testing.T, spec string) []byte {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	source, err := codegen.Generate(doc, codegen.Configuration{
		PackageName:   rootPackage,
		Generate:      codegen.GenerateOptions{Models: true, ChiServer: true},
		Compatibility: codegen.CompatibilityOptions{AlwaysPrefixEnumValues: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return []byte(source)
}

func typesIn(t *testing.T, source []byte) []string {
	t.Helper()
	file := parsed(t, source)
	var names []string
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
			for _, spec := range gen.Specs {
				if typeSpec, ok := spec.(*ast.TypeSpec); ok {
					names = append(names, typeSpec.Name.Name)
				}
			}
		}
	}
	slices.Sort(names)
	return names
}

func importsOf(t *testing.T, source []byte) []string {
	t.Helper()
	var paths []string
	for _, spec := range parsed(t, source).Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func isTagImport(path string) bool {
	return strings.HasPrefix(path, modulePath+"/") && path != modulePath+"/"+commonDir
}

func parsed(t *testing.T, source []byte) *ast.File {
	t.Helper()
	if source == nil {
		t.Fatal("the split wrote no such file")
	}
	file, err := parser.ParseFile(token.NewFileSet(), generatedFile, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return file
}
