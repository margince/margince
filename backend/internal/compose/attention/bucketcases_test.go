// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

var updateBucketCases = flag.Bool("update-bucket-cases", false,
	"rewrite testdata/bucketcases.json from what bucketOf answers")

const bucketCasesFile = "testdata/bucketcases.json"

// One table, written from bucketOf over every fact the wire carries, holds the
// Home rail's pressureOf (frontend/src/features/brief/brief.horizon.tsx) to it.
type bucketCase struct {
	Name        string  `json:"name"`
	Destination string  `json:"destination"`
	Urgent      bool    `json:"urgent"`
	DueGroup    *string `json:"due_group"`
	DueAt       bool    `json:"due_at"`
	Overdue     bool    `json:"overdue"`
	Bucket      string  `json:"bucket"`
}

func sourcesByDestination() map[string][]crmcontracts.WorklistItemSource {
	bound := map[string][]crmcontracts.WorklistItemSource{}
	for _, source := range ClassifiedSources() {
		at := string(DestinationOfSource(source))
		bound[at] = append(bound[at], source)
	}
	for _, sources := range bound {
		slices.Sort(sources)
	}
	return bound
}

// Destinations come from the catalog, which destinationOf stamps; receipt is never sent.
func allWireFacts(t *testing.T, destinations []string) []bucketCase {
	t.Helper()
	groups := []*string{nil}
	for _, group := range contractEnum(t, "WorklistItemDueGroup") {
		groups = append(groups, new(string(group)))
	}
	var out []bucketCase
	for _, destination := range destinations {
		for _, urgent := range []bool{true, false} {
			for _, group := range groups {
				for _, dueAt := range []bool{true, false} {
					for _, overdue := range []bool{true, false} {
						c := bucketCase{Destination: destination, Urgent: urgent, DueGroup: group, DueAt: dueAt, Overdue: overdue}
						c.Name = caseName(c)
						out = append(out, c)
					}
				}
			}
		}
	}
	return out
}

func caseName(c bucketCase) string {
	group := "none sent"
	if c.DueGroup != nil {
		group = *c.DueGroup
	}
	return fmt.Sprintf("%s, urgent %v, due group %s, due_at %v, overdue %v", c.Destination, c.Urgent, group, c.DueAt, c.Overdue)
}

// bucketVariants differ only off the wire: source, level within band, a pin.
func bucketVariants(c bucketCase, sources []crmcontracts.WorklistItemSource) []ranked {
	levels := []int{levelMaterialRisk, levelAgreed, levelBlocking, levelRoutine}
	if c.Urgent {
		levels = []int{levelWaiting, levelPromise}
	}
	var rows []ranked
	for _, source := range sources {
		for _, level := range levels {
			for _, pinned := range []bool{false, true} {
				item := crmcontracts.WorklistItem{Source: source, Level: level, Overdue: new(c.Overdue)}
				if c.DueGroup != nil {
					item.DueGroup = new(crmcontracts.WorklistItemDueGroup(*c.DueGroup))
				}
				row := ranked{item: item, pinned: pinned, semanticLevel: level}
				if pinned {
					row.item.Level = levelPinned
				}
				if c.DueAt {
					due := time.Date(2026, 9, 13, 15, 0, 0, 0, time.UTC)
					row.item.DueAt, row.deadlineAt = &due, due
				}
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// bucketOfCase is the one bucket every variant of the case reaches.
func bucketOfCase(t *testing.T, c bucketCase, sources []crmcontracts.WorklistItemSource) string {
	t.Helper()
	answers := map[string]bool{}
	for _, row := range bucketVariants(c, sources) {
		if string(destinationOf(row)) != c.Destination || urgentWork(row) != c.Urgent {
			t.Fatalf("%s: a variant row would carry other wire facts", c.Name)
		}
		buckets := crmcontracts.WorklistBuckets{}
		bucketOf(row, semanticLevelOf(row), &buckets)
		named := bucketNamed(buckets)
		if len(named) != 1 {
			t.Fatalf("%s: bucketOf counted one row under %v", c.Name, named)
		}
		answers[named[0]] = true
	}
	if len(answers) != 1 {
		t.Errorf("%s: rows alike on the wire reach %v, so no client can tell them apart", c.Name, answers)
	}
	for bucket := range answers {
		return bucket
	}
	return ""
}

func bucketNamed(buckets crmcontracts.WorklistBuckets) []string {
	var named []string
	value := reflect.ValueOf(buckets)
	for i := range value.NumField() {
		if value.Field(i).Int() > 0 {
			named = append(named, jsonName(value.Type().Field(i)))
		}
	}
	return named
}

func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return name
}

func derivedBucketCases(t *testing.T) []bucketCase {
	t.Helper()
	bound := sourcesByDestination()
	destinations := make([]string, 0, len(bound))
	for destination := range bound {
		destinations = append(destinations, destination)
	}
	slices.Sort(destinations)
	cases := allWireFacts(t, destinations)
	for i := range cases {
		cases[i].Bucket = bucketOfCase(t, cases[i], bound[cases[i].Destination])
	}
	return cases
}

func encodeBucketCases(t *testing.T, cases []bucketCase) []byte {
	t.Helper()
	lines := make([]string, 0, len(cases))
	for _, c := range cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("encoding a bucket case: %v", err)
		}
		lines = append(lines, "  "+string(line))
	}
	return []byte("[\n" + strings.Join(lines, ",\n") + "\n]\n")
}

func committedBucketCases(t *testing.T) []bucketCase {
	t.Helper()
	raw, err := os.ReadFile(bucketCasesFile)
	if err != nil {
		t.Fatalf("reading the bucket cases: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var cases []bucketCase
	if err := decoder.Decode(&cases); err != nil {
		t.Fatalf("parsing the bucket cases: %v", err)
	}
	return cases
}

func TestTheBucketCasesAreBucketOfOverEveryWireFact(t *testing.T) {
	derived := derivedBucketCases(t)
	if *updateBucketCases {
		if err := os.WriteFile(bucketCasesFile, encodeBucketCases(t, derived), 0o644); err != nil {
			t.Fatalf("writing the bucket cases: %v", err)
		}
		return
	}
	committed := committedBucketCases(t)
	if !reflect.DeepEqual(committed, derived) {
		t.Errorf("%s is not what bucketOf answers over every wire fact (%d committed, %d derived); "+
			"regenerate it with go test ./internal/compose/attention -run BucketCases -update-bucket-cases",
			bucketCasesFile, len(committed), len(derived))
	}
}

func TestTheBucketCasesReachEveryBucket(t *testing.T) {
	t.Parallel()
	reached := map[string]bool{}
	for _, c := range committedBucketCases(t) {
		reached[c.Bucket] = true
	}
	kind := reflect.TypeFor[crmcontracts.WorklistBuckets]()
	for i := range kind.NumField() {
		name := jsonName(kind.Field(i))
		if !reached[name] {
			t.Errorf("no bucket case reaches %q, so the client's reading of it is unchecked", name)
		}
		delete(reached, name)
	}
	for name := range reached {
		t.Errorf("a bucket case names %q, which WorklistBuckets does not carry", name)
	}
}
