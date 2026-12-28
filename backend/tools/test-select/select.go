// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"maps"
	"slices"
)

// selection turns what the diff reached into tests. takesWhole says when a
// test file is taken whole. A test the diff reaches through test code is taken
// by itself.
func (p *picker) selection() selection {
	s := selection{Commit: p.m.Commit, All: p.all, Reasons: slices.Sorted(maps.Keys(p.reasons)), Tests: map[string][]string{}}
	chosen := map[string]map[string]bool{}
	choose := func(dir, test string) {
		if chosen[dir] == nil {
			chosen[dir] = map[string]bool{}
		}
		chosen[dir][test] = true
	}
	for _, g := range p.m.Groups {
		s.TotalSeconds += g.Seconds
		s.TotalTests += len(g.Tests)
		if p.all || p.takesWhole(g) {
			s.Seconds += g.Seconds
			for _, test := range g.Tests {
				choose(g.Dir, test)
			}
			continue
		}
		for _, test := range g.Tests {
			if p.direct[g.Dir][test] {
				s.Seconds += g.Seconds / float64(len(g.Tests))
				choose(g.Dir, test)
			}
		}
	}
	for dir, tests := range p.direct {
		for test := range tests {
			choose(dir, test)
		}
	}
	if p.all {
		return s
	}
	for dir, tests := range chosen {
		s.Tests[dir] = slices.Sorted(maps.Keys(tests))
	}
	return s
}

// takesWhole holds when the file's run executed a reached function, or its
// binary links a package whose start-up changed. It also holds when the file
// reads a changed file of its own package, or when its coverage run failed.
func (p *picker) takesWhole(g group) bool {
	if !g.Complete || p.owners[g.Dir] {
		return true
	}
	for _, i := range g.Funcs {
		if p.funcs[i] {
			return true
		}
	}
	for _, linked := range p.m.Links[g.Dir] {
		if p.boot[linked] {
			return true
		}
	}
	return false
}
