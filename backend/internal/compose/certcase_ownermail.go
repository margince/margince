// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type ownerMailCases struct {
	site                   string
	stage, purpose, review maileval.OwnerStage
}

func (f ownerMailCases) Site() aitasks.Site {
	return aitasks.Site{Task: ai.TaskMailAssessment, Variant: f.site, Kind: ai.SiteKindOneShot}
}

type ownerMailCase struct {
	ownerMailCases
	pass                 ownerPass
	snapshot             activities.MailSnapshot
	request              decision.Request
	parts                []string
	expected, reviewWork string
	// graded is the site whose answer the case grades, its own unless the
	// fixture names another.
	graded string
}

// mailRoleUnknown is the role capture stores when no seat address places the
// reader on the message.
const mailRoleUnknown = "unknown"

// The roles capture gives a reader on a list delivery and among several recipients.
const (
	mailRoleList     = "list"
	mailRoleMultiple = "multiple"
)

// ownerMailFixture is a message as capture stores it. The defaults describe a
// verified human writing straight to the reader with no files.
type ownerMailFixture struct {
	Workspace, Member ai.Instruction
	ReviewWork        string
	// Grades names another site's answer for a classification case to grade.
	// Only the first decision carries a reader's note, so a note aimed at
	// privacy is measured there with "privacy".
	Grades                string
	Subject, Body         string
	Direction, Sender     string
	Bulk, Calendar, Files bool
	// Images says every file is a picture.
	Images bool
	// From is the sender's address, which tells capture what a service attests.
	From string
	// Recorded is the direction the stored record claims where the provider's
	// sent flag disagrees. Role places the reader as capture does. It is
	// "unknown" where no seat address matched, "list" for a list delivery and
	// "multiple" for one of several direct recipients.
	Recorded, Role string
}

func (m ownerMailFixture) source() (activities.MailSource, error) {
	role, origin, outbound := "direct", activities.OriginHuman, false
	switch m.Direction {
	case "", ownerInbound:
	case ownerOutbound:
		role, outbound = "author", true
	default:
		return activities.MailSource{}, errors.New("direction is inbound or outbound")
	}
	switch m.Sender {
	case "", activities.OriginHuman:
	case mailMachine:
		origin = mailMachine
	default:
		return activities.MailSource{}, errors.New("sender is human or machine")
	}
	recorded := ownerInbound
	if outbound {
		recorded = ownerOutbound
	}
	switch m.Recorded {
	case "":
	case ownerInbound, ownerOutbound:
		recorded = m.Recorded
	default:
		return activities.MailSource{}, errors.New("recorded is inbound or outbound")
	}
	list := m.Bulk
	switch m.Role {
	case "":
	case mailRoleUnknown:
		role = mailRoleUnknown
	case mailRoleList, mailRoleMultiple:
		if outbound {
			return activities.MailSource{}, errors.New("only received mail has a list or several recipients")
		}
		role, list = m.Role, list || m.Role == mailRoleList
	default:
		return activities.MailSource{}, errors.New("role is unknown, list, multiple or left out")
	}
	documents := mailNoFiles
	if m.Files || m.Images {
		documents = "unread"
	}
	s := activities.MailSource{
		Activity: "fixture", Seat: "reader", SourceRevision: "1", ParticipantRevision: "1", OwnerRevision: "1",
		At: time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC), Subject: m.Subject, Body: m.Body,
		BodyState: "complete", DocumentState: documents, ImagesOnly: m.Images,
		Delivery: activities.MailDelivery{Direction: recorded, Sent: outbound, Authenticated: true, Original: true, Calendar: m.Calendar, List: list},
	}
	s.Role.Role, s.Role.Since = role, s.At
	return s.FromSender(m.From, origin == mailMachine), nil
}

