// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// Lead advice written after a tool read of a mail depends on that mail. A later
// review that reuses the advice must not show it once the mail is out of sight.
func TestReusedLeadAdviceStaysHiddenOnceTheMailItReadIsNarrowed(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	lead, mail := ids.NewV7(), ids.NewV7()
	leadFact := Fact{ID: "lead:" + lead.String(), Kind: leadKind, Record: lead.String(), Summary: "Casey Lane (manual) status new; first reply pending false"}
	mailFact := Fact{
		ID: "sent:" + mail.String(), Kind: sentKind, Owner: "me", Record: mail.String(), Summary: "sent by me to Casey; no reply visible: Rollout",
		Entries: []Entry{{Record: mail.String(), Head: "sent", Text: "Attached is the quote for the rollout."}},
	}

	first := Input{
		Reader: "rep", Day: start.Format(time.DateOnly), Revision: "1", Facts: []Fact{leadFact, mailFact},
		Subjects: &model.Subjects{Leads: []ids.UUID{lead}, Activities: []ids.UUID{mail}},
	}
	run1, err := Prepare(first, start)
	if err != nil {
		t.Fatal(err)
	}
	if err := run1.Include("activity", mail.String()); err != nil {
		t.Fatal(err)
	}
	run1.Observation(json.RawMessage(fmt.Sprintf(`{"record_type":"activity","id":%q}`, mail)), json.RawMessage(`{"body":"Casey needs 40 seats by June 19."}`))
	if len(run1.Reads) != 1 {
		t.Fatalf("the tool read of the mail left no proof: %+v", run1.Reads)
	}
	leadRef, mailRef := factLabel(t, run1, leadKind), factLabel(t, run1, sentKind)
	written, err := run1.Accept(json.RawMessage(fmt.Sprintf(`{"first":%q,"decisions":[
		{"id":%q,"action":"check","why":"Confirm the 40 seats Casey needs by June 19.","review":"","lead_intent":"prospect"},
		{"id":%q,"action":"routine","why":"Wait for the reply.","review":""}]}`, leadRef, leadRef, mailRef)))
	if err != nil {
		t.Fatal(err)
	}
	written.UsedTools, written.Reads = true, run1.Reads

	second := Input{
		Reader: "rep", Day: first.Day, Revision: "2", Facts: []Fact{leadFact},
		Subjects: &model.Subjects{Leads: []ids.UUID{lead}}, Prior: &written,
	}
	for _, proofs := range [][]ReadProof{nil, {run1.Reads[0], run1.Reads[0]}} {
		prior := written
		prior.Reads = proofs
		next := second
		next.Prior = &prior
		fresh, err := Prepare(next, start.Add(time.Hour))
		if err != nil || !fresh.NeedsModel() {
			t.Fatalf("carried forward a lead without room to prove every read: %v", err)
		}
	}
	unverified, err := Prepare(second, start.Add(time.Hour))
	if err != nil || !unverified.NeedsModel() {
		t.Fatalf("reused advice without verifying its mail: %v", err)
	}
	verified := second.VerifyLeadReads(t.Context(), start.Add(time.Hour), func(context.Context, time.Time, Input) func([]ReadProof) bool {
		return func(reads []ReadProof) bool { return len(reads) == 1 && reads[0] == run1.Reads[0] }
	})
	run2, err := Prepare(verified, start.Add(time.Hour))
	if err != nil || run2.NeedsModel() {
		t.Fatalf("the unchanged lead was not reused: %v", err)
	}
	reused, err := run2.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(reused.Decisions) != 1 || reused.Decisions[0].Why != "Confirm the 40 seats Casey needs by June 19." {
		t.Fatalf("lead advice not reused: %+v, %v", reused, err)
	}
	if !reused.ActivitySources[mail.String()] {
		t.Fatalf("the reused advice lost its source mail: %v", reused.ActivitySources)
	}

	// The mail is narrowed to its participants: no read proof of it verifies now.
	tomorrow := second
	tomorrow.Day = start.AddDate(0, 0, 1).Format(time.DateOnly)
	day2, err := Prepare(tomorrow, start.AddDate(0, 0, 1))
	if err != nil || !day2.NeedsModel() {
		t.Fatalf("reused a tool proof across a change of aliases: %v", err)
	}
	tomorrow.Facts = first.Facts
	next := start.AddDate(0, 0, 1)
	for _, visible := range []bool{false, true} {
		checked := tomorrow.VerifyLeadReads(t.Context(), next, func(_ context.Context, at time.Time, in Input) func([]ReadProof) bool {
			review, err := Prepare(in, at)
			if err != nil {
				t.Fatal(err)
			}
			return func(reads []ReadProof) bool {
				id, ok := review.Record(reads[0].Ref)
				if !ok || id != mail.String() {
					t.Fatal("verification lost the record behind the alias")
				}
				return visible
			}
		})
		follow, err := Prepare(checked, next)
		if err != nil || (len(follow.reused) == 1) != visible {
			t.Fatalf("lead reuse after tool verification %t: %v", visible, err)
		}
		if visible {
			result, err := follow.Accept(json.RawMessage(fmt.Sprintf(`{"first":"","decisions":[{"id":%q,"action":"routine","why":"Wait for the reply."}]}`, factLabel(t, follow, sentKind))))
			if err != nil || !result.UsedTools || len(result.Reads) != 1 || result.Reads[0] != run1.Reads[0] || !result.ActivitySources[mail.String()] {
				t.Fatalf("lost next-day read proof: %+v, %v", result, err)
			}
			checked.Prior = &result
			if checked.CanDisplay(next, func([]ReadProof) bool { return false }) {
				t.Fatal("showed withdrawn mail")
			}
		}
	}
	mailVisible := func([]ReadProof) bool { return false }
	restored := second
	restored.Prior = &reused
	if restored.CanDisplay(start.Add(2*time.Hour), mailVisible) {
		t.Errorf("reused lead advice from a narrowed mail can still display; it depends on %v, carries reads %v, used tools %t",
			reused.ActivitySources, reused.Reads, reused.UsedTools)
	}
	if restored.Unchanged(start.Add(2*time.Hour), mailVisible) {
		t.Error("reused lead advice from a narrowed mail is still returned as unchanged")
	}
}

