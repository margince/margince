// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func tenMessages() []byte {
	inbox := &wfolder{name: "Inbox"}
	for i := range 10 {
		inbox.msgs = append(inbox.msgs, &wmsg{subject: fmt.Sprintf("m%d", i), plain: strings.Repeat("a", 4000)})
	}
	return buildPST(&wfolder{name: "Top", kids: []*wfolder{inbox}}, wopts{})
}

// walkCounting walks every folder and counts messages read and left undecoded.
func walkCounting(t *testing.T, r *Reader) (read, undecoded int) {
	t.Helper()
	err := r.Walk(context.Background(), nil, func(m Message) error {
		if m.Damaged == nil {
			read++
		} else if errors.Is(m.Damaged, ErrTooLarge) {
			undecoded++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	return read, undecoded
}

func TestDecodingStopsAtTheBudgetAndTheWalkStillEnds(t *testing.T) {
	data := tenMessages()

	whole := openFile(t, data, Limits{})
	if read, undecoded := walkCounting(t, whole); read != 10 || undecoded != 0 {
		t.Fatalf("within the budget: read %d, undecoded %d, want 10 and 0", read, undecoded)
	}

	half := openFile(t, data, Limits{DecodeBudget: whole.decoded / 2})
	read, undecoded := walkCounting(t, half)
	if read == 0 || undecoded == 0 || read+undecoded != 10 {
		t.Errorf("past the budget: read %d, undecoded %d, want both and 10 in all", read, undecoded)
	}
	if half.decoded >= whole.decoded {
		t.Errorf("decoded %d bytes under a budget, %d without", half.decoded, whole.decoded)
	}
}

func TestFoldersOfEveryClassCountAgainstTheFolderCap(t *testing.T) {
	top := &wfolder{name: "Top"}
	for i := range 6 {
		top.kids = append(top.kids, &wfolder{name: fmt.Sprintf("c%d", i), class: "IPF.Contact"})
	}
	data := buildPST(top, wopts{})

	if _, err := openFile(t, data, Limits{MaxFolders: 6}).Folders(); err != nil {
		t.Fatalf("at the cap: %v", err)
	}
	if _, err := openFile(t, data, Limits{MaxFolders: 5}).Folders(); !errors.Is(err, ErrTooLarge) {
		t.Errorf("past the cap: err = %v, want ErrTooLarge", err)
	}
}
