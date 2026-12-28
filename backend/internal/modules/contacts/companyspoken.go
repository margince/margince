// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Which stored company a spoken or mistyped name means. Meeting notes come from
// speech-to-text, so "Kautron" can stand for the stored "KORTRON". The score is
// the duplicate check's name forms plus a sound-alike key. A search over the
// whole estate returns only companies the caller may read, and its answer is a
// suggestion for a colleague to confirm. A caller that holds a short, evidenced
// list of companies scores against that list with ScoreSpokenCompany.

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/namematch"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	// spokenCertainScore is the name score a sound-alike needs to be taken as
	// the same company without asking.
	spokenCertainScore = 0.75
	// spokenMinLetters is the shortest spoken name worth matching.
	spokenMinLetters = 4
	// spokenSearchLimit is how many readable companies one search returns.
	spokenSearchLimit = 3
)

// SpokenScore says how close a spoken name is to one stored company.
type SpokenScore struct {
	// Exact: equal once case, accents and punctuation are folded.
	Exact bool
	// SoundAlike: a word of the stored name sounds like the spoken one.
	SoundAlike bool
	Score      float64
}

// Certain says the spoken name is the stored company, with no question. A
// sound alone never is: the spelling must be close as well.
func (s SpokenScore) Certain() bool {
	return s.Exact || (s.SoundAlike && s.Score >= spokenCertainScore)
}

// Plausible says the stored company is worth asking a colleague about.
func (s SpokenScore) Plausible() bool {
	return s.Exact || s.SoundAlike || s.Score >= dedupeReviewThreshold
}

// SpecificSpokenName says a spoken name can identify a company: it has four
// letters and a word that is not the market's shared vocabulary.
func SpecificSpokenName(spoken string) bool {
	letters := 0
	for _, r := range spoken {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	if letters < spokenMinLetters {
		return false
	}
	for _, token := range strings.FieldsFunc(companyNameForMatching(spoken), nameWordSeparators) {
		if !companyNameStopwords[token] {
			return true
		}
	}
	return false
}

// ScoreSpokenCompany scores a spoken name against one company's names. It asks
// for no shared word first, because the spoken spelling may share none.
func ScoreSpokenCompany(spoken string, stored ...string) SpokenScore {
	var out SpokenScore
	spokenKey := strings.Join(distinctiveCompanyTokens(spoken), "")
	for _, name := range stored {
		if name == "" {
			continue
		}
		if companyNamesAreTheSame(spoken, name) {
			out.Exact, out.Score = true, 1
		}
		for _, candidate := range append(distinctiveCompanyTokens(name), strings.Join(distinctiveCompanyTokens(name), "")) {
			out.SoundAlike = out.SoundAlike || namematch.SoundAlike(spokenKey, candidate)
			out.Score = max(out.Score, namematch.JaroWinkler(spokenKey, candidate))
		}
		out.Score = max(out.Score, bestCompanyNamePairing(spoken, "", name, "").Confidence)
	}
	return out
}

// SpokenCompanyMatch is one readable company a spoken name may mean.
type SpokenCompanyMatch struct {
	CompanyID   ids.CompanyID
	DisplayName string
	SpokenScore
}

// SuggestSpokenCompanies searches the companies the caller may read for the
// ones a spoken name could be, best first. The caller's row scope is part of
// the query, so a hidden company is never returned and never fills the limit.
func SuggestSpokenCompanies(ctx context.Context, tx pgx.Tx, spoken string) ([]SpokenCompanyMatch, error) {
	if !SpecificSpokenName(spoken) {
		return nil, nil
	}
	if err := auth.Require(ctx, companyEntity, principal.ActionRead); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil, nil
		}
		return nil, err
	}
	rows, err := companyNameCandidates(ctx, tx, CompanyCandidate{DisplayName: spoken, ReadableByCaller: true})
	if err != nil {
		return nil, err
	}
	var out []SpokenCompanyMatch
	for _, row := range rows {
		if score := ScoreSpokenCompany(spoken, row.display, row.legal); score.Plausible() {
			out = append(out, SpokenCompanyMatch{CompanyID: row.id, DisplayName: row.display, SpokenScore: score})
		}
	}
	slices.SortFunc(out, func(a, b SpokenCompanyMatch) int {
		if a.Score != b.Score {
			return cmp.Compare(b.Score, a.Score)
		}
		return cmp.Compare(a.CompanyID.String(), b.CompanyID.String())
	})
	return out[:min(len(out), spokenSearchLimit)], nil
}

// callerScopeClause is the caller's row scope over company, when the candidate asks for it.
func callerScopeClause(ctx context.Context, args *[]any, c CompanyCandidate) (string, error) {
	if !c.ReadableByCaller {
		return "", nil
	}
	clause, err := auth.ScopeClauseFor(ctx, companyEntity, entityCompany, func(v any) int {
		*args = append(*args, v)
		return len(*args)
	})
	if err != nil || clause == "" {
		return "", err
	}
	return " AND (" + clause + ")", nil
}
