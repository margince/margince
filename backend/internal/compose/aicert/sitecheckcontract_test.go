// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// contractRoot is the import path of the generated contract. It is one tree of
// packages, one per tag, and how a type is placed among them decides nothing a
// check grades. So a digest spells every contract package as the root.
const contractRoot = modulePath + "/internal/contracts"

// contractSpelling rewrites the contract references in one declaration's text
// the way a single contract package spells them. That is crmcontracts.X outside
// the contract, and a bare X inside it.
type contractSpelling struct{ qualifier *regexp.Regexp }

var contractSpellings = sync.OnceValues(func() (contractSpelling, error) {
	dirs, err := os.ReadDir(filepath.Join(backendRoot, "internal", "contracts"))
	if err != nil {
		return contractSpelling{}, err
	}
	names := []string{"crmcontracts"}
	for _, dir := range dirs {
		if !dir.IsDir() || strings.HasPrefix(dir.Name(), ".") {
			continue
		}
		files, err := filepath.Glob(filepath.Join(backendRoot, "internal", "contracts", dir.Name(), "*_gen.go"))
		if err != nil || len(files) == 0 {
			continue
		}
		clause, err := parser.ParseFile(token.NewFileSet(), files[0], nil, parser.PackageClauseOnly)
		if err != nil {
			return contractSpelling{}, err
		}
		names = append(names, regexp.QuoteMeta(clause.Name.Name))
	}
	return contractSpelling{regexp.MustCompile(`\b(?:` + strings.Join(names, "|") + `)\.`)}, nil
})

func contractSpellingOf(t *testing.T) contractSpelling {
	t.Helper()
	spelling, err := contractSpellings()
	if err != nil {
		t.Fatalf("reading the contract packages: %v", err)
	}
	return spelling
}

// path answers pkgPath with every contract package spelled as the root.
func (contractSpelling) path(pkgPath string) string {
	if strings.HasPrefix(pkgPath, contractRoot+"/") {
		return contractRoot
	}
	return pkgPath
}

// id answers a walk's "package.name" id with its package spelled as the root.
func (s contractSpelling) id(id string) string {
	if rest, ok := strings.CutPrefix(id, contractRoot+"/"); ok {
		if _, name, found := strings.Cut(rest, "."); found {
			return contractRoot + "." + name
		}
	}
	return id
}

// source answers the text of a declaration from the package at id, formatted
// again so its columns align as the respelled names would have.
func (s contractSpelling) source(id, text string) string {
	respelled := s.qualifier.ReplaceAllString(text, "crmcontracts.")
	if strings.HasPrefix(id, contractRoot+".") || strings.HasPrefix(id, contractRoot+"/") {
		respelled = s.qualifier.ReplaceAllString(text, "")
	}
	if respelled == text {
		return text
	}
	// A type spec prints without its keyword, and a literal without a statement,
	// so each is formatted inside the smallest source that holds it.
	for _, wrap := range []string{"", "type ", "var _ = "} {
		if formatted, err := format.Source([]byte(wrap + respelled)); err == nil {
			return strings.TrimPrefix(string(formatted), wrap)
		}
	}
	return respelled
}

func TestAContractTypeKeepsItsStampWhicheverPackageHoldsIt(t *testing.T) {
	t.Parallel()
	spelling := contractSpellingOf(t)
	split := "In struct {\n\tAdmissions []commonapi.CommitmentAdmission\n\tID         string\n}"
	single := "In struct {\n\tAdmissions []crmcontracts.CommitmentAdmission\n\tID         string\n}"
	if got, want := spelling.source("example.com/p.In", split), spelling.source("example.com/p.In", single); got != want {
		t.Errorf("a type spelled from a tag package hashes apart from the same type in one package:\n%s\nwant:\n%s", got, want)
	}
	inside := spelling.source(contractRoot+"/deals.Deal", "Deal struct {\n\tOwner commonapi.Person\n}")
	if strings.Contains(inside, "commonapi.") || strings.Contains(inside, "crmcontracts.") {
		t.Errorf("a reference between contract packages keeps a qualifier one package would not have: %s", inside)
	}
	if got := spelling.id(contractRoot + "/deals.Deal"); got != contractRoot+".Deal" {
		t.Errorf("a tag package's id reads %s, want the root", got)
	}
}
