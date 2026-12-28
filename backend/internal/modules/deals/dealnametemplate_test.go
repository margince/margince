// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"errors"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/httperr"
)

func TestRenderDealName(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 100)
	for _, tc := range []struct {
		name, template, company, pipeline, want string
	}{
		{"none", "", "Company A", "Sales", "Company A"},
		{"company only", "Partner acquisition {company}", "Company A", "Sales", "Partner acquisition Company A"},
		{"both", "{company} - {pipeline}", "Company A", "Sales", "Company A - Sales"},
		{"repeated", "{company} {company}", "Company A", "Sales", "Company A Company A"},
		{"empty pipeline is trimmed", "{company} - {pipeline}", "Company A", "", "Company A -"},
		{"blank result falls back", "{pipeline}", "Company A", " ", "Company A"},
		{"unknown stays literal", "{topic} {company}", "Company A", "Sales", "{topic} Company A"},
		{"value braces are not re-expanded", "{company}", "{pipeline}", "Sales", "{pipeline}"},
		{"no template cuts a long company name", "", long + long, "Sales", long + long[:20]},
		{"blank result cuts a long company name", "{pipeline}", long + long, " ", long + long[:20]},
		{"over the limit is cut", "{company} {pipeline}", long, long, long + " " + long[:19]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var template *string
			if tc.template != "" {
				template = &tc.template
			}
			if got := renderDealName(template, tc.company, tc.pipeline); got != tc.want {
				t.Fatalf("renderDealName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCleanDealNameTemplate(t *testing.T) {
	t.Parallel()
	if got, err := cleanedDealNameTemplate(nil); got != nil || err != nil {
		t.Fatalf("nil = %v, %v", got, err)
	}
	for _, blank := range []string{"", "  \t", "\u200b"} {
		if got, err := CleanDealNameTemplate(blank); got != "" || err != nil {
			t.Fatalf("%q = %q, %v; want cleared", blank, got, err)
		}
	}
	if got, err := CleanDealNameTemplate("  {company} - {pipeline} "); err != nil || got != "{company} - {pipeline}" {
		t.Fatalf("known placeholders = %q, %v", got, err)
	}
	_, err := CleanDealNameTemplate("{topic} deal")
	var detailed *httperr.DetailedError
	if !errors.As(err, &detailed) || detailed.Status != 422 || !strings.Contains(detailed.Detail, "{topic}") {
		t.Fatalf("unknown placeholder err = %v, want a 422 naming {topic}", err)
	}
	if _, err := CleanDealNameTemplate(strings.Repeat("a", 121)); err == nil {
		t.Fatal("a template past the deal name limit was accepted")
	}
}
