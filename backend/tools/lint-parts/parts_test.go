// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func splitTree(t *testing.T, root string, n int) [][]string {
	t.Helper()
	tree, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	parts, err := split(tree, n)
	if err != nil {
		t.Fatal(err)
	}
	return parts
}

func TestThePartsHoldEveryFolderThatDotDotDotReachesOnce(t *testing.T) {
	big := strings.Repeat("x", 4000)
	root := writeTree(t, map[string]string{
		"main.go":                    "package main",
		"internal/a/a.go":            big,
		"internal/a/deep/d.go":       big,
		"internal/b/b.go":            big,
		"internal/b/tagged_test.go":  "//go:build integration\n" + big,
		"internal/c.go":              "package internal",
		"internal/testdata/t.go":     big,
		"internal/_hidden/h.go":      big,
		"internal/.dot/h.go":         big,
		"tools/go.mod":               "module tools",
		"tools/tool.go":              big,
		"internal/docsonly/README":   big,
		"internal/b/vendor/v/v.go":   big,
		"internal/a/_skipped_gen.go": big,
	})
	parts := splitTree(t, root, 2)
	all := slices.Concat(parts...)
	for _, dir := range []string{".", "internal", "internal/a", "internal/a/deep", "internal/b"} {
		held := slices.ContainsFunc(all, func(pattern string) bool {
			prefix, recursive := strings.CutSuffix(pattern, "/...")
			prefix = strings.TrimPrefix(prefix, "./")
			return prefix == dir || pattern == "./..." || (recursive && strings.HasPrefix(dir, prefix+"/"))
		})
		if !held {
			t.Errorf("no part holds %s: %v", dir, parts)
		}
	}
	for _, pattern := range all {
		for _, left := range []string{"testdata", "_hidden", ".dot", "tools", "docsonly", "vendor"} {
			if strings.Contains(pattern, left) {
				t.Errorf("a part holds %s, which ./... does not reach", pattern)
			}
		}
	}
	if len(parts[0]) == 0 || len(parts[1]) == 0 {
		t.Errorf("a part is empty: %v", parts)
	}
}

func TestOneFolderLeftOutOrHeldTwiceFailsTheSplit(t *testing.T) {
	tree, err := scan(writeTree(t, map[string]string{"a/a.go": "x", "b/b.go": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	a := unit{dir: "a", recursive: true}
	b := unit{dir: "b", recursive: true}
	for name, parts := range map[string][][]unit{
		"left out":   {{a}, {unit{dir: "c", recursive: true}}},
		"held twice": {{a, b}, {unit{dir: ".", recursive: true}}},
		"empty part": {{a, b}, {}},
	} {
		if err := coverEachOnce(tree, parts); err == nil {
			t.Errorf("%s: coverEachOnce passed %v", name, parts)
		}
	}
	if err := coverEachOnce(tree, [][]unit{{a}, {b}}); err != nil {
		t.Errorf("a split that holds each folder once failed: %v", err)
	}
}

func TestTheSameTreeSplitsTheSameWayAndAboutEvenly(t *testing.T) {
	files := map[string]string{}
	for i, size := range []int{900, 800, 700, 600, 500, 400, 300, 200, 100, 100} {
		files[filepath.Join("pkg", string(rune('a'+i)), "f.go")] = strings.Repeat("x", size)
	}
	root := writeTree(t, files)
	first := splitTree(t, root, 2)
	if again := splitTree(t, root, 2); !slices.EqualFunc(first, again, slices.Equal) {
		t.Fatalf("two splits of one tree differ: %v and %v", first, again)
	}
	weight := func(part []string) int {
		sum := 0
		for _, pattern := range part {
			dir := strings.TrimSuffix(strings.TrimPrefix(pattern, "./"), "/...")
			sum += len(files[filepath.Join(dir, "f.go")])
		}
		return sum
	}
	if a, b := weight(first[0]), weight(first[1]); a-b > 100 || b-a > 100 {
		t.Errorf("the parts weigh %d and %d bytes, want them within 100", a, b)
	}
}

func TestThePartSpecIsStrict(t *testing.T) {
	for _, spec := range []string{"", "0/2", "3/2", "1/2x", "1", "a/b"} {
		if _, _, err := parsePart(spec); err == nil {
			t.Errorf("parsePart(%q) passed", spec)
		}
	}
	if k, n, err := parsePart("2/3"); err != nil || k != 2 || n != 3 {
		t.Errorf("parsePart(2/3) = %d, %d, %v", k, n, err)
	}
}
