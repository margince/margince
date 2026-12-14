// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"slices"
	"testing"
)

func TestHistorySourceKeysNameTheFileAndItsIndex(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		source  string
		want    []string
		wantErr bool
	}{
		"a stored file": {source: `{"file":"ws/u/r.pst","name":"a.pst"}`, want: []string{"ws/u/r.pst", "ws/u/r.json"}},
		"no file":       {source: `{}`},
		"not a pst":     {source: `{"file":"ws/u/r.txt"}`},
		"unreadable":    {source: `[`, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := historySourceKeys([]byte(tc.source))
			if (err != nil) != tc.wantErr || !slices.Equal(got, tc.want) {
				t.Fatalf("historySourceKeys(%s) = %v, %v; want %v, err=%v", tc.source, got, err, tc.want, tc.wantErr)
			}
		})
	}
}
