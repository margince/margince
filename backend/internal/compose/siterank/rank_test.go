// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package siterank

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type rankingModel struct {
	calls   int
	request model.Request
	answer  string
	err     error
}

func (m *rankingModel) Complete(_ context.Context, req model.Request) (model.Response, error) {
	m.calls++
	m.request = req
	return model.Response{Text: m.answer}, m.err
}

func TestOnlyOriginalSameSitePositionsCanMove(t *testing.T) {
	const seed = "https://factory.test"
	urls := []string{seed + "/one?key=private", seed + "/one#fragment", "https://elsewhere.test/out", "https://user:pass@factory.test/private", seed + "/two"}
	brain := &rankingModel{answer: `{"order":[-1,0,3,2,2,1]}`}
	order := Rank(t.Context(), brain, seed, urls, 1)
	if !slices.Equal(order, []int{4, 1}) {
		t.Fatalf("positions %v", order)
	}
	msg := brain.request.Messages[0].Content
	if !strings.Contains(msg, "1 "+seed+"/one\n2 "+seed+"/two\n") || strings.ContainsAny(msg, "?#@") || strings.Contains(msg, "elsewhere") || strings.Contains(msg, "private") {
		t.Fatalf("unexpected URL list %q", msg)
	}
}

func TestRankFallsBackWithoutChangingCandidates(t *testing.T) {
	const seed = "https://company.test"
	urls := []string{seed + "/a", seed + "/b"}
	for _, brain := range []*rankingModel{
		{err: context.DeadlineExceeded, answer: `{"order":[2]}`},
		{answer: `{"order":["https://other.test/invented"]}`},
		{answer: `{"order":[999]}`},
		{answer: "refused"},
	} {
		if got := Rank(t.Context(), brain, seed, urls, 1); len(got) != 0 || brain.calls != 1 {
			t.Fatalf("got %v from %d calls", got, brain.calls)
		}
	}
}

func TestRankingCostIsBoundedAndSmallSitesSkipIt(t *testing.T) {
	const seed = "https://company.test"
	brain := &rankingModel{answer: `{"order":[2]}`}
	var urls []string
	for i := range 500 {
		urls = append(urls, fmt.Sprintf("%s/%d/%s", seed, i, strings.Repeat("x", 100)))
	}
	if got := Rank(t.Context(), brain, seed, urls, 500); len(got) != 0 || brain.calls != 0 {
		t.Fatal("ranked a queue that fits")
	}
	got := Rank(t.Context(), brain, seed, urls, 10)
	if !slices.Equal(got, []int{1}) || brain.calls != 1 || len(brain.request.Messages[0].Content) > maxBytes+200 || brain.request.MaxTokens != 1024 {
		t.Fatal("unbounded ranking request")
	}
}
