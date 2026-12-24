// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// The model lane held to the rule the whole surface rests on: a band is only
// as good as the records behind it, and the completeness gate outranks the
// model's confidence.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type scriptedLane struct{ reply string }

func (l scriptedLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: l.reply}, nil
}

type failingLane struct{}

func (failingLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{}, errors.New("budget exhausted")
}

type proseLane struct{}

func (proseLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: "I'm afraid I can't do that."}, nil
}

func at() time.Time { return assessedAt }

// sevenOfSeven is a company complete enough for a band to be served, so a test
// about the MODEL is not silently answering a question about the floor.
func sevenOfSeven() Input {
	in := fourOfSeven()
	fresh := assessedAt.Add(-24 * time.Hour)
	in.ProfileFields = append(in.ProfileFields,
		machineField("buying_center", "Head of Operations", fresh),
		machineField("buying_intents", "Cutting peak demand charges", fresh))
	in.Facts = append(in.Facts, machineFact("technology", "SAP S/4HANA", fresh))
	return in
}

// citing renders a reply citing one of the input's own records.
func citing(band string, in Input) string {
	id := firstFieldRef
	return `{"band":"` + band + `","positive_factors":[
		{"text":"They sell load-shifting software.","nature":"fact",
		 "evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]}]}`
}

// Every model-side failure lands the reader on the floor rather than on an
// error page, and `generated_by` says which writer they are reading.
//
// The next step is asserted by CONTENT, not merely by being non-empty. The two
// causes need different sentences: an administrator told to configure a model
// they already configured goes and checks a binding that is correct.
func TestEveryModelFailureDegradesToTheFloorAndSaysSo(t *testing.T) {
	in := sevenOfSeven()
	for name, tc := range map[string]struct {
		lane       Completer
		wantStep   companiesapi.GrowthFitNextStep
		laneFailed bool
	}{
		"no lane configured":   {nil, companiesapi.GrowthFitNextStepConfigureModel, false},
		"lane over budget":     {failingLane{}, companiesapi.GrowthFitNextStepRetryLater, true},
		"lane answering prose": {proseLane{}, companiesapi.GrowthFitNextStepRetryLater, true},
		"lane citing nothing": {
			scriptedLane{reply: `{"band":"strong","positive_factors":[]}`}, companiesapi.GrowthFitNextStepRetryLater, true,
		},
		"lane naming no band": {
			scriptedLane{reply: `{"band":"excellent","positive_factors":[]}`}, companiesapi.GrowthFitNextStepRetryLater, true,
		},
		"lane abstaining itself": {scriptedLane{reply: citing("unknown", in)}, companiesapi.GrowthFitNextStepRetryLater, true},
		"lane citing a stranger": {
			scriptedLane{reply: strings.Replace(citing("strong", in), firstFieldRef, "p99", 1)},
			companiesapi.GrowthFitNextStepRetryLater, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, by, laneFailed := WriteGrowthFit(context.Background(), tc.lane, in, true, at, string(textlang.English))

			if by != commonapi.WrittenByDeterministic {
				t.Errorf("generated_by = %q, want deterministic — the model did not produce this", by)
			}
			if got.Band != companiesapi.GrowthFitBandUnknown {
				t.Errorf("band = %q, want unknown — the floor abstains", got.Band)
			}
			if got.NextStep != tc.wantStep {
				t.Errorf("next step = %q, want %q", got.NextStep, tc.wantStep)
			}
			if laneFailed != tc.laneFailed {
				t.Errorf("laneFailed = %v, want %v — the caller uses this to decide whether "+
					"this answer may overwrite a good cached one", laneFailed, tc.laneFailed)
			}
		})
	}
}

// The happy path: a grounded reply is served as the model's, with its claims.
func TestAGroundedReplyIsServedAsTheModelsWithItsClaims(t *testing.T) {
	in := sevenOfSeven()

	got, by, _ := WriteGrowthFit(context.Background(), scriptedLane{reply: citing("strong", in)}, in, true, at, string(textlang.English))

	if by != commonapi.WrittenByModel {
		t.Fatalf("generated_by = %q, want model", by)
	}
	if got.Band != companiesapi.GrowthFitBandStrong {
		t.Errorf("band = %q, want strong — seven of seven clears the floor", got.Band)
	}
	if len(got.Claims.PositiveFactors) != 1 {
		t.Fatalf("positive factors = %d, want the one grounded claim", len(got.Claims.PositiveFactors))
	}
}

