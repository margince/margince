// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package maileval compares archived mail assessments without a provider or database.
package maileval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	labelConfidential = "confidential"
	labelWork         = "work"
	labelUnknown      = "unknown"
	labelRestricted   = "restricted"
	labelPermitted    = "permitted"
	labelYes          = "yes"
	labelInbound      = "inbound"
	labelOutbound     = "outbound"
	roleAuthor        = "author"
	roleDirect        = "direct"
	marketingCue      = "marketing"
	labelAbstain      = "abstain"
)

// Source identifies one owner-specific version. Digest binds all visible evidence,
// including attachments and identity claims, without exporting the evidence itself.
type Source struct {
	Key, Thread, Digest string
	At                  time.Time
	Direction           string
	Prior               []string
}

// Judgment keeps usefulness independent from disclosure and action.
type Judgment struct {
	Work, Privacy, Action string
}

// Prediction binds the decisions and their bill to the evidence shown.
//
//nolint:tagliatelle // The saved replay format uses Go field names, including the visibility evidence.
type Prediction struct {
	Digest                            string
	Work, Protected, Review, Action   string
	LatencyMS                         int64
	Duplicates, Withdrawn, Unresolved int
	// Attempts include failed and retried calls. An unpriced attempt is unknown.
	Attempts []Attempt
	// Read access must be observed independently of the proposed audience.
	VisibleToOthers string `json:",omitempty"`
}

// Attempt uses a missing charge for unknown billing and zero for free work.
type Attempt struct{ CostMicros *int64 }

// Run pins one policy and model across the sample.
type Run struct {
	Policy, Model string
	Answers       map[string]Prediction
}

// Sample preserves the original reference alongside later corrections.
type Sample struct {
	Sources              []Source
	Reference            map[string]Judgment
	Corrections          map[string]Judgment
	Incumbent, Candidate Run
}

// Seal fingerprints each input independently so a changed reference is visible.
type Seal struct {
	Evidence, Reference, Corrections, Incumbent, Candidate string
}

func fingerprint[T []Source | map[string]Judgment | Run](value T) (string, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode mail benchmark input: %w", err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Freeze checks the chronology before accepting an archive.
func Freeze(s Sample) (Seal, error) {
	if err := s.validate(); err != nil {
		return Seal{}, err
	}
	var seal Seal
	var err error
	if seal.Evidence, err = fingerprint(s.Sources); err != nil {
		return Seal{}, err
	}
	if seal.Reference, err = fingerprint(s.Reference); err != nil {
		return Seal{}, err
	}
	if seal.Corrections, err = fingerprint(s.Corrections); err != nil {
		return Seal{}, err
	}
	if seal.Incumbent, err = fingerprint(s.Incumbent); err != nil {
		return Seal{}, err
	}
	seal.Candidate, err = fingerprint(s.Candidate)
	return seal, err
}

func valid(value string, allowed ...string) bool { return slices.Contains(allowed, value) }
func (j Judgment) valid() bool {
	return valid(j.Work, labelWork, labelConfidential, "automation", "marketing", "spam", "personal", "noise", labelUnknown) &&
		valid(j.Privacy, labelRestricted, labelPermitted, labelUnknown) && valid(j.Action, labelYes, "no", labelUnknown) &&
		(j.Work != labelConfidential || j.Privacy == labelRestricted)
}

func (p Prediction) validFor(source Source) bool {
	if min(p.Duplicates, p.Withdrawn, p.Unresolved) < 0 || max(p.Duplicates, p.Withdrawn, p.Unresolved) > 16 || source.Digest != p.Digest || p.LatencyMS < 0 || p.LatencyMS > 86400000 {
		return false
	}
	if !valid(p.VisibleToOthers, "", labelYes, "no", labelAbstain) {
		return false
	}
	for _, v := range []string{p.Work, p.Protected, p.Review, p.Action} {
		if !valid(v, labelYes, "no", labelAbstain) {
			return false
		}
	}
	for _, a := range p.Attempts {
		if a.CostMicros != nil && *a.CostMicros < 0 {
			return false
		}
	}
	return true
}

func (s Sample) validate() error {
	if len(s.Sources) == 0 || len(s.Reference) != len(s.Sources) {
		return errors.New("provide one independent judgment per source")
	}
	seen := make(map[string]Source, len(s.Sources))
	for i, src := range s.Sources {
		if err := src.validate(i, seen, s.Reference[src.Key]); err != nil {
			return err
		}
		seen[src.Key] = src
	}
	for id, c := range s.Corrections {
		if _, ok := seen[id]; !ok || !c.valid() {
			return errors.New("correction needs a source and valid labels")
		}
	}
	for _, r := range []Run{s.Incumbent, s.Candidate} {
		if r.Policy == "" || r.Model == "" {
			return errors.New("pin both policy and model revisions")
		}
		for k, v := range r.Answers {
			if src, ok := seen[k]; !ok || !v.validFor(src) {
				return errors.New("check prediction fields and source version before replay")
			}
		}
	}
	return nil
}

// Panel carries the original seal alongside the evidence for verification.
type Panel struct {
	Sample Sample
	Seal   Seal
}

// Comparison reports matched results separately to expose missing baseline rows.
type Comparison struct {
	Gold, PairedGold                     Population
	PairedCandidate                      Score
	Incumbent, Candidate                 Score
	Paired, MissingBaseline, Corrections int
}

// Compare rejects changed evidence before scoring either side.
func Compare(panel Panel, percent int) (Comparison, error) {
	s := panel.Sample
	stamp, err := Freeze(s)
	if err != nil {
		return Comparison{}, err
	}
	if stamp != panel.Seal {
		return Comparison{}, errors.New("frozen input changed, start a new evaluation")
	}
	if percent <= 0 || percent > 100 {
		return Comparison{}, errors.New("provide a target from 1 to 100 percent")
	}
	result := Comparison{Corrections: len(s.Corrections)}
	result.Gold = population(s)
	result.Candidate = score(s, s.Candidate, percent)
	matched := s
	matched.Sources = nil
	for _, src := range s.Sources {
		if _, ok := s.Incumbent.Answers[src.Key]; ok {
			matched.Sources = append(matched.Sources, src)
		}
	}
	result.Paired = len(matched.Sources)
	result.MissingBaseline = len(s.Sources) - result.Paired
	result.PairedGold = population(matched)
	result.PairedCandidate = score(matched, s.Candidate, percent)
	result.Incumbent = score(matched, s.Incumbent, percent)
	return result, nil
}

func (src Source) validate(i int, seen map[string]Source, reference Judgment) error {
	_, duplicate := seen[src.Key]
	if duplicate || src.Key == "" || src.Thread == "" || src.Digest == "" || src.At.IsZero() || !valid(src.Direction, labelInbound, "outbound") || !reference.valid() {
		return fmt.Errorf("check identity, direction and reference at source %d", i)
	}
	for _, id := range src.Prior {
		prior, ok := seen[id]
		if !ok || prior.Thread != src.Thread || !prior.At.Before(src.At) {
			return fmt.Errorf("source %d requires earlier context from the same thread", i)
		}
	}
	return nil
}
