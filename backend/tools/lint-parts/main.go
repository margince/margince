// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command lint-parts prints the package patterns of one part of the Go module
// in a folder, one per line, for one runner of the baseline lint pass.
//
// golangci keys each package's cached result on every package it imports, so a
// change low in the tree sends most of the tree back to analysis. CI splits
// that analysis over runners. The parts are folder patterns (./x/... or ./x),
// so golangci reads each with its own build tags, as it reads ./...; a list of
// packages from `go list` would drop a package whose every file has a tag.
// Before it prints, the command fails unless each folder that ./... reaches
// is in exactly one part.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	root := flag.String("root", ".", "the folder of the Go module")
	part := flag.String("part", "", "the part to print, as <k>/<n>")
	flag.Parse()
	if err := run(*root, *part); err != nil {
		fmt.Fprintf(os.Stderr, "lint-parts: %v\n", err)
		os.Exit(1)
	}
}

func run(root, spec string) error {
	k, n, err := parsePart(spec)
	if err != nil {
		return err
	}
	tree, err := scan(root)
	if err != nil {
		return err
	}
	parts, err := split(tree, n)
	if err != nil {
		return err
	}
	_, err = fmt.Println(strings.Join(parts[k-1], "\n"))
	return err
}

func parsePart(spec string) (k, n int, err error) {
	_, err = fmt.Sscanf(spec, "%d/%d", &k, &n)
	if err != nil || k < 1 || k > n || fmt.Sprintf("%d/%d", k, n) != spec {
		return 0, 0, fmt.Errorf("-part %q: want <k>/<n> with 1 <= k <= n", spec)
	}
	return k, n, nil
}