// countingLane answers like scriptedLane and records how often it was asked.
type countingLane struct {
	reply string
	calls *int
}

func (l countingLane) Complete(context.Context, model.Request) (model.Response, error) {
	*l.calls++
	return model.Response{Text: l.reply}, nil
}

// The model proposes; the counting decides. Below the floor the counting
// abstains whatever band is proposed, so the model is not asked at all. A call
// there costs a full retry ladder and cannot change the answer. With no records
// the reply has nothing to cite, so every rung refuses it.
func TestBelowTheCompletenessFloorTheModelIsNotAsked(t *testing.T) {
	thin := Input{
		CompanyID: fourOfSeven().CompanyID,
		ProfileFields: []companiesapi.CompanyProfileField{
			machineField("offer_summary", "Load-shifting software", assessedAt.Add(-24*time.Hour)),
		},
	}
	cases := map[string]Input{
		"one record of seven": thin,
		"no records at all":   {CompanyID: thin.CompanyID},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			calls := 0
			lane := countingLane{reply: citing("strong", thin), calls: &calls}

			got, by, laneFailed := WriteGrowthFit(context.Background(), lane, in, true, at, string(textlang.English))

			if calls != 0 {
				t.Errorf("the model was asked %d times for a company the floor abstains on", calls)
			}
			if got.Band != companiesapi.GrowthFitBandUnknown || !got.Claims.empty() {
				t.Errorf("band = %q with claims, want a bare unknown", got.Band)
			}
			if by != commonapi.WrittenByDeterministic {
				t.Errorf("generated_by = %q, want deterministic — every word served here came from the counting", by)
			}
			// The abstention is the answer, not an outage, so it may be cached.
			if laneFailed {
				t.Error("an abstention the floor decided reported a failed lane, so it is never cached")
			}
			if got.NextStep != companiesapi.GrowthFitNextStepGatherInputs {
				t.Errorf("next step = %q, want the gap to close", got.NextStep)
			}
		})
	}
}

// The DOSS-AC-13 cap applies to the MODEL's band too. Without this, wiring a
// lane would quietly lift a ceiling the deterministic path respects.
func TestTheCapAppliesToTheModelsBandAsWell(t *testing.T) {
	in := sevenOfSeven()

	got, _, _ := WriteGrowthFit(context.Background(), scriptedLane{reply: citing("strong", in)}, in, false, at, string(textlang.English))

	if got.Band != companiesapi.GrowthFitBandModerate {
		t.Errorf("band = %q, want moderate — our own offering is unconfirmed", got.Band)
	}
	if got.CappedReason == "" {
		t.Error("the model's band was lowered and the surface does not say why")
	}
}

func TestTheCapSaysWhyInTheReadersLanguage(t *testing.T) {
	in := sevenOfSeven()

	got, _, _ := WriteGrowthFit(context.Background(), scriptedLane{reply: citing("strong", in)}, in, false, at, string(textlang.German))

	if got.CappedReason != unconfirmedOfferingCap.De {
		t.Errorf("capped reason = %q, want the German %q", got.CappedReason, unconfirmedOfferingCap.De)
	}
}

// DOSS-AC-6: our own offering reaches the model as context and must never come
// back as evidence about them. The known set holds target-side records only, so
// a claim citing anything else has nowhere to land.
func TestAClaimCitingSomethingOutsideTheCompanyIsDropped(t *testing.T) {
	in := sevenOfSeven()
	// A well-formed uuid that names no record of this company — which is what a
	// citation of our own profile would look like on the wire.
	const stranger = "00000000-0000-7000-8000-000000000000"
	reply := `{"band":"strong","positive_factors":[
		{"text":"They match who we sell to.","nature":"assessment",
		 "evidence":[{"entity_type":"profile_field","entity_id":"` + stranger + `"}]}]}`

	_, _, err := ParseGrowthFit(reply, in)

	if err == nil {
		t.Fatal("a reply whose only claim cited a record outside the company was accepted")
	}
}

