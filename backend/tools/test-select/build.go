// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

// funcLines is one function of a production file, by the lines it covers.
type funcLines struct {
	key         string
	first, last int
}

// buildMap joins the coverage of every test file with the typed index of the
// backend module checked out at root.
func buildMap(root, coverDir, commit string) (testMap, error) {
	// go/packages names files by absolute path, and embedded paths are made
	// relative to backend/ from those.
	root, err := filepath.Abs(root)
	if err != nil {
		return testMap{}, err
	}
	backend := filepath.Join(root, "backend")
	modPath, err := modulePath(backend)
	if err != nil {
		return testMap{}, err
	}
	byFile, err := indexFuncs(backend, modPath)
	if err != nil {
		return testMap{}, err
	}
	m := testMap{Commit: commit}
	funcIndex := map[string]int{}
	intern := func(key string) int {
		i, ok := funcIndex[key]
		if !ok {
			i = len(m.Funcs)
			funcIndex[key] = i
			m.Funcs = append(m.Funcs, key)
		}
		return i
	}
	if m.Groups, err = readGroups(coverDir, byFile, intern); err != nil {
		return testMap{}, err
	}
	if err := indexTypes(backend, modPath, &m, intern); err != nil {
		return testMap{}, err
	}
	return m, nil
}

func modulePath(backend string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(backend, "go.mod")) // #nosec G304 G703 -- the checkout's own go.mod
	if err != nil {
		return "", err
	}
	if p := modfile.ModulePath(raw); p != "" {
		return p, nil
	}
	return "", fmt.Errorf("%s/go.mod names no module", backend)
}

// indexFuncs reads every production function of the module, keyed by the file
// name coverage reports: the import path, a slash and the base name.
func indexFuncs(backend, modPath string) (map[string][]funcLines, error) {
	byFile := map[string][]funcLines{}
	err := filepath.WalkDir(backend, func(p string, d fs.DirEntry, err error) error { // #nosec G703 -- the backend tree of the checkout the caller names it walks
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) && p != backend {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(backend, p)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(p) // #nosec G304 G122 -- a file of the walked checkout
		if err != nil {
			return err
		}
		pkgDir := path.Dir(filepath.ToSlash(rel))
		spans, err := fileSpans(pkgDir, p, src)
		if err != nil {
			return err
		}
		name := modPath + "/" + filepath.ToSlash(rel)
		for _, s := range spans {
			if s.kind == spanFunc {
				byFile[name] = append(byFile[name], funcLines{key: s.key, first: s.first, last: s.last})
			}
		}
		return nil
	})
	return byFile, err
}

// readGroups reads the collector's output: for each test file, `<key>.res`
// holding `dir|file|exit|seconds|Test,Test`, and `<key>.cov.gz` holding one
// line of `go tool covdata textfmt` for each block the run executed.
func readGroups(coverDir string, byFile map[string][]funcLines, intern func(string) int) ([]group, error) {
	results, err := filepath.Glob(filepath.Join(coverDir, "*.res"))
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("%s holds no test file's result", coverDir)
	}
	slices.Sort(results)
	var groups []group
	for _, res := range results {
		g, err := readGroup(res)
		if err != nil {
			return nil, err
		}
		blocks, err := os.ReadFile(strings.TrimSuffix(res, ".res") + ".cov.gz") // #nosec G304 G703 -- the collector's output
		if err != nil {
			return nil, fmt.Errorf("%s has no coverage: %w", res, err)
		}
		if g.Funcs, err = coveredFuncs(blocks, byFile, intern); err != nil {
			return nil, fmt.Errorf("%s: %w", res, err)
		}
		groups = append(groups, g)
	}
	return groups, nil
}

func readGroup(res string) (group, error) {
	raw, err := os.ReadFile(res) // #nosec G304 G703 -- the collector's output
	if err != nil {
		return group{}, err
	}
	fields := strings.Split(strings.TrimSpace(string(raw)), "|")
	if len(fields) != 5 || slices.Contains(strings.Split(fields[4], ","), "") {
		return group{}, fmt.Errorf("%s: want dir|file|exit|seconds|Test,Test, got %q", res, raw)
	}
	seconds, err := strconv.ParseFloat(fields[3], 64)
	if err != nil {
		return group{}, fmt.Errorf("%s: %w", res, err)
	}
	return group{
		Dir: fields[0], File: fields[1], Tests: strings.Split(fields[4], ","),
		Seconds: seconds, Complete: fields[2] == "0",
	}, nil
}

// coveredFuncs names the functions that hold an executed block. A block in a
// package-level function literal names nothing. A change there changes the
// variable, which pick follows by name.
func coveredFuncs(gz []byte, byFile map[string][]funcLines, intern func(string) int) ([]int, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	scanner := bufio.NewScanner(zr)
	for scanner.Scan() {
		// `<file>:<line>.<column>,<line>.<column> <statements> <count>`
		file, position, ok := strings.Cut(scanner.Text(), ":")
		lineText, _, dotted := strings.Cut(position, ".")
		if !ok || !dotted {
			return nil, fmt.Errorf("block %q is not a textfmt line", scanner.Text())
		}
		line, err := strconv.Atoi(lineText)
		if err != nil {
			return nil, fmt.Errorf("block %q: %w", scanner.Text(), err)
		}
		for _, fn := range byFile[file] {
			if fn.first <= line && line <= fn.last {
				seen[intern(fn.key)] = true
				break
			}
		}
	}
	return slices.Sorted(maps.Keys(seen)), scanner.Err()
}
