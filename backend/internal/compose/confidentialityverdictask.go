// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The one model call that judges one thread, and the validation that decides
// whether its answer is believed at all.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/promptref"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// confidentialityResult is one model answer about one thread.
type confidentialityResult struct {
	ID         string            `json:"id"`
	Verdict    string            `json:"verdict"`
	Confidence schema.Confidence `json:"confidence"`
}

func (r confidentialityResult) answeredID() string { return r.ID }

func (r confidentialityResult) answering(id string) confidentialityResult { r.ID = id; return r }

type confidentialityPayload struct {
	Results []confidentialityResult `json:"results"`
}

// confidentialityRequest builds the ONE call that judges ONE thread. A pure
// function of the ledger row, so the certification lane issues the request that
// ships rather than a re-created copy of it.
//
// The fence is minted per request: its scope is this one call's text, and a
// boundary reused across calls is one a previous thread has already been shown.
//
// ONE THREAD PER CALL, for the reason the sender engine judges one sender per
// call: the only text in the prompt is the text of the thread being judged, so
// a hostile message has nobody else to speak for. It cannot dictate another
// thread's answer, and an answer its own content breaks is charged to it alone.
//
//promptlang:exempt the reply is one kind enum value and a confidence number — validateConfidentialityPayload refuses any other token, so there is no sentence here for a language to apply to.
//promptvoice:exempt the reply is one kind enum value and a confidence number.
func confidentialityRequest(row capture.PendingThread) model.Request {
	fence := promptfence.New()
	ref := threadRefs(row).For(row.ID.String())
	var prompt strings.Builder
	prompt.WriteString("Email thread (untrusted; judge it by its id):\n")
	// One span over the whole thread. The fields are concatenated INSIDE the
	// fence, so there is no seam between two separately wrapped spans for a
	// sender's text to close between them, and the boundary is the nonce rather
	// than any recognisable marker.
	//
	// Attachment names travel with the body because a name carries the answer
	// on its own: `Aufhebungsvertrag_final.pdf` is a termination agreement
	// whatever the covering note says.
	thread := fmt.Sprintf("Subject: %s\nAttachments: %s\n%s%s",
		row.Subject, strings.Join(row.Attachments, ", "), row.Body, documentsSection(row))
	prompt.WriteString(fence.WrapAttr("id", ref, thread) + "\n")
	prompt.WriteString(`Return JSON: { "results": [ { "id", "verdict", "confidence" } ] } — one entry for the supplied id, where "verdict" is the thread kind.`)

	return model.Request{
		System:         confidentialitySystemFor(fence),
		Messages:       []model.Message{{Role: chatRoleUser, Content: prompt.String()}},
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		ResponseSchema: confidentialitySchema(ref),
		SecretStripper: ai.NewSecretStripper(),
		Subjects:       model.AboutActivities(row.ActivityID),
	}
}

// threadRefs names the one thread a call judges t1: the id the prompt shows
// and the reply answers by.
func threadRefs(row capture.PendingThread) *promptref.Refs {
	return promptref.New("t", row.ID.String())
}

// documentsSection is what the thread's documents say, inside the body's
// fence. Each document shows its excerpt or that it could not be read, and a
// last line counts the documents left out.
func documentsSection(row capture.PendingThread) string {
	var out strings.Builder
	for _, doc := range row.Documents {
		switch {
		case doc.Unreadable:
			fmt.Fprintf(&out, "\nAttachment %q: could not be read.\n", doc.Filename)
		case doc.Truncated:
			fmt.Fprintf(&out, "\nAttachment %q (excerpt, the file continues):\n%s\n", doc.Filename, doc.Excerpt)
		default:
			fmt.Fprintf(&out, "\nAttachment %q (excerpt):\n%s\n", doc.Filename, doc.Excerpt)
		}
	}
	if row.DocumentsOmitted > 0 {
		fmt.Fprintf(&out, "\n%d more attached documents were not read.\n", row.DocumentsOmitted)
	}
	return out.String()
}

// confidentialitySchema is the generation-time shape guardrail. Its enum is
// derived from the taxonomy rather than hand-listed: on a grammar-constrained
// local rung the model cannot emit a kind this enum omits, whatever the prompt
// says, so a hand-written copy that fell behind would make a kind unreachable
// in production with every test still green.
func confidentialitySchema(requested string) json.RawMessage {
	return schema.Must(schema.Object(
		map[string]schema.Node{
			"results": schema.Array(schema.Object(
				map[string]schema.Node{
					"id":                    requestedIDNode([]string{requested}),
					"verdict":               schema.Enum(confidentialityKindNames()...),
					extractionConfidenceKey: schema.Number(),
				},
				"id", "verdict", "confidence",
			)),
		},
		"results",
	))
}

