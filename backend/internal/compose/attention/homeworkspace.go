// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The workspace part of Home's System issues. A reader with job_health read also
// sees the connections, booking pages and AI runs of colleagues and shared
// mailboxes, and the workspace's messaging accounts. The reader's own come from
// the Worklist, so each side names only what the other does not.

import (
	"context"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WorkspaceHealth reads what is wrong for everyone but the reader. Each read
// refuses a reader without job_health read.
type WorkspaceHealth interface {
	OthersCapture(ctx context.Context) ([]WorkspaceCapture, error)
	OthersBooking(ctx context.Context) ([]WorkspaceBooking, error)
	OthersAIWork(ctx context.Context, since time.Time, limit int) ([]WorkspaceAIRun, error)
}

// OwnMessagingHealth reads the messaging accounts the reader's own chat seats
// file through, with the cause System health counts each under.
type OwnMessagingHealth interface {
	OwnMessaging(ctx context.Context) ([]WorkspaceCapture, error)
}

// WorkspaceCapture is a connection of a colleague or a shared mailbox that needs care.
type WorkspaceCapture struct {
	ConnectionID ids.UUID
	// SeatID is set for a messaging account that files through a member's seat.
	SeatID *ids.UUID
	// LinkSeats are the member seats of the links a refused bot stands for.
	LinkSeats    []ids.UUID
	AccountLabel string
	Since        *time.Time
	// Messaging is set for a messaging account, which is fixed on its row.
	Messaging *briefapi.HomeSystemMessaging
}

// WorkspaceBooking is a colleague's paused booking page.
type WorkspaceBooking struct {
	PageID ids.UUID
	Title  string
}

// WorkspaceAIRun is a colleague's AI run that went wrong.
type WorkspaceAIRun struct {
	ID           ids.UUID
	SubjectLabel string
	OccurredAt   time.Time
}

// WithWorkspaceHealth binds the workspace reads of Home's System issues.
func (s *Service) WithWorkspaceHealth(w WorkspaceHealth) *Service {
	s.workspaceHealth = w
	return s
}

// WithOwnMessaging binds the read that names the accounts of the reader's own seats.
func (s *Service) WithOwnMessaging(o OwnMessagingHealth) *Service {
	s.ownMessaging = o
	return s
}

// ownMessagingIssues names the account behind each of the reader's own chat
// seat issues: its row, its label and its cause. An account two seats stand for
// is listed once. It returns the sources that did not answer.
func (s *Service) ownMessagingIssues(ctx context.Context, issues []briefapi.HomeSystemIssue) ([]briefapi.HomeSystemIssue, []string) {
	if s.ownMessaging == nil || !slices.ContainsFunc(issues, isOwnChatSeatIssue) {
		return issues, nil
	}
	var accounts []WorkspaceCapture
	if err := s.degradable(ctx, "home_system_own_messaging", laneBudget, func(ctx context.Context) error {
		var err error
		accounts, err = s.ownMessaging.OwnMessaging(ctx)
		return err
	}); err != nil {
		return issues, []string{string(briefapi.WorklistItemSourceCaptureHealth)}
	}
	named := map[ids.UUID]bool{}
	out := make([]briefapi.HomeSystemIssue, 0, len(issues))
	for _, issue := range issues {
		seat, err := ids.Parse(issue.Id)
		at := -1
		if err == nil && isOwnChatSeatIssue(issue) {
			at = slices.IndexFunc(accounts, func(c WorkspaceCapture) bool { return seenAsOwn(c, map[ids.UUID]bool{seat: true}) })
		}
		switch {
		case at < 0:
			out = append(out, issue)
		case !named[accounts[at].ConnectionID]:
			named[accounts[at].ConnectionID] = true
			out = append(out, namedByAccount(issue, accounts[at]))
		}
	}
	return out, nil
}

// isOwnChatSeatIssue holds for an issue of the reader's own chat seat, which
// systemIssueOf leaves without its account until ownMessagingIssues names it.
func isOwnChatSeatIssue(issue briefapi.HomeSystemIssue) bool {
	return issue.Kind == briefapi.HomeSystemIssueKindMessaging && issue.Messaging == nil
}

// namedByAccount is an own seat's issue told as its account's: the row Fix
// opens, the account's name and the cause System health counts it under.
func namedByAccount(issue briefapi.HomeSystemIssue, account WorkspaceCapture) briefapi.HomeSystemIssue {
	issue.Messaging = account.Messaging
	issue.Fix.RecordId = new(openapi_types.UUID(account.ConnectionID))
	if account.AccountLabel != "" {
		issue.Title = &account.AccountLabel
	}
	return issue
}

// workspaceIssues reads the three workspace sources, each as a lane the answer can
// lose. It returns what answered and the sources that did not. A messaging
// account whose seat is in ownSeats is left to the reader's own issue.
func (s *Service) workspaceIssues(ctx context.Context, asOf time.Time, ownSeats map[ids.UUID]bool) (issues []briefapi.HomeSystemIssue, failed []string) {
	if s.workspaceHealth == nil {
		return nil, []string{string(briefapi.WorklistItemSourceCaptureHealth), string(briefapi.WorklistItemSourceBookingHealth), string(briefapi.WorklistItemSourceAiWorkHealth)}
	}
	run := func(source briefapi.WorklistItemSource, read func(context.Context) error) {
		if err := s.degradable(ctx, "home_system_"+string(source), laneBudget, read); err != nil {
			failed = append(failed, string(source))
		}
	}
	run(briefapi.WorklistItemSourceCaptureHealth, func(ctx context.Context) error {
		found, err := s.workspaceHealth.OthersCapture(ctx)
		for _, c := range found {
			if seenAsOwn(c, ownSeats) {
				continue
			}
			issues = append(issues, captureIssue(c))
		}
		return err
	})
	run(briefapi.WorklistItemSourceBookingHealth, func(ctx context.Context) error {
		found, err := s.workspaceHealth.OthersBooking(ctx)
		for _, b := range found {
			issues = append(issues, workspaceIssue(b.PageID, briefapi.HomeSystemIssueKindBooking, b.Title, nil))
		}
		return err
	})
	run(briefapi.WorklistItemSourceAiWorkHealth, func(ctx context.Context) error {
		found, err := s.workspaceHealth.OthersAIWork(ctx, asOf.Add(-24*time.Hour), workspaceAIBound)
		for _, r := range found {
			at := r.OccurredAt
			issues = append(issues, workspaceIssue(r.ID, briefapi.HomeSystemIssueKindAiWork, r.SubjectLabel, &at))
		}
		return err
	})
	return issues, failed
}

// seenAsOwn says whether the reader already sees c as their own seat's issue.
func seenAsOwn(c WorkspaceCapture, ownSeats map[ids.UUID]bool) bool {
	if c.SeatID != nil && ownSeats[*c.SeatID] {
		return true
	}
	return slices.ContainsFunc(c.LinkSeats, func(seat ids.UUID) bool { return ownSeats[seat] })
}

// ownCaptureSeats are the connections the reader's own capture issues name. A
// chat seat's issue keeps the seat as its id, as its Fix opens the account.
func ownCaptureSeats(issues []briefapi.HomeSystemIssue) map[ids.UUID]bool {
	seats := map[ids.UUID]bool{}
	for _, issue := range issues {
		switch {
		case issue.Kind == briefapi.HomeSystemIssueKindCapture && issue.Fix.RecordId != nil:
			seats[ids.UUID(*issue.Fix.RecordId)] = true
		case issue.Kind == briefapi.HomeSystemIssueKindMessaging:
			if seat, err := ids.Parse(issue.Id); err == nil {
				seats[seat] = true
			}
		}
	}
	return seats
}

// workspaceIssue is a colleague's issue. It is fixed on the System health page,
// because the reader cannot open another seat's settings.
func workspaceIssue(id ids.UUID, kind briefapi.HomeSystemIssueKind, title string, at *time.Time) briefapi.HomeSystemIssue {
	issue := briefapi.HomeSystemIssue{
		Id: id.String(), Kind: kind, OccurredAt: at, Occurrences: 1,
		Fix: briefapi.HomeSystemFix{Screen: briefapi.HomeSystemFixScreenSystemHealth, RecordId: new(openapi_types.UUID(id))},
	}
	if title != "" {
		issue.Title = &title
	}
	return issue
}

// captureIssue is a colleague's mailbox issue, or a messaging account's, which
// opens that account's row under Messaging accounts.
func captureIssue(c WorkspaceCapture) briefapi.HomeSystemIssue {
	if c.Messaging == nil {
		return workspaceIssue(c.ConnectionID, briefapi.HomeSystemIssueKindCapture, c.AccountLabel, c.Since)
	}
	issue := workspaceIssue(c.ConnectionID, briefapi.HomeSystemIssueKindMessaging, c.AccountLabel, c.Since)
	issue.Messaging = c.Messaging
	issue.Fix.Screen = briefapi.HomeSystemFixScreenMessagingAccounts
	return issue
}

// isSystemSource says a source's rows are System issues.
func isSystemSource(source string) bool {
	switch briefapi.WorklistItemSource(source) {
	case briefapi.WorklistItemSourceCaptureHealth, briefapi.WorklistItemSourceBookingHealth,
		briefapi.WorklistItemSourceAiWorkHealth, briefapi.WorklistItemSourceAutomationRun:
		return true
	}
	return false
}

// failedSystemSources names the sources behind System issues that did not answer.
func failedSystemSources(day briefapi.Worklist, workspace []string) []string {
	var out []string
	for _, missing := range day.SourcesUnavailable {
		if isSystemSource(missing.Source) && missing.Reason == reasonFailed {
			out = append(out, missing.Source)
		}
	}
	return append(out, workspace...)
}

// workspaceAIBound caps the colleagues' AI runs the System tab lists.
const workspaceAIBound = 50

// reasonFailed is the reason of a source that was read and did not answer.
const reasonFailed = briefapi.WorklistSourceUnavailableReasonFailed
