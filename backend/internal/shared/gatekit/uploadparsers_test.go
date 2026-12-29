// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gatekit

import (
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

func TestUploadParsersAreTheExportedFunctionsThatReachTheFormParse(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "probe.go", `package p
func Outer(r *http.Request) error { return middle(r) }
func middle(r *http.Request) error { return Inner(r) }
func Inner(r *http.Request) error { return r.ParseMultipartForm(1) }
func InnerRefusal(err error) string { return err.Error() }
func Report() string { return InnerRefusal(nil) }
`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := uploadParsersIn(file), []string{"Inner", "Outer"}; !slices.Equal(got, want) {
		t.Errorf("the upload parsers read as %v, want %v", got, want)
	}
}
