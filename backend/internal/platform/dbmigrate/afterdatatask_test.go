// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dbmigrate

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestAfterDataTaskReadsTheTaskOffItsOwnLine(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string]string{
		"CREATE TABLE a ();": "",
		AfterDataTaskMarker + " core/1_fix\nALTER TABLE a VALIDATE CONSTRAINT c;":  "core/1_fix",
		"-- why\n  " + AfterDataTaskMarker + "   core/1_fix  \nSET LOCAL x = '1';": "core/1_fix",
	} {
		got, err := Migration{Version: "0002", Name: "x", UpSQL: sql}.AfterDataTask()
		if err != nil || got != want {
			t.Errorf("AfterDataTask(%q) = %q, %v; want %q", sql, got, err, want)
		}
	}
}

// A marker that does not parse would otherwise apply the file ungated, and its
// VALIDATE would fail the upgrade the marker was written to protect.
func TestAMalformedAfterDataTaskMarkerFailsLoad(t *testing.T) {
	t.Parallel()
	for name, sql := range map[string]string{
		"no task":       AfterDataTaskMarker + "\nSELECT 1;",
		"two tasks":     AfterDataTaskMarker + " core/1_a core/2_b\nSELECT 1;",
		"two markers":   AfterDataTaskMarker + " core/1_a\n" + AfterDataTaskMarker + " core/2_b\nSELECT 1;",
		"no space":      "--pgmigrate:after-data-task core/1_a\nSELECT 1;",
		"in prose":      "-- see pgmigrate:after-data-task for why\nSELECT 1;",
		"after a colon": "-- pgmigrate:after-data-task: core/1_a\nSELECT 1;",
		"underscores":   "-- pgmigrate:after_data_task core/1_a\nSELECT 1;",
		"capitals":      "-- pgmigrate:After-Data-Task core/1_a\nSELECT 1;",
		"a lost dash":   "-- pgmigrate:after-datatask core/1_a\nSELECT 1;",
	} {
		fsys := fstest.MapFS{
			"core/0001_gated.up.sql":   {Data: []byte(sql)},
			"core/0001_gated.down.sql": {Data: []byte("SELECT 1;")},
		}
		if _, err := Load(fsys, "core"); err == nil || !strings.Contains(err.Error(), "0001_gated") {
			t.Errorf("%s: Load = %v, want a refusal naming the migration", name, err)
		}
	}
}

func TestAfterNoRowReadsTheQueryOffItsOwnLine(t *testing.T) {
	t.Parallel()
	const task = AfterDataTaskMarker + " core/1_fix\n"
	for sql, want := range map[string]string{
		task + "ALTER TABLE a VALIDATE CONSTRAINT c;":                                                          "",
		task + AfterNoRowMarker + " SELECT 1 FROM a WHERE n < 0\nALTER TABLE a VALIDATE CONSTRAINT c;":         "SELECT 1 FROM a WHERE n < 0",
		"  " + AfterNoRowMarker + "  select 1 from a where held  \n" + task + "SET LOCAL lock_timeout = '3s';": "select 1 from a where held",
	} {
		got, err := Migration{Version: "0002", Name: "x", UpSQL: sql}.AfterNoRow()
		if err != nil || got != want {
			t.Errorf("AfterNoRow(%q) = %q, %v; want %q", sql, got, err, want)
		}
	}
}

// A row query that is not one SELECT would fail every upgrade it reaches. One
// with no task marker would hold the readiness probe.
func TestAMalformedAfterNoRowMarkerFailsLoad(t *testing.T) {
	t.Parallel()
	const task = AfterDataTaskMarker + " core/1_a\n"
	for name, sql := range map[string]string{
		"no query":               task + AfterNoRowMarker + "\nSELECT 1;",
		"not a select":           task + AfterNoRowMarker + " DELETE FROM a\nSELECT 1;",
		"two statements":         task + AfterNoRowMarker + " SELECT 1; DROP TABLE a\nSELECT 1;",
		"a line comment":         task + AfterNoRowMarker + " SELECT 1 FROM a -- remaining rows\nSELECT 1;",
		"a comment after a dash": task + AfterNoRowMarker + " SELECT 1 -/* unfinished\nSELECT 1;",
		"a block comment":        task + AfterNoRowMarker + " SELECT 1 FROM a /* held */ WHERE n < 0\nSELECT 1;",
		"two markers":            task + AfterNoRowMarker + " SELECT 1 FROM a\n" + AfterNoRowMarker + " SELECT 1 FROM b\nSELECT 1;",
		"no task":                AfterNoRowMarker + " SELECT 1 FROM a\nSELECT 1;",
		"in prose":               task + "-- see pgmigrate:after-no-row for why\nSELECT 1;",
		"underscores":            task + "-- pgmigrate:after_no_row SELECT 1 FROM a\nSELECT 1;",
	} {
		fsys := fstest.MapFS{
			"core/0001_gated.up.sql":   {Data: []byte(sql)},
			"core/0001_gated.down.sql": {Data: []byte("SELECT 1;")},
		}
		if _, err := Load(fsys, "core"); err == nil || !strings.Contains(err.Error(), "0001_gated") {
			t.Errorf("%s: Load = %v, want a refusal naming the migration", name, err)
		}
	}
}
