// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CaseExport names each side, so it serves a data comparison and never a blind score.
// It holds record text and no reviewer notes.
type CaseExport struct {
	ID                        ids.UUID
	FreshStart, Failed        bool
	Withheld                  bool
	Evidence, RequestEvidence string
	Live, Candidate           BlindAnswer
	LiveCost, CandidateCost   ReviewCost
}

func (item *comparisonCaseRecord) candidateCost() ReviewCost {
	return ReviewCost{Usage: item.usage, SQL: item.sql, Duration: item.duration}
}

// export leaves out the answers until the candidate has read the evidence,
// because only then do both sides use the aliases of that evidence.
func (item *comparisonCaseRecord) export() CaseExport {
	totals := newCaseTotals(0)
	totals.count(item)
	out := CaseExport{
		ID: item.id, FreshStart: item.fresh, Failed: item.candidate == nil || item.failed,
		LiveCost: totals.LiveCost, CandidateCost: totals.CandidateCost,
	}
	out.LiveCost.ratios(len(item.facts), 0)
	out.CandidateCost.ratios(len(item.facts), 0)
	if item.evidence != "" {
		out.Evidence, out.RequestEvidence = item.evidence, item.requestEvidence
		out.Live = BlindAnswer{item.first[0], slices.Clone(item.live)}
		out.Candidate = BlindAnswer{item.first[1], slices.Clone(item.candidate)}
	}
	return out
}

// Export writes the summary and every case into the private directory and
// returns both paths. A case whose sources the reader can no longer read keeps only its counts.
func (c *Comparison) Export(ctx context.Context) (report, cases string, err error) {
	if !c.owner(ctx) {
		return "", "", apperrors.ErrPermissionDenied
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	c.mu.Lock()
	if c.busy {
		c.mu.Unlock()
		return "", "", fmt.Errorf("%w: a case is still running; wait for it first", apperrors.ErrConflict)
	}
	summary := c.summaryLocked()
	checks := make([]func(context.Context) error, 0, len(c.cases))
	exports := make([]CaseExport, 0, len(c.cases))
	for _, item := range c.cases {
		checks = append(checks, item.check)
		exports = append(exports, item.export())
	}
	c.mu.Unlock()
	for i, check := range checks {
		if check(ctx) != nil {
			exports[i].Withheld = true
			exports[i].RequestEvidence = ""
			exports[i].Evidence, exports[i].Live, exports[i].Candidate = "", BlindAnswer{}, BlindAnswer{}
		}
	}
	// A check that failed because the context ended says nothing about access.
	if err = ctx.Err(); err != nil {
		return "", "", err
	}
	slices.SortFunc(exports, func(a, b CaseExport) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	summaryBody, err := json.Marshal(summary)
	if err != nil {
		return "", "", err
	}
	casesBody, err := json.Marshal(exports)
	if err != nil {
		return "", "", err
	}
	id := c.plan.ID.String()
	report, cases = id+".report.json", id+".cases.json"
	if err = c.plan.discard(id+".report.pending", id+".cases.pending"); err != nil {
		return "", "", err
	}
	if err = c.plan.save(id+".report.pending", report, summaryBody); err != nil {
		return "", "", err
	}
	if err = c.plan.save(id+".cases.pending", cases, casesBody); err != nil {
		return "", "", err
	}
	return filepath.Join(c.plan.Directory, report), filepath.Join(c.plan.Directory, cases), nil
}

// discard removes export files a crash left half-written. The plan claim keeps
// one process per directory, so no other export can be writing them.
func (p ComparisonPlan) discard(names ...string) (err error) {
	root, err := os.OpenRoot(p.Directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, name := range names {
		if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
