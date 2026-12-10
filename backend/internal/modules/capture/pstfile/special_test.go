// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import "testing"

// localizedTree names the roles in German, so a reader that matched English
// display names would find none of them.
func localizedTree() *wfolder {
	msg := func(s string) []*wmsg { return []*wmsg{{subject: s, plain: "x", delivered: t0}} }
	return &wfolder{name: "Oberste Ebene", kids: []*wfolder{
		{name: "Posteingang", class: "IPF.Note", msgs: msg("in")},
		{name: "Gesendete Elemente", class: "IPF.Note", role: "sent", msgs: msg("out")},
		{name: "Gelöschte Elemente", class: "IPF.Note", role: "deleted", msgs: msg("gone")},
		{name: "Junk-E-Mail", class: "IPF.Note", role: "junk", msgs: msg("spam")},
		{name: "Sent Items", class: "IPF.Note", msgs: msg("plain folder with an English name")},
	}}
}

func TestLocalizedSpecialFoldersAreFoundByTheFilesOwnRecord(t *testing.T) {
	r := openFile(t, buildPST(localizedTree(), wopts{}), Limits{})
	got, err := r.Folders()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Posteingang": "", "Gesendete Elemente": SpecialSent, "Gelöschte Elemente": SpecialDeleted,
		"Junk-E-Mail": SpecialJunk, "Sent Items": "",
	}
	if len(got) != len(want) {
		t.Fatalf("folders = %+v", got)
	}
	for _, f := range got {
		if f.Special != want[f.Path] {
			t.Errorf("folder %q special = %q, want %q", f.Path, f.Special, want[f.Path])
		}
	}
	sent := 0
	err = r.Walk(t.Context(), nil, func(m Message) error {
		if m.FolderSpecial == SpecialSent {
			sent++
		}
		return nil
	})
	if err != nil || sent != 1 {
		t.Fatalf("messages of the sent folder = %d, err %v", sent, err)
	}
}

func TestMultiBinaryAtRefusesBrokenLists(t *testing.T) {
	good := concat(u32(2), u32(12), u32(14), []byte{1, 2, 3})
	for name, tc := range map[string]struct {
		in   []byte
		i    int
		want int
	}{
		"first": {good, 0, 2}, "last runs to the end": {good, 1, 1},
		"short":        {[]byte{1}, 0, 0},
		"past count":   {good, 2, 0},
		"offset table": {concat(u32(9), u32(0)), 0, 0},
		"bad offset":   {concat(u32(1), u32(99)), 0, 0},
	} {
		if got := multiBinaryAt(tc.in, tc.i); len(got) != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if _, ok := entryNID([]byte{1}); ok {
		t.Error("a short entry id gave a node id")
	}
}

func TestAFolderTwoRolesClaimHasNoRole(t *testing.T) {
	r := &Reader{roleNID: map[string]uint32{SpecialSent: 7, SpecialJunk: 7, SpecialDeleted: 9}}
	if got := r.special(7); got != "" {
		t.Errorf("a folder claimed as sent and junk has role %q, want none", got)
	}
	if got := r.special(9); got != SpecialDeleted {
		t.Errorf("a single claim has role %q, want %q", got, SpecialDeleted)
	}
}
