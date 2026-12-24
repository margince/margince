// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command split-contract partitions the declarations oapi-codegen writes for
// crm.yaml into one package per API tag, plus one for the models two or more
// tags reach. The root package keeps the chi server, which imports them all.
// So a change to one tag's models rebuilds only the code that reads that tag.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
)

func main() {
	goFile := flag.String("go", ".build/api_gen.go", "the generator's unpartitioned output")
	specFile := flag.String("spec", ".build/openapi30.yaml", "the contract the generator read")
	out := flag.String("out", ".", "the contracts package directory")
	flag.Parse()
	if err := run(*goFile, *specFile, *out); err != nil {
		log.Fatalf("split-contract: %v", err)
	}
}

func run(goFile, specFile, out string) error {
	source, err := os.ReadFile(goFile) // #nosec G304 -- a path the generate directive names
	if err != nil {
		return err
	}
	spec, err := os.ReadFile(specFile) // #nosec G304 -- a path the generate directive names
	if err != nil {
		return err
	}
	contract, err := readContract(spec)
	if err != nil {
		return err
	}
	files, err := split(source, contract)
	if err != nil {
		return err
	}
	if err := removeStalePackages(out, files); err != nil {
		return err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		path := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0o600); err != nil { // #nosec G703 -- a package file under the output directory the caller named
			return err
		}
	}
	return nil
}

// removeStalePackages deletes a generated tag package the contract no longer
// has, so a renamed or emptied tag leaves no orphan behind for drift to miss.
func removeStalePackages(out string, files map[string][]byte) error {
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		generated := filepath.Join(entry.Name(), generatedFile)
		if !entry.IsDir() || files[generated] != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(out, generated)); err != nil {
			continue
		}
		if err := os.Remove(filepath.Join(out, generated)); err != nil {
			return fmt.Errorf("removing the stale %s: %w", generated, err)
		}
	}
	return nil
}
