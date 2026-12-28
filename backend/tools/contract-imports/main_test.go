// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/tools/internal/contractpkg"
)

// generatedFile is one file of a contract tree.
type generatedFile struct{ path, body string }

// movedOwner is a contract tree where Owner has just moved from deals to common.
var movedOwner = []generatedFile{
	{"api_gen.go", "package crmcontracts\n\ntype ServerInterface interface{}\n"},
	{"deals/api_gen.go", "package dealsapi\n\ntype Deal struct{}\n"},
	{"common/api_gen.go", "package commonapi\n\ntype Owner struct{}\n"},
}

const caller = `package store

import (
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
)

var (
	_ crmcontracts.ServerInterface
	_ crmcontracts.Deal
	_ dealsapi.Owner
)
`

func TestCallersFollowAModelToItsPackage(t *testing.T) {
	got := rewritten(t, caller)
	for _, want := range []string{
		"_ dealsapi.Deal", "_ commonapi.Owner", "_ crmcontracts.ServerInterface",
		`commonapi "github.com/margince/margince/backend/internal/contracts/common"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the rewrite lacks %q:\n%s", want, got)
		}
	}
}

func TestAnImportNothingUsesAnyMoreIsDropped(t *testing.T) {
	got := rewritten(t, strings.Replace(caller, "\t_ crmcontracts.ServerInterface\n", "", 1))
	if strings.Contains(got, "crmcontracts") {
		t.Errorf("the root import outlived its last use:\n%s", got)
	}
}

func TestAFileThatNeedsNoChangeIsLeftAlone(t *testing.T) {
	const settled = "package store\n\nimport dealsapi \"github.com/margince/margince/backend/internal/contracts/deals\"\n\nvar _ dealsapi.Deal\n"
	dir := t.TempDir()
	path := filepath.Join(dir, "store.go")
	if err := os.WriteFile(path, []byte(settled), 0o600); err != nil {
		t.Fatal(err)
	}
	wrote, err := rewriteFile(path, index(t))
	if err != nil || wrote {
		t.Errorf("rewriteFile(settled) = %v, %v; want no write", wrote, err)
	}
}

// mergedCaller is what a merge leaves: one side moved the import to deals, and
// the other added a use spelled the old way.
const mergedCaller = `package store

import dealsapi "github.com/margince/margince/backend/internal/contracts/deals"

var (
	_ dealsapi.Deal
	_ crmcontracts.Owner
)
`

func TestAUseWhoseImportAMergeDroppedIsReHomed(t *testing.T) {
	got := rewritten(t, mergedCaller)
	for _, want := range []string{"_ commonapi.Owner", `commonapi "github.com/margince/margince/backend/internal/contracts/common"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the rewrite lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "crmcontracts") {
		t.Errorf("the root import was added and left behind with no use:\n%s", got)
	}
}

func rewritten(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.go")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if wrote, err := rewriteFile(path, index(t)); err != nil || !wrote {
		t.Fatalf("rewriteFile = %v, %v; want a write", wrote, err)
	}
	body, err := os.ReadFile(path) // #nosec G304 -- the test's own temp file
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func index(t *testing.T) *contractpkg.Index {
	t.Helper()
	dir := t.TempDir()
	for _, file := range movedOwner {
		path, body := filepath.Join(dir, file.path), file.body
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	idx, err := contractpkg.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}
