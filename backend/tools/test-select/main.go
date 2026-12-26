// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command test-select picks the integration tests a diff needs, from a map of
// what each test file of the lane ran on a commit of `main`. The lane does not
// act on the pick yet: CI runs every test and checks that no failed test is
// one the pick would have skipped.
//
//	test-select map   -root <repo> -cover <dir> -commit <sha> -out <map.json.gz>
//	test-select pick  -root <repo> -map <map.json.gz> < diff       (JSON on stdout)
//	test-select check -pick <pick.json> < failed-tests             (Markdown on stdout)
//
// pick reads `git diff -U0 <the map's commit> HEAD` and the checkout at HEAD.
// check reads `module|./package|Test` lines, the lane's failed tests.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/margince/margince/backend/tools/internal/testreach"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "test-select: %v\n", err)
		os.Exit(2)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("name a command: map, pick or check")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	root := flags.String("root", ".", "the repository root")
	coverDir := flags.String("cover", "", "map: the coverage collector's output directory")
	commit := flags.String("commit", "", "map: the commit the coverage ran on")
	output := flags.String("out", "", "map: the map file to write")
	mapFile := flags.String("map", "", "pick: the map file")
	pickFile := flags.String("pick", "", "check: the pick's JSON")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "map":
		if *coverDir == "" || *commit == "" || *output == "" {
			return errors.New("map needs -cover, -commit and -out")
		}
		m, err := buildMap(*root, *coverDir, *commit)
		if err != nil {
			return err
		}
		return writeMap(*output, m)
	case "pick":
		return runPick(*root, *mapFile, in, out)
	case "check":
		return runCheck(*pickFile, in, out)
	}
	return fmt.Errorf("unknown command %q: want map, pick or check", args[0])
}

func runPick(root, mapFile string, diff io.Reader, out io.Writer) error {
	m, err := readMap(mapFile)
	if err != nil {
		return err
	}
	parsed, err := testreach.ParseDiff(diff)
	if err != nil {
		return err
	}
	s, err := pick(root, m, parsed)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(s)
}

func runCheck(pickFile string, failed io.Reader, out io.Writer) error {
	raw, err := os.ReadFile(pickFile) // #nosec G304 -- the pick the caller names
	if err != nil {
		return err
	}
	var s selection
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("%s: %w", pickFile, err)
	}
	v, err := check(s, failed)
	if err != nil {
		return err
	}
	return report(out, s, v)
}
