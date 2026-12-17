// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"strings"
	"testing"
)

const sample = `package crmcontracts
import "time"

type ServerInterface interface { ListNotices() }
type NotificationPage struct { Items []NotificationItem }
type NotificationItem struct {
 At time.Time
 Origin *NoticeOrigin
}
type NoticeOrigin struct { Actor string }
type ApprovalSummaryField string
type ApprovalSummaryParts struct { Fields []ApprovalSummaryField }
type SystemDisplay struct { Locale SystemDisplayLocale }
type SystemDisplayGeneratedParts string
type SystemDisplayLocale string
const (
 SystemDisplayLocaleEn SystemDisplayLocale = "en"
)
func (l SystemDisplayLocale) Valid() bool { return l == SystemDisplayLocaleEn }
`

func TestResponseEditsStayWithTheirOwner(t *testing.T) {
	t.Parallel()
	base, err := split([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ before, after, changed string }{
		{"Items []NotificationItem", "Items []NotificationItem; More bool", "notifications/api_gen.go"},
		{"Actor string", "Actor string; Event int", "common/api_gen.go"},
		{"ListNotices()", "ListNotices(); MarkRead()", "api_gen.go"},
		{"Items []NotificationItem", "Items []NotificationItem", ""},
	} {
		changed, err := split([]byte(strings.Replace(sample, tc.before, tc.after, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if len(changed) != len(base) {
			t.Fatalf("file count changed for %s", tc.before)
		}
		for path, src := range base {
			if bytes.Equal(src, changed[path]) == (tc.changed == path) {
				t.Errorf("editing %q gave an unexpected diff for %s", tc.before, path)
			}
		}
	}
}

func TestSharedEnumsKeepTheirMethodsAndOneDefinition(t *testing.T) {
	t.Parallel()
	files, err := split([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"api_gen.go":               {"type ServerInterface interface"},
		"common/api_gen.go":        {"func (l SystemDisplayLocale) Valid() bool", `SystemDisplayLocaleEn SystemDisplayLocale = "en"`},
		"common_gen.go":            {"type SystemDisplayLocale = common.SystemDisplayLocale", "const SystemDisplayLocaleEn = common.SystemDisplayLocaleEn"},
		"notifications/api_gen.go": {`"time"`, "type NoticeOrigin = common.NoticeOrigin", "type NotificationItem struct"},
	} {
		for _, part := range want {
			if !bytes.Contains(files[name], []byte(part)) {
				t.Errorf("%s is missing %q", name, part)
			}
		}
	}
}

func TestMissingResponseStopsGeneration(t *testing.T) {
	t.Parallel()
	_, err := split([]byte(strings.Replace(sample, "type NotificationPage", "type Renamed", 1)))
	if err == nil || !strings.Contains(err.Error(), "NotificationPage") {
		t.Fatalf("want a missing NotificationPage error, got %v", err)
	}
}