// Each bucket admits only the natures it can honestly hold. Without this a
// model can present advice as an established fact about the company, which is
// the distinction the whole nature vocabulary exists to keep.
func TestARecommendationCannotPoseAsAFactorAndAFactCannotPoseAsTheAngle(t *testing.T) {
	in := sevenOfSeven()
	id := firstFieldRef
	cite := `"evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]`
	reply := `{"band":"strong",
		"positive_factors":[
			{"text":"They sell load-shifting software.","nature":"fact",` + cite + `},
			{"text":"Call their head of operations this week.","nature":"recommendation",` + cite + `}],
		"recommended_angle":
			{"text":"They run SAP.","nature":"fact",` + cite + `}}`

	_, kept, err := ParseGrowthFit(reply, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if len(kept.PositiveFactors) != 1 {
		t.Errorf("positive factors = %d, want 1 — a recommendation is not a factor",
			len(kept.PositiveFactors))
	}
	if kept.PositiveFactors[0].Nature != natureFact {
		t.Errorf("kept nature = %q, want the fact", kept.PositiveFactors[0].Nature)
	}
	if kept.RecommendedAngle != nil {
		t.Error("a fact was accepted as the recommended angle, which is advice and must say so")
	}
}

// An ASSESSMENT is the nature the prompt asks for on every judgment drawn from
// reading their facts against our offering, so a factor list that refused it
// would empty most of a growth fit and degrade the whole call to the floor.
func TestAnAssessmentSurvivesAsAFactor(t *testing.T) {
	in := sevenOfSeven()
	id := firstFieldRef
	reply := `{"band":"strong","positive_factors":[
			{"text":"Their stack matches who we sell to.","nature":"assessment",
			 "evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]}]}`

	_, kept, err := ParseGrowthFit(reply, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if len(kept.PositiveFactors) != 1 {
		t.Fatalf("positive factors = %d, want the labelled assessment kept",
			len(kept.PositiveFactors))
	}
	if kept.PositiveFactors[0].Nature != string(commonapi.CompanyBriefSentenceNatureAssessment) {
		t.Errorf("nature = %q, want assessment", kept.PositiveFactors[0].Nature)
	}
}

// An unlabelled sentence is read as a fact — the strictest reading, because
// `fact` is the one nature that promises the reader a record says so. It must
// therefore be refused where only advice belongs, not promoted to fit.
func TestAnUnlabelledSentenceIsNotPromotedIntoTheRecommendedAngle(t *testing.T) {
	in := sevenOfSeven()
	id := firstFieldRef
	reply := `{"band":"strong","positive_factors":[
			{"text":"They sell load-shifting software.","nature":"fact",
			 "evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]}],
		"recommended_angle":
			{"text":"Lead with the audit story.",
			 "evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]}}`

	_, kept, err := ParseGrowthFit(reply, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if kept.RecommendedAngle != nil {
		t.Error("an unlabelled sentence became the recommended angle; unlabelled means fact")
	}
}

func TestAnAngleWrittenAsTheWritersOwnIsDroppedAndTheRestOfTheReplyKept(t *testing.T) {
	in := sevenOfSeven()
	id := firstFieldRef
	cite := `"evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]`
	for _, c := range []struct {
		angle string
		kept  bool
	}{
		{"I'd lead with their plant managers.", false},
		{"Ich würde mit ihren Werksleitern beginnen.", false},
		{"Lead with their plant managers.", true},
		{"We should lead with their plant managers.", true},
	} {
		t.Run(c.angle, func(t *testing.T) {
			reply := `{"band":"strong",
				"positive_factors":[{"text":"They sell load-shifting software.","nature":"fact",` + cite + `}],
				"recommended_angle":{"text":"` + c.angle + `","nature":"recommendation",` + cite + `}}`

			_, kept, err := ParseGrowthFit(reply, in)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			if len(kept.PositiveFactors) != 1 {
				t.Errorf("positive factors = %d, want the grounded factor kept beside the angle", len(kept.PositiveFactors))
			}
			if got := kept.RecommendedAngle != nil; got != c.kept {
				t.Errorf("angle kept = %v, want %v", got, c.kept)
			}
		})
	}
}

func TestAReplyWhoseOnlyClaimIsAnAngleWrittenAsTheWritersOwnSaysSo(t *testing.T) {
	in := sevenOfSeven()
	id := firstFieldRef
	reply := `{"band":"strong","recommended_angle":{"text":"I'd lead with their plant managers.",` +
		`"nature":"recommendation","evidence":[{"entity_type":"profile_field","entity_id":"` + id + `"}]}}`

	_, _, err := ParseGrowthFit(reply, in)

	if err == nil || !strings.Contains(err.Error(), "spoke as the writer") {
		t.Errorf("err = %v, want the angle named as speaking for the writer, not the reply as citing nothing", err)
	}
}
