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
