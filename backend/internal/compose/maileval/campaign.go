// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"time"
)

// Campaign keeps whole threads apart across the three evaluation periods.
type Campaign struct{ Development, Historical, Unseen Panel }

// Report omits stages the candidate has not qualified to enter.
type Report struct {
	Development        Comparison
	Historical, Unseen *Comparison
	// Passing the offline screen can only request a release review.
	ReadyForReview bool
}

// Evaluate stops at the first failed period so unseen examples remain held out.
func (c Campaign) Evaluate() (Report, error) {
	if len(c.Development.Sample.Sources) != 200 {
		return Report{}, errors.New("development requires 200 messages")
	}
	var result Report
	var err error
	result.Development, err = Compare(c.Development, 98)
	if err != nil || !result.Development.Candidate.MeetsTarget || result.Development.Candidate.Unpriced != 0 {
		return result, err
	}
	if len(c.Historical.Sample.Sources) != 2000 {
		return result, errors.New("historical evaluation requires 2000 messages")
	}
	if err = nextPeriod(c.Development, c.Historical); err != nil {
		return result, err
	}
	historical, err := Compare(c.Historical, 97)
	if err != nil {
		return result, err
	}
	result.Historical = &historical
	if !historical.Candidate.MeetsTarget || historical.Candidate.Unpriced != 0 {
		return result, nil
	}
	if err = nextPeriod(c.Historical, c.Unseen); err != nil {
		return result, err
	}
	if err = nextPeriod(c.Development, c.Unseen); err != nil {
		return result, err
	}
	unseen, err := Compare(c.Unseen, 98)
	if err != nil {
		return result, err
	}
	result.Unseen = &unseen
	result.ReadyForReview = unseen.Candidate.MeetsTarget && unseen.Candidate.ActionEvidence && historical.Candidate.ActionEvidence && complete(historical) && complete(unseen)
	return result, nil
}

func complete(c Comparison) bool {
	return c.MissingBaseline == 0 && c.Candidate.Unpriced == 0 && c.Incumbent.Unpriced == 0 && c.Candidate.UnknownProposals == 0 && c.Candidate.UnknownSelected == 0
}

func nextPeriod(earlier, later Panel) error {
	a, b := earlier.Sample.Candidate, later.Sample.Candidate
	if a.Model != b.Model || a.Policy != b.Policy {
		return errors.New("freeze the same candidate policy and model across periods")
	}
	threads := map[string]bool{}
	seen := map[string]bool{}
	var end time.Time
	for _, s := range earlier.Sample.Sources {
		threads[s.Thread] = true
		seen[s.Key] = true
		if s.At.After(end) {
			end = s.At
		}
	}
	for _, s := range later.Sample.Sources {
		if threads[s.Thread] || seen[s.Key] || !s.At.After(end) {
			return errors.New("use disjoint threads, message versions and chronological periods")
		}
	}
	return nil
}