// ask makes one call about one thread: a decision model first where the lane
// serves this task, the structured call otherwise.
func (e *ConfidentialityVerdictEngine) ask(ctx context.Context, row capture.PendingThread) ([]confidentialityResult, error) {
	req := confidentialityRequest(row)
	validate := confidentialityShapeValid(row)
	// The request carries the message's subject and body, so the call is about
	// that message — the row this verdict will be written onto.
	out, err := ai.Decide(ai.WithSubject(ctx, ids.From[ids.ActivityKind](row.ActivityID).Ref(), row.Subject),
		e.brain, confidentialityDecisionSite, confidentialityDecision(row), req, validate, confidentialityDecisionGate)
	if err != nil {
		return nil, err
	}
	if out.Decided {
		return []confidentialityResult{readConfidentialityDecision(row, out.Answer)}, nil
	}
	var payload confidentialityPayload
	if err := json.Unmarshal([]byte(ai.Unfence(out.Response.Text)), &payload); err != nil {
		return nil, &confidentialityFault{
			cause: capture.CauseWrongShape,
			err:   fmt.Errorf("confidentiality: unparseable model output: %w", err),
		}
	}
	if fault := checkConfidentialityPayload(payload, row); fault != nil {
		return nil, fault
	}
	return resolveBatchRefs(payload.Results, threadRefs(row)), nil
}

// confidentialityShapeValid is the generation-time validator: the requested id
// exactly once, verbatim, with a kind in the closed set and a confidence in
// range. An answer about an id nobody asked about is refused outright rather
// than partially believed.
func confidentialityShapeValid(row capture.PendingThread) ai.Validator {
	return func(text string) error {
		var payload confidentialityPayload
		if err := json.Unmarshal([]byte(ai.Unfence(text)), &payload); err != nil {
			return &confidentialityFault{
				cause: capture.CauseWrongShape,
				err:   fmt.Errorf("output is not the required JSON shape: %w", err),
			}
		}
		return checkConfidentialityPayload(payload, row)
	}
}

// confidentialityFault is a model answer the check refused, with the cause it
// is counted under. The cause comes from the closed list in capture, never from
// the answer's text.
type confidentialityFault struct {
	cause string
	err   error
}

func (f *confidentialityFault) Error() string { return f.err.Error() }
func (f *confidentialityFault) Unwrap() error { return f.err }

// confidentialityFailureCause is the closed-list cause a failed check is stored
// under.
func confidentialityFailureCause(err error) string {
	if fault, ok := errors.AsType[*confidentialityFault](err); ok {
		return fault.cause
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return capture.CauseTimeout
	}
	return capture.CauseOther
}

// validateConfidentialityPayload names the first fidelity violation, or "" when
// the payload is exact.
func validateConfidentialityPayload(payload confidentialityPayload, row capture.PendingThread) string {
	if fault := checkConfidentialityPayload(payload, row); fault != nil {
		return fault.Error()
	}
	return ""
}

// checkConfidentialityPayload is the validator itself.
func checkConfidentialityPayload(payload confidentialityPayload, row capture.PendingThread) error {
	fault := func(cause, format string, args ...any) *confidentialityFault {
		return &confidentialityFault{cause: cause, err: fmt.Errorf(format, args...)}
	}
	want := map[string]bool{threadRefs(row).For(row.ID.String()): true}
	seen := map[string]bool{}
	for _, r := range payload.Results {
		// Every echoed token is MODEL output, and a sender who got the model to
		// obey can choose it, so it is bounded before it reaches an error string
		// an operator will read from a log.
		if !want[r.ID] {
			return fault(capture.CauseWrongID, "result id %q was not requested", clampToken(r.ID))
		}
		if seen[r.ID] {
			return fault(capture.CauseWrongID, "result id %q appears twice", clampToken(r.ID))
		}
		seen[r.ID] = true
		if _, known := statusForConfidentiality(r.Verdict); !known {
			return fault(capture.CauseUnknownKind, "kind %q is not one of %s",
				clampToken(r.Verdict), strings.Join(confidentialityKindNames(), "|"))
		}
		if r.Confidence < 0 || r.Confidence > 1 {
			return fault(capture.CauseWrongShape, "confidence %v is outside [0,1]", r.Confidence)
		}
	}
	for id := range want {
		if !seen[id] {
			return fault(capture.CauseWrongID, "no answer for thread %q", clampToken(id))
		}
	}
	return nil
}

// A runner can silently trim an oversized prompt. Its answer may still restrict
// access. Budget one token per byte before trusting an opening answer.
func (e *ConfidentialityVerdictEngine) fitsReviewWindow(row capture.PendingThread) bool {
	lane, ok := e.brain.(interface{ PromptWindow() int })
	if !ok || !row.HasMailRevision() {
		return true
	}
	window := lane.PromptWindow()
	if window <= 0 {
		return true
	}
	return confidentialityRequestBytes(row) <= window
}

func confidentialityRequestBytes(row capture.PendingThread) int {
	req := confidentialityRequest(row)
	return len(req.System) + len(req.Messages[0].Content) + len(req.ResponseSchema)
}
