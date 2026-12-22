// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

import (
	"errors"
	"testing"
)

func TestRefuseDealForNewProjectByStatus(t *testing.T) {
	t.Parallel()
	withheld := []string{"project_id"}
	cases := []struct {
		name         string
		status       string
		namesProject bool
		masked       *[]string
		allowed      DealStatuses
		wantCode     string
	}{
		{name: "open deal", status: "open"},
		{name: "won deal", status: "won"},
		{name: "lost deal", status: "lost", wantCode: "deal_not_open"},
		{name: "won deal in an import", status: "won", allowed: OpenDealsOnly, wantCode: "deal_not_open"},
		{name: "open deal in an import", status: "open", allowed: OpenDealsOnly},
		{name: "won deal with a project", status: "won", namesProject: true, wantCode: "deal_has_project"},
		{name: "won deal with a withheld project", status: "won", masked: &withheld, wantCode: "deal_has_project"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := RefuseDealForNewProject(tc.status, tc.namesProject, tc.masked, tc.allowed)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("got %v, want the deal admitted", err)
				}
				return
			}
			refusal, ok := errors.AsType[*DealNotLinkableError](err)
			if !ok || refusal.Code != tc.wantCode {
				t.Fatalf("got %v, want refusal %s", err, tc.wantCode)
			}
		})
	}
}