func factLabel(t *testing.T, r *Review, kind string) string {
	t.Helper()
	var sent struct{ Facts []Fact }
	if err := json.Unmarshal([]byte(r.Evidence), &sent); err != nil {
		t.Fatal(err)
	}
	for _, f := range sent.Facts {
		if f.Kind == kind {
			return f.ID
		}
	}
	t.Fatalf("no %s fact in %s", kind, r.Evidence)
	return ""
}

func TestChangedReadReopensOnlyTheBatchesThatCouldHaveSeenIt(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	id := ids.NewV7()
	in := Input{Reader: "rep", Day: start.Format(time.DateOnly), Revision: "one", Facts: []Fact{
		{ID: "first", Kind: leadKind, Summary: "Vendor pitch"},
	}}
	first, err := Prepare(in, start)
	if err != nil {
		t.Fatal(err)
	}
	one, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"Vendor pitch."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior, in.Revision = &one, "two"
	in.Facts = append(in.Facts, Fact{ID: "second", Kind: leadKind, Record: id.String(), Summary: "Buyer inquiry"}, Fact{ID: "third", Kind: leadKind, Summary: "Partner inquiry"})
	second, err := Prepare(in, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	second.Observation(json.RawMessage(fmt.Sprintf(`{"record_type":"lead","id":%q}`, id)), json.RawMessage(`{"title":"Joint order"}`))
	two, err := second.Accept(json.RawMessage(`{"first":"f2","decisions":[{"id":"f2","action":"act","why":"Confirm joint order."},{"id":"f3","action":"check","why":"Check partner terms for joint order."}]}`))
	if err != nil || len(two.Reads) != 1 || len(two.Decisions) != 3 {
		t.Fatalf("mixed batches: %+v %v", two, err)
	}
	in.Prior, in.Revision = &two, "three"
	next := start.AddDate(0, 0, 1)
	in.Day = next.Format(time.DateOnly)
	in = in.VerifyLeadReads(t.Context(), next, func(context.Context, time.Time, Input) func([]ReadProof) bool {
		return func([]ReadProof) bool { return false }
	})
	third, err := Prepare(in, next)
	if err != nil {
		t.Fatal(err)
	}
	if len(third.reused) != 1 || third.reused[0] != one.Decisions[0] {
		t.Fatalf("unexpected surviving advice: %+v", third.reused)
	}
	three, err := third.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check buyer needs."},{"id":"f2","action":"check","why":"Check partner needs."}]}`))
	if err != nil || len(three.Decisions) != 3 || three.UsedTools || len(three.Reads) != 0 || !in.CanPublish(three) {
		t.Fatalf("fresh review: %+v %v", three, err)
	}
}

func TestRetiredAdviceReleasesBothReadSlotsWithoutDroppingIndependentWork(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	in := Input{Reader: "rep", Day: now.Format(time.DateOnly), Revision: "first", Facts: []Fact{{ID: "vendor", Kind: leadKind, Summary: "Supplier offers equipment."}}}
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	one, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"Vendor offer."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior, in.Revision = &one, "second"
	in.Facts = append(in.Facts, Fact{ID: "buyer", Kind: leadKind, Record: ids.NewV7().String(), Summary: "Please confirm."}, Fact{ID: "partner", Kind: leadKind, Record: ids.NewV7().String(), Summary: "Check the date."})
	second, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, fact := range in.Facts[1:] {
		second.Observation(json.RawMessage(fmt.Sprintf(`{"record_type":"lead","id":%q}`, fact.Record)), json.RawMessage(`{"title":"Joint order"}`))
	}
	two, err := second.Accept(json.RawMessage(`{"first":"f2","decisions":[{"id":"f2","action":"act","why":"Confirm order."},{"id":"f3","action":"check","why":"Check date."}]}`))
	if err != nil || len(two.Reads) != MaxReadProofs {
		t.Fatalf("mixed review: %+v %v", two, err)
	}
	verify := func(context.Context, time.Time, Input) func([]ReadProof) bool {
		return func(reads []ReadProof) bool { return len(reads) == MaxReadProofs }
	}
	missing := two
	missing.Reads = two.Reads[:1]
	if !in.CanPublish(two) || in.CanPublish(missing) {
		t.Fatal("a joint assessment requires both supporting reads")
	}
	in.Prior, in.Revision = &two, "third"
	narrowed := in.VerifyLeadReads(t.Context(), now, func(context.Context, time.Time, Input) func([]ReadProof) bool {
		return func(reads []ReadProof) bool { return len(reads) == 1 && reads[0] == two.Reads[0] }
	})
	retry, err := Prepare(narrowed, now)
	if err != nil || len(retry.reused) != 1 || retry.reused[0].ID != "vendor" {
		t.Fatal("one verified read cannot support a joint assessment")
	}
	in.Facts[1].Summary = "Please confirm the revised quote."
	partial, err := Prepare(in.VerifyLeadReads(t.Context(), now, verify), now)
	if err != nil || partial.CanReadRecord() {
		t.Fatalf("a surviving partner decision requires both proofs: %v", err)
	}
	in.Facts[2].Summary = "Our deadline changed."
	released, err := Prepare(in.VerifyLeadReads(t.Context(), now, verify), now)
	if err != nil || !released.CanReadRecord() {
		t.Fatalf("independent vendor advice blocked a buyer read: %v", err)
	}
	three, err := released.Accept(json.RawMessage(`{"first":"f2","decisions":[{"id":"f2","action":"act","why":"Confirm revised quote."},{"id":"f3","action":"check","why":"Check revised deadline."}]}`))
	if err != nil || !in.CanPublish(three) || len(three.Decisions) != 3 || three.Decisions[2] != one.Decisions[0] || three.UsedTools || len(three.Reads) != 0 {
		t.Fatalf("obsolete dependency or lost advice: %+v %v", three, err)
	}
}

func TestIndependentLeadBatchesSurviveAChangedReadInEitherBatch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	in := Input{Reader: "rep", Day: now.Format(time.DateOnly), Revision: "first"}
	for i := range 36 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%d", i), Record: ids.NewV7().String(), Kind: leadKind, Summary: "Buyer wants pricing."})
	}
	verify := func(changed string) Input {
		return in.VerifyLeadReads(t.Context(), now, func(context.Context, time.Time, Input) func([]ReadProof) bool {
			return func(reads []ReadProof) bool {
				for _, read := range reads {
					if read.Ref == changed {
						return false
					}
				}
				return true
			}
		})
	}
	run := func(input Input, want int, open bool) Result {
		t.Helper()
		review, err := Prepare(input, now)
		if err != nil {
			t.Fatal(err)
		}
		var body struct{ Facts []Fact }
		if err := json.Unmarshal([]byte(review.Evidence), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Facts) != want {
			t.Fatalf("sent %d leads, want %d", len(body.Facts), want)
		}
		if open {
			id, ok := review.Record(body.Facts[0].Record)
			if !ok {
				t.Fatal("lead not offered")
			}
			review.Observation(json.RawMessage(fmt.Sprintf(`{"record_type":"lead","id":%q}`, id)), json.RawMessage(`{"title":"Buyer inquiry"}`))
		}
		var rows []Decision
		for _, fact := range body.Facts {
			rows = append(rows, Decision{ID: fact.ID, Action: checkFirst, Why: "Confirm pricing."})
		}
		answer, err := json.Marshal(map[string]any{"first": rows[0].ID, "decisions": rows})
		if err != nil {
			t.Fatal(err)
		}
		result, err := review.Accept(answer)
		if err != nil || !input.CanPublish(result) {
			t.Fatalf("unpublishable batch of %d leads: %v", want, err)
		}
		return result
	}
	first := run(in, 24, true)
	in.Prior, in.Revision = &first, "second"
	second := run(verify(""), 12, true)
	if len(second.Reads) != 2 || len(second.Decisions) != 36 {
		t.Fatal("missing advice or proof")
	}
	for _, remaining := range [][]ReadProof{nil, second.Reads[:1], second.Reads[1:]} {
		missing := second
		missing.Reads = remaining
		if in.CanPublish(missing) {
			t.Fatal("a different batch cannot prove the missing read")
		}
	}
	in.Prior, in.Revision = &second, "third"
	for i, want := range []int{24, 12} {
		revised := run(verify(second.Reads[i].Ref), want, false)
		if len(revised.Reads) != 1 || revised.Reads[0] != second.Reads[1-i] || len(revised.Decisions) != 36 {
			t.Fatal("lost independent advice or kept a changed read")
		}
	}
}
