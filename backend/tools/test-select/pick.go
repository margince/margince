// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/margince/margince/backend/tools/internal/testreach"
)

// selection is the integration tests a diff needs, by what the map says they
// ran. All means every test of the lane.
type selection struct {
	Commit       string              `json:"commit"`
	All          bool                `json:"all"`
	Reasons      []string            `json:"reasons"`
	Tests        map[string][]string `json:"tests"`
	Seconds      float64             `json:"seconds"`
	TotalSeconds float64             `json:"total_seconds"`
	TotalTests   int                 `json:"total_tests"`
}

// laneSetup are the files that decide how the lane runs rather than what its
// tests read: a change to one runs the whole lane.
var laneSetup = []string{
	"Makefile", "backend/Makefile", "docker-compose", ".github/actions/",
	".github/workflows/ci.yml", ".github/workflows/_lane-integration",
	"scripts/test-integration", "scripts/lib-testdb.sh", "scripts/lib-lane",
	"scripts/lib-shardqueue.sh", "scripts/lib-integration", "scripts/ci-integration",
}

// moduleFiles change what every binary links.
var moduleFiles = map[string]bool{"go.mod": true, "go.sum": true, "go.work": true, "go.work.sum": true}

// picker collects one diff's reach over the map.
type picker struct {
	root      string
	m         testMap
	all       bool
	reasons   map[string]bool
	funcIndex map[string]int
	funcs     map[int]bool    // functions the diff changed or that name a changed declaration
	names     map[string]bool // declarations changedName has followed
	boot      map[string]bool // packages whose start-up the diff changed
	owners    map[string]bool // test packages that read a changed file of their own
	direct    map[string]map[string]bool
}

func pick(root string, m testMap, diff testreach.Diff) (selection, error) {
	p := &picker{
		root: root, m: m, reasons: map[string]bool{}, funcs: map[int]bool{}, names: map[string]bool{},
		boot: map[string]bool{}, owners: map[string]bool{}, direct: map[string]map[string]bool{},
		funcIndex: make(map[string]int, len(m.Funcs)),
	}
	for i, key := range m.Funcs {
		p.funcIndex[key] = i
	}
	for _, file := range slices.Sorted(maps.Keys(diff.Files)) {
		if err := p.changed(file, diff.Files[file]); err != nil {
			return selection{}, err
		}
	}
	for _, file := range diff.Deleted {
		if err := p.deleted(file); err != nil {
			return selection{}, err
		}
	}
	reached, err := testreach.ChangedGoTests(root, diff.Files)
	if err != nil {
		return selection{}, err
	}
	for _, test := range reached {
		if dir, ok := strings.CutPrefix(test.Dir, "backend/"); ok && test.Lane == testreach.IntegrationLane {
			p.addDirect(dir, test.Name)
		}
	}
	return p.selection(), nil
}

func (p *picker) runAll(reason string) {
	p.all = true
	p.reasons[reason] = true
}

func (p *picker) changed(file string, change *testreach.FileChange) error {
	rel, inBackend := strings.CutPrefix(file, "backend/")
	switch {
	case isLaneSetup(file):
		p.runAll("lane setup: " + file)
	case moduleFiles[path.Base(file)]:
		p.runAll("module file: " + file)
	case !inBackend:
		if strings.HasSuffix(file, ".go") {
			p.runAll("Go outside backend/, which the map does not cover: " + file)
		}
	case strings.HasPrefix(rel, "migrations/"):
		p.runAll("migration: " + file)
	case strings.HasSuffix(rel, "_test.go"):
		// testreach follows test code.
	case strings.HasSuffix(rel, ".go"):
		return p.changedGo(rel, change)
	default:
		p.changedData(rel)
	}
	return nil
}

func isLaneSetup(file string) bool {
	for _, prefix := range laneSetup {
		if strings.HasPrefix(file, prefix) {
			return true
		}
	}
	return false
}

// changedGo follows each declaration the diff touches in a production file.
func (p *picker) changedGo(rel string, change *testreach.FileChange) error {
	src, err := os.ReadFile(filepath.Join(p.root, "backend", filepath.FromSlash(rel))) // #nosec G304 -- a file the diff names, in the checkout
	if err != nil {
		return err
	}
	pkgDir := path.Dir(rel)
	spans, parseErr := fileSpans(pkgDir, rel, src)
	if parseErr != nil {
		return p.unparsable(parseErr)
	}
	importChanged := false
	for _, s := range spans {
		if !change.Touches(s.first, s.last) {
			continue
		}
		switch s.kind {
		case spanFunc:
			p.changedFunc(s.key)
		case spanName:
			p.changedName(s.key)
		case spanBoot:
			p.bootChanged(pkgDir, rel)
		case spanImport:
			importChanged = true
		}
	}
	if importChanged {
		for _, s := range spans {
			if s.kind == spanFunc {
				p.changedFunc(s.key)
			}
		}
	}
	if slices.ContainsFunc(change.Removed, removesBoot) {
		p.bootChanged(pkgDir, rel)
	}
	return nil
}

func (p *picker) bootChanged(pkgDir, rel string) {
	p.boot[pkgDir] = true
	p.reasons["start-up code: backend/"+rel] = true
}

// unparsable runs the whole lane for a file pick cannot read. The lane's own
// compile reports the error, so pick need not fail as well.
func (p *picker) unparsable(err error) error {
	p.runAll("unparsable: " + err.Error())
	return nil
}

func (p *picker) changedFunc(key string) {
	if i, ok := p.funcIndex[key]; ok {
		p.funcs[i] = true
	}
}

// changedName follows a changed declaration to the functions that name it,
// and through each package-level variable whose initializer names it.
func (p *picker) changedName(key string) {
	if p.names[key] {
		return
	}
	p.names[key] = true
	for _, i := range p.m.Refs[key] {
		p.funcs[i] = true
	}
	for _, v := range p.m.VarRefs[key] {
		p.changedName(v)
	}
}

// changedData follows a non-Go file of backend/. An embedded file counts as
// the variable it fills, and a testdata file takes the tests of its package.
// Any other file takes the tests of the package directory that holds it.
func (p *picker) changedData(rel string) {
	if e, ok := p.m.Embeds[rel]; ok {
		for _, v := range e.Vars {
			p.changedName(v)
		}
		return
	}
	if owner, _, ok := strings.Cut(rel, "/testdata/"); ok {
		p.owners[owner] = true
		return
	}
	owner := path.Dir(rel)
	for owner != "." && !slices.Contains(p.m.Packages, owner) {
		owner = path.Dir(owner)
	}
	if owner == "." || owner == "api" {
		p.runAll("a file every package may read: backend/" + rel)
		return
	}
	p.owners[owner] = true
}

// deleted follows a file the diff removes. A removed production file may take
// an init function or a registration with it.
func (p *picker) deleted(file string) error {
	rel, inBackend := strings.CutPrefix(file, "backend/")
	if inBackend && strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") {
		p.boot[path.Dir(rel)] = true
		p.reasons["deleted: "+file] = true
		return nil
	}
	return p.changed(file, nil)
}

func (p *picker) addDirect(dir, test string) {
	if p.direct[dir] == nil {
		p.direct[dir] = map[string]bool{}
	}
	p.direct[dir][test] = true
}
