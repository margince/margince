// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package messagingpolicy

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// UnsourcedWaiverFile sits at the top of a unit's policy folder. Each line is
// `<layer> | <instrument> | <reason>` and names an instrument that may still
// state no source. The compiler reads only Markdown, so it is no layer.
const UnsourcedWaiverFile = "unsourced.txt"

// trackingIssue finds the issue a waiver's reason names, so every waived
// instrument has a place where someone owns finding its source.
var trackingIssue = regexp.MustCompile(`#[0-9]+\b`)

// waiverFields are the parts of one waiver line: the layer, the instrument and
// the reason it has no source yet.
const waiverFields = 3

// CheckSourced refuses an instrument of the unit that names neither a
// source-url nor a check by hand. A line in the waiver file excuses one.
// It also refuses a waiver that names no such instrument, so the list only
// shrinks as sources are found. A waiver whose reason names no issue fails too.
func CheckSourced(fsys fs.FS, unit Unit) error {
	waived, err := UnsourcedWaivers(fsys)
	if err != nil {
		return err
	}
	var failures []error
	for _, key := range slices.Sorted(maps.Keys(waived)) {
		if !trackingIssue.MatchString(waived[key]) {
			failures = append(failures, fmt.Errorf("%s waives %q with no issue in its reason; "+
				"name the issue that tracks its source as #<number>", UnsourcedWaiverFile, key))
		}
	}
	for _, name := range layerNames(unit) {
		unsourced, err := UnsourcedIn(fsys, name)
		if err != nil {
			return err
		}
		for _, instrument := range unsourced {
			key := waiverKey(name, instrument)
			if _, ok := waived[key]; ok {
				delete(waived, key)
				continue
			}
			failures = append(failures, fmt.Errorf("%s: instrument %q states no source-url and no checked-by-hand; "+
				"add the official address of the law as source-url, or have someone read it and set "+
				"checked-by-hand and checked-by", name, instrument))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(waived)) {
		failures = append(failures, fmt.Errorf("%s waives %q, which is no instrument without a source; remove the line",
			UnsourcedWaiverFile, key))
	}
	return errors.Join(failures...)
}

// UnsourcedIn answers the names of the instruments in the layer file name that
// state neither a source-url nor a check by hand.
func UnsourcedIn(fsys fs.FS, name string) ([]string, error) {
	layer, _, err := readLayer(fsys, name)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, in := range layer.Instruments {
		if in.SourceURL == "" && in.CheckedByHand.IsZero() {
			names = append(names, in.Name)
		}
	}
	return names, nil
}

func waiverKey(layer, instrument string) string {
	return layer + " | " + instrument
}

// UnsourcedWaivers answers the instruments the policy folder fsys waives, each
// as `<layer> | <instrument>` mapped to its reason. A missing file waives
// nothing.
func UnsourcedWaivers(fsys fs.FS) (map[string]string, error) {
	raw, err := fs.ReadFile(fsys, UnsourcedWaiverFile)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	waived := map[string]string{}
	for n, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, " | ")
		if len(fields) != waiverFields || slices.ContainsFunc(fields, blank) {
			return nil, fmt.Errorf("%s:%d: write `<layer> | <instrument> | <reason>`", UnsourcedWaiverFile, n+1)
		}
		key := waiverKey(fields[0], fields[1])
		if _, ok := waived[key]; ok {
			return nil, fmt.Errorf("%s:%d waives %q a second time", UnsourcedWaiverFile, n+1, key)
		}
		waived[key] = fields[2]
	}
	return waived, nil
}

func blank(field string) bool {
	return strings.TrimSpace(field) == ""
}
