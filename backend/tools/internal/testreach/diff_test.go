// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package testreach

import (
	"slices"
	"strings"
	"testing"
)

func TestARenameWithoutAnEditChangesTheNewPathWholeAndDeletesTheOld(t *testing.T) {
	diff := "diff --git a/old/a.go b/new/a.go\nsimilarity index 100%\nrename from old/a.go\nrename to new/a.go\n" +
		"diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -3,1 +3,1 @@\n-old line\n+new line\n"
	d, err := ParseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	if renamed := d.Files["new/a.go"]; renamed == nil || !renamed.Touches(1, 1) || !renamed.Touches(900, 901) {
		t.Errorf("the renamed file is %+v, want a change that touches every line", renamed)
	}
	if !slices.Equal(d.Deleted, []string{"old/a.go"}) {
		t.Errorf("deleted %v, want [old/a.go]", d.Deleted)
	}
	if x := d.Files["x.go"]; x == nil || x.Touches(1, 2) || !x.Touches(3, 3) || !slices.Equal(x.Removed, []string{"old line"}) {
		t.Errorf("the edited file after the rename is %+v, want line 3 changed and its old text kept", x)
	}
}

func TestADeletedBinaryFileIsDeleted(t *testing.T) {
	diff := "diff --git a/img.png b/img.png\ndeleted file mode 100644\nindex 1111111..0000000\nBinary files a/img.png and /dev/null differ\n"
	d, err := ParseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Deleted, []string{"img.png"}) || len(d.Files) != 0 {
		t.Errorf("deleted %v and changed %v, want img.png deleted only", d.Deleted, d.Files)
	}
}
