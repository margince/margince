// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every table Home reads has a trigger that raises the reader's day version.
//
// GET /v1/home/deals answers 304 while the day version a client holds is
// current (home_day_version, migration 1797205200). A table Home reads that no
// trigger covers would let a held tag outlive a change to what Home shows.
//
// The census reads the SQL of the files that build Home's rows. It takes every
// table named after `FROM` or `JOIN`. Each must carry a home_day_version trigger in
// the head catalog. Tables Home reaches only through a shared store, which the
// file read cannot see, are listed by name.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// homeReadSources are the files whose SQL builds Home's rows.
var homeReadSources = []string{
	"internal/compose/home*.go",
	"internal/compose/attention/home*.go",
	"internal/compose/dealstatus/home*.go",
	"internal/compose/dealstatus/storedread.go",
	"internal/compose/dealstatus/standingreads.go",
	"internal/compose/dealstatus/movedismissal.go",
	"internal/compose/dealstatus/notright.go",
	"internal/modules/*/home*.go",
	"internal/modules/deals/standingstore.go",
}

// homeReadSkipped are files the patterns above match that do not build Home's
// rows: the repair protocol and the version read itself.
var homeReadSkipped = regexp.MustCompile(`/homerepair|/homeversion\.go$|/homeoutcome`)

// homeReadThroughStores are tables Home reads in a store the census does not
// cover: access rules, settings, rates and names.
var homeReadThroughStores = []string{
	"app_user", "contact_consent", "field_mask", "fx_rate", "record_grant", "role", "role_assignment",
	"setting", "team", "team_membership",
}

var (
	homeFromTable      = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+([a-z_][a-z0-9_]*)`)
	homeCatalogTrigger = regexp.MustCompile(`^public\.([a-z_][a-z0-9_]*)\.home_day_version_[a-z_]+ CREATE TRIGGER`)
	homeCatalogTable   = regexp.MustCompile(`^public\.([a-z_][a-z0-9_]*) acl=`)
)

func TestEveryTableHomeReadsRaisesTheDayVersion(t *testing.T) {
	t.Parallel()
	catalog := headCatalogLines(t)
	tables, triggered := map[string]bool{}, map[string]bool{}
	for _, line := range catalog {
		if m := homeCatalogTable.FindStringSubmatch(line); m != nil {
			tables[m[1]] = true
		}
		if m := homeCatalogTrigger.FindStringSubmatch(line); m != nil {
			triggered[m[1]] = true
		}
	}
	read := map[string][]string{}
	for _, pattern := range homeReadSources {
		files, err := gatekit.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") || homeReadSkipped.MatchString("/"+file) {
				continue
			}
			raw, err := gatekit.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range homeFromTable.FindAllStringSubmatch(string(raw), -1) {
				if tables[m[1]] && !slices.Contains(read[m[1]], file) {
					read[m[1]] = append(read[m[1]], file)
				}
			}
		}
	}
	if len(read) < 8 || len(triggered) < 10 {
		t.Fatalf("the census found %d tables read and %d with a trigger, fewer than the schema carries: a pattern or the catalog moved", len(read), len(triggered))
	}
	for _, table := range homeReadThroughStores {
		if !tables[table] {
			t.Errorf("%s is listed as read through a store, and the catalog has no such table", table)
		}
		read[table] = append(read[table], "a shared store")
	}
	for table, files := range read {
		if !triggered[table] {
			t.Errorf("Home reads %s (%s) and no home_day_version trigger raises the day version when it changes. Add one in a migration, so a held tag cannot outlive the change", table, strings.Join(files, ", "))
		}
	}
}
