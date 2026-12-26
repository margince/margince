// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
)

// testMap is what the integration lane's tests ran on one commit of `main`.
// A function is named `<package dir>.<name>` or `<package dir>.<receiver>.<name>`,
// with the directory relative to backend/, so a name survives the line moves
// of later commits.
type testMap struct {
	Commit string   `json:"commit"`
	Funcs  []string `json:"funcs"`
	Groups []group  `json:"groups"`
	// Refs holds, for each package-level type, constant and variable, the
	// functions whose bodies name it.
	Refs map[string][]int `json:"refs"`
	// VarRefs holds, for each package-level declaration, the package-level
	// variables whose initializers name it.
	VarRefs map[string][]string `json:"var_refs"`
	// Embeds holds, for each file a `//go:embed` takes in, its package and the
	// variables it fills.
	Embeds map[string]embed `json:"embeds"`
	// Links holds, for each test package, the backend packages its binary links.
	Links    map[string][]string `json:"links"`
	Packages []string            `json:"packages"`
}

// group is one test file of the lane, run as one process. Complete is false
// when that run failed: its coverage may stop short, so pick always takes it.
type group struct {
	Dir      string   `json:"dir"`
	File     string   `json:"file"`
	Tests    []string `json:"tests"`
	Seconds  float64  `json:"seconds"`
	Funcs    []int    `json:"funcs"`
	Complete bool     `json:"complete"`
}

type embed struct {
	Pkg  string   `json:"pkg"`
	Vars []string `json:"vars"`
}

func writeMap(path string, m testMap) error {
	out, err := os.Create(path) // #nosec G304 G703 -- the output path the caller names
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(out)
	if err := json.NewEncoder(zw).Encode(m); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return out.Close()
}

func readMap(path string) (testMap, error) {
	var m testMap
	raw, err := os.ReadFile(path) // #nosec G304 G703 -- the map the caller names
	if err != nil {
		return m, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return m, fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.NewDecoder(zr).Decode(&m); err != nil {
		return m, fmt.Errorf("read %s: %w", path, err)
	}
	if m.Commit == "" || len(m.Groups) == 0 {
		return m, fmt.Errorf("read %s: the map names no commit or holds no test", path)
	}
	return m, nil
}
