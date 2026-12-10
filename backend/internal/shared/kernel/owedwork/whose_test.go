// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package owedwork_test

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

func held(ref string, holder ids.UUID) owedwork.Item {
	item := at(ref, -1, owedwork.FromTask)
	item.Holder = holder
	return item
}

func refs(items []owedwork.Item) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		out = append(out, item.Ref)
	}
	return out
}

func TestAPromiseFallsToItsHolderElseTheRecordOwner(t *testing.T) {
	owner, reader, colleague := ids.NewV7(), ids.NewV7(), ids.NewV7()
	items := []owedwork.Item{held("reader's", reader), held("colleague's", colleague), held("nobody's", ids.UUID{})}

	mine, theirs := owedwork.Whose{Reader: reader, RecordOwner: owner}.Split(items)
	if got := refs(mine); len(got) != 1 || got[0] != "reader's" {
		t.Errorf("the reader's own work is %v, want only the task they hold", got)
	}
	if theirs.Holders != 2 || len(theirs.Work) != 2 || theirs.Only != (ids.UUID{}) {
		t.Errorf("colleagues = %+v, want two colleagues with one promise each and no single name", theirs)
	}

	mine, theirs = owedwork.Whose{Reader: owner, RecordOwner: owner}.Split(items)
	if got := refs(mine); len(got) != 1 || got[0] != "nobody's" {
		t.Errorf("the owner's own work is %v, want the promise nobody took on", got)
	}
	if theirs.Holders != 2 || len(theirs.Work) != 2 {
		t.Errorf("colleagues of the owner = %+v, want the reader and the colleague", theirs)
	}
}

func TestOneColleagueIsNamedWithTheCountOfTheirPromises(t *testing.T) {
	reader, colleague := ids.NewV7(), ids.NewV7()
	items := []owedwork.Item{held("first", colleague), held("second", colleague)}

	mine, theirs := owedwork.Whose{Reader: reader, RecordOwner: colleague}.Split(items)
	if len(mine) != 0 {
		t.Errorf("the reader owes %v, want nothing", refs(mine))
	}
	if theirs.Holders != 1 || theirs.Only != colleague || len(theirs.Work) != 2 {
		t.Errorf("colleagues = %+v, want the one colleague with two promises", theirs)
	}
}

func TestAPromiseOnARecordNobodyOwnsFallsToEveryReader(t *testing.T) {
	items := []owedwork.Item{held("nobody's", ids.UUID{})}
	mine, theirs := owedwork.Whose{Reader: ids.NewV7()}.Split(items)
	if len(mine) != 1 || len(theirs.Work) != 0 {
		t.Errorf("mine = %v, colleagues = %+v; want the promise kept for the reader", refs(mine), theirs)
	}
}

func TestACallerThatIsNoUserKeepsEveryPromise(t *testing.T) {
	items := []owedwork.Item{held("someone's", ids.NewV7())}
	mine, theirs := owedwork.Whose{RecordOwner: ids.NewV7()}.Split(items)
	if len(mine) != 1 || len(theirs.Work) != 0 {
		t.Errorf("mine = %v, colleagues = %+v; want every promise kept", refs(mine), theirs)
	}
}
