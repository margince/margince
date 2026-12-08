// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// folder is one folder ./... reaches, with the bytes of its own Go files and
// of every Go file under it.
type folder struct {
	path     string
	own      int64
	total    int64
	children []*folder
}

// scan walks root the way ./... does. It leaves out a folder whose name starts
// with . or _, testdata, vendor, a folder that holds a go.mod of its own, and a
// link, and it counts no Go file whose name starts with . or _.
func scan(root string) (*folder, error) {
	return scanFolder(root, ".")
}

func scanFolder(root, rel string) (*folder, error) {
	entries, err := os.ReadDir(filepath.Join(root, rel))
	if err != nil {
		return nil, err
	}
	f := &folder{path: rel}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if entry.IsDir() {
			child, err := scanChild(root, path.Join(rel, name))
			if err != nil {
				return nil, err
			}
			if child != nil {
				f.children = append(f.children, child)
				f.total += child.total
			}
			continue
		}
		if entry.Type().IsRegular() && strings.HasSuffix(name, ".go") {
			info, err := entry.Info()
			if err != nil {
				return nil, err
			}
			f.own += info.Size()
		}
	}
	f.total += f.own
	return f, nil
}

// scanChild answers nil for a folder ./... does not enter.
func scanChild(root, rel string) (*folder, error) {
	if name := path.Base(rel); name == "testdata" || name == "vendor" {
		return nil, nil
	}
	if _, err := os.Stat(filepath.Join(root, rel, "go.mod")); err == nil {
		return nil, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return scanFolder(root, rel)
}

// unit is a pattern golangci reads: a folder alone, or with every folder under it.
type unit struct {
	dir       string
	recursive bool
	weight    int64
}

func (u unit) pattern() string {
	switch {
	case u.recursive && u.dir == ".":
		return "./..."
	case u.recursive:
		return "./" + u.dir + "/..."
	case u.dir == ".":
		return "."
	default:
		return "./" + u.dir
	}
}

func (u unit) covers(dir string) bool {
	return u.dir == dir || (u.recursive && (u.dir == "." || strings.HasPrefix(dir, u.dir+"/")))
}

// unitsPerPart is how many units one part gets at least, so the parts can
// come out about even.
const unitsPerPart = 8

// split deals the tree into n parts of about the same weight. A folder too
// heavy for one unit becomes a unit for its own files and units for the
// folders under it. Each unit goes, heaviest first, to the lightest part.
func split(tree *folder, n int) ([][]string, error) {
	var units []unit
	cut(tree, tree.total/int64(n*unitsPerPart), &units)
	slices.SortFunc(units, func(a, b unit) int {
		return cmp.Or(cmp.Compare(b.weight, a.weight), cmp.Compare(a.dir, b.dir))
	})
	parts := make([][]unit, n)
	loads := make([]int64, n)
	for _, u := range units {
		lightest := 0
		for i := range loads {
			if loads[i] < loads[lightest] {
				lightest = i
			}
		}
		parts[lightest] = append(parts[lightest], u)
		loads[lightest] += u.weight
	}
	if err := coverEachOnce(tree, parts); err != nil {
		return nil, err
	}
	patterns := make([][]string, n)
	for i, part := range parts {
		for _, u := range part {
			patterns[i] = append(patterns[i], u.pattern())
		}
		slices.Sort(patterns[i])
	}
	return patterns, nil
}

func cut(f *folder, limit int64, units *[]unit) {
	if f.total == 0 {
		return
	}
	if f.total <= limit || len(f.children) == 0 {
		*units = append(*units, unit{dir: f.path, recursive: true, weight: f.total})
		return
	}
	if f.own > 0 {
		*units = append(*units, unit{dir: f.path, weight: f.own})
	}
	for _, child := range f.children {
		cut(child, limit, units)
	}
}

// coverEachOnce fails unless every folder with Go files is in exactly one unit
// of one part, and no part is empty: golangci given no pattern lints the
// current folder alone.
func coverEachOnce(tree *folder, parts [][]unit) error {
	var problems []string
	for i, part := range parts {
		if len(part) == 0 {
			problems = append(problems, fmt.Sprintf("part %d/%d holds no folder; use fewer parts", i+1, len(parts)))
		}
	}
	var visit func(f *folder)
	visit = func(f *folder) {
		if f.own > 0 {
			count := 0
			for _, part := range parts {
				for _, u := range part {
					if u.covers(f.path) {
						count++
					}
				}
			}
			if count != 1 {
				problems = append(problems, fmt.Sprintf("%s is in %d parts, want 1", f.path, count))
			}
		}
		for _, child := range f.children {
			visit(child)
		}
	}
	visit(tree)
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}