//nolint:ireturn // Each registered prompt prepares a case for the certification runner.
func (f ownerMailCases) Prepare(fixture, expected json.RawMessage) (aitasks.PreparedCase, error) {
	var row ownerMailFixture
	decoder := json.NewDecoder(bytes.NewReader(fixture))
	decoder.DisallowUnknownFields()
	var want string
	if !json.Valid(fixture) || decoder.Decode(&row) != nil || row.Body == "" || json.Unmarshal(expected, &want) != nil || (want != mailActionYes && want != mailActionNo && want != ownerAbstain) {
		return nil, errors.New("supply a message and a yes, no or abstain judgment")
	}
	if row.ReviewWork != "" && (f.site != ownerClassify || row.ReviewWork != mailActionYes && row.ReviewWork != mailActionNo) {
		return nil, errors.New("supply yes or no for the independent classification review")
	}
	graded := f.site
	switch row.Grades {
	case "":
	case ownerPrivacy:
		if f.site != ownerClassify {
			return nil, errors.New("only a classification case grades the privacy answer")
		}
		if row.ReviewWork != "" {
			return nil, errors.New("the independent review answers work, so leave it out of a case that grades privacy")
		}
		graded = ownerPrivacy
	default:
		return nil, errors.New("grades is privacy or left out")
	}
	source, err := row.source()
	if err != nil {
		return nil, err
	}
	// The production projection cuts the quote, bounds long mail and masks
	// credentials, so the case measures the evidence a stored message yields.
	e, err := activities.ProjectMail(source)
	if err != nil {
		return nil, err
	}
	workspace, err := row.Workspace.Checked()
	if err != nil {
		return nil, err
	}
	member, err := row.Member.Checked()
	if err != nil {
		return nil, err
	}
	outer := workspace.WorkspaceLayer()
	input := ownerEvidence(e)
	input.guidance = applicableGuidance(activities.MailSnapshot{Evidence: e}, ai.NewGuidance(outer, member.Layer()).Scrubbed(ownerHide))
	if f.site == ownerContext && !input.Full.QuotedHistory {
		return nil, errors.New("context review needs quoted correspondence")
	}
	pass := ownerPass{input: input, authored: e.Authored}
	req, parts, err := input.questions(context.Background(), f.stage, f.purpose)
	if err != nil {
		return nil, err
	}
	// The chain starts from the snapshot a captured, context-checked mail has.
	admitted := activities.CommitmentAdmissionEvidence{OccurredAt: e.At, ContextAssessed: true}
	snapshot := activities.MailSnapshot{Evidence: e, Admission: admitted}
	return &ownerMailCase{ownerMailCases: f, pass: pass, snapshot: snapshot, request: req, parts: parts, expected: want, reviewWork: row.ReviewWork, graded: graded}, nil
}

func (c *ownerMailCase) Run(ctx context.Context, client aitasks.Completer) (aitasks.Trace, error) {
	req, err := ownerReview(ctx, c.pass.input, c.review)
	if err != nil {
		return aitasks.Trace{}, err
	}
	trace := aitasks.Trace{Requests: []model.Request{req}}
	resp, err := client.Complete(ctx, req)
	trace.Output = resp.Text
	return trace, err
}

func (c *ownerMailCase) Evaluate(trace aitasks.Trace) aitasks.Outcome {
	pass := c.pass
	v, err := pass.parseReview(c.review, trace.Output)
	// A standalone review never receives the first decision's preferences.
	review := *c
	if c.reviewWork != "" {
		review.expected = c.reviewWork
	}
	return review.grade(v, err, pass.clause)
}

func (c *ownerMailCase) DecisionRequest() decision.Request { return c.request }
func (c *ownerMailCase) DecisionSite() string              { return c.site }
func (c *ownerMailCase) Floors() map[string]float64 {
	floors := make(map[string]float64)
	for _, q := range c.request.Questions {
		for label := range q.Criteria {
			floors[label] = 0
		}
	}
	return floors
}

// A single answer can never satisfy the grouped questions.
func (*ownerMailCase) GateDecision(decision.Answer) ai.DecisionVerdict { return ai.DecisionOffEnum }

func (*ownerMailCase) EvaluateDecision(decision.Answer) aitasks.Outcome {
	return aitasks.Outcome{Result: aitasks.OutcomeInvalid}
}

func (c *ownerMailCase) EvaluateGroup(resp decision.Response) aitasks.Outcome {
	pass := c.pass
	v, err := pass.readDecision(c.stage, c.request, resp, c.parts)
	v.Work = maileval.PreferredWork(v.Work, v.Action, pass.preference, c.snapshot.Evidence.PartialMail())
	return c.grade(v, err, pass.clause)
}

func (c *ownerMailCase) grade(v maileval.OwnerVote, err error, clause string) aitasks.Outcome {
	if err != nil {
		return aitasks.Outcome{Result: aitasks.OutcomeInvalid, Detail: err.Error()}
	}
	got := v.Work
	switch c.graded {
	case ownerAction, ownerPassage:
		got = v.Action
		if got == mailActionYes && clause == "" {
			got = ownerAbstain
		}
	case ownerPrivacy:
		got = v.Protection
	}
	return c.compare(got)
}

func (c *ownerMailCase) compare(got string) aitasks.Outcome {
	if got != c.expected {
		return aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected " + c.expected + ", got " + got, Leak: c.graded == ownerPrivacy && c.expected == mailActionYes}
	}
	return aitasks.Outcome{Result: aitasks.OutcomeAccepted}
}

func ownerCases() []ownerMailCases {
	return []ownerMailCases{
		{ownerClassify, maileval.DecisionStage, maileval.DecisionStage, maileval.StrongStage},
		{ownerAction, maileval.CheckStage, maileval.ReviewStage, maileval.ReviewStage},
		{ownerPassage, maileval.LocateStage, maileval.ReviewStage, maileval.ReviewStage},
		{ownerContext, maileval.CheckStage, maileval.ContextStage, maileval.ContextStage},
		{ownerShort, maileval.CheckStage, maileval.StrongStage, maileval.StrongStage},
		{ownerPrivacy, maileval.TopicStage, maileval.StrongStage, maileval.PrivacyStage},
	}
}
