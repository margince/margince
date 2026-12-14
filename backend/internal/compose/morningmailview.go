// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/briefs"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type morningSelection struct {
	body   emailview.Content
	title  string
	target string
	action string
	zone   *time.Location
	// last is the reader's latest morning email the relay accepted.
	last      *briefs.SubmittedMail
	day       time.Time
	seen      map[string]bool
	shown     int
	partial   bool
	sectioned bool
	// included names every work item the body shows; team marks those a
	// colleague holds. The send reservation checks them (morningbasis.go).
	included []morningItem
	team     bool
	excluded map[ids.UUID]bool
}

func (w *briefGenerateWorker) morningMessage(ctx context.Context, now time.Time, words mailcopy.Copy, embedded bool) (emailview.Message, bool, error) {
	message, useful, _, err := w.morningMessageItems(ctx, now, words, embedded, nil)
	return message, useful, err
}

// morningMessageItems is morningMessage with the work items its body shows.
// Items whose ids are in excluded no longer qualify to be mailed and are left out.
func (w *briefGenerateWorker) morningMessageItems(ctx context.Context, now time.Time, words mailcopy.Copy, embedded bool, excluded map[ids.UUID]bool) (emailview.Message, bool, []morningItem, error) {
	service := newAttentionService(w.pool, NewApprovalsService(InstallationDB(w.pool)), func() time.Time { return now })
	home, err := service.HomeDeals(ctx)
	if err != nil {
		return emailview.Message{}, false, nil, err
	}
	settings, err := w.users.MyDelivery(ctx)
	if err != nil {
		return emailview.Message{}, false, nil, err
	}
	window, _, err := routineWindowFor(ctx, w.users, now, settings)
	if err != nil {
		return emailview.Message{}, false, nil, err
	}
	chosen := morningSelection{excluded: excluded, sectioned: !embedded, zone: window.Day.Location(), day: now.In(window.Day.Location()), seen: map[string]bool{}, partial: !homeSectionsLoaded(home.Sections)}
	chosen.title = briefs.MailSubject(briefs.BriefRun{LocalDay: chosen.day}, words)
	chosen.target = mailcopy.Destination(w.mail.PublicBaseURL, mailcopy.BriefMorningFragment)
	chosen.action = words.MorningOpenDay
	scope := settings.ScopeChoice()
	if scope != identity.RoutineTeam {
		if scope == identity.RoutineCombined && chosen.sectioned {
			chosen.body.Heading(words.MailPersonal)
		}
		previous, err := w.engine.LastMailedBefore(ctx, now)
		if err != nil {
			return emailview.Message{}, false, nil, err
		}
		submitted, found, err := w.engine.LastSubmittedBefore(ctx, now)
		if err != nil {
			return emailview.Message{}, false, nil, err
		}
		if found {
			chosen.last = submitted
		}
		chosen.appendHome(home, settings, w.mail.PublicBaseURL, words)
		changes := deals.NewStore(InstallationDB(w.pool), DealsInstallation())
		if err := chosen.appendMorningChanges(ctx, changes, morningChangesSince(previous, now), w.mail.PublicBaseURL, words); err != nil {
			return emailview.Message{}, false, nil, err
		}
	}
	if scope != identity.RoutinePersonal {
		if err := w.teamMorning(ctx, service, &chosen, settings, words); err != nil {
			chosen.partial = true
			if scope == identity.RoutineTeam {
				chosen.body.Heading(words.MailPersonal)
				chosen.append(morningWork(home, now, chosen.zone), 3, settings, w.mail.PublicBaseURL, words)
			}
			w.log.WarnContext(ctx, "team content unavailable; delivering personal content", "cause", err)
		}
	}
	if scope == identity.RoutineTeam && chosen.shown == 0 && !chosen.partial {
		return emailview.Message{}, false, nil, nil
	}
	message, useful := chosen.finish(home, now, settings, words)
	return message, useful, chosen.included, nil
}

func (s *morningSelection) finish(home crmcontracts.HomeDeals, now time.Time, settings identity.Delivery, words mailcopy.Copy) (emailview.Message, bool) {
	if s.partial {
		s.body.Paragraph(words.MailCoverage)
	}
	if s.shown == 0 && !s.partial {
		s.body.Paragraph(words.MorningQuiet)
		if next := nextPlannedReview(home.Deals, now); next != nil && settings.QuietDay != nil && *settings.QuietDay {
			s.body.Paragraph(fmt.Sprintf(words.MorningNextReview, words.Date(next.In(s.zone))))
		}
	}
	s.body.Action(s.action, s.target)
	return s.body.Message(s.title, string(words.Language), s.body.Preview(words.MorningPreview)), s.shown > 0
}

func (w *briefGenerateWorker) teamMorning(ctx context.Context, service *attention.Service, chosen *morningSelection, settings identity.Delivery, words mailcopy.Copy) error {
	original := chosen
	staged := *chosen
	staged.body.Blocks = append([]emailview.Block{}, chosen.body.Blocks...)
	staged.seen = maps.Clone(chosen.seen)
	staged.included = slices.Clone(chosen.included)
	staged.team = true
	chosen = &staged
	members, cut, err := w.users.DeliveryTeam(ctx, settings)
	if err != nil {
		return err
	}
	team, err := w.users.DeliveryTeamName(ctx, settings)
	if err != nil {
		return err
	}
	if chosen.sectioned && settings.ScopeChoice() != identity.RoutineTeam {
		chosen.body.Heading(words.MailTeam + " · " + mailcopy.OneLine(team))
	}
	allowed := make(map[ids.UUID]bool, len(members))
	for _, member := range members {
		if member.Invited {
			chosen.partial = true
			continue
		}
		allowed[member.UserID] = true
	}
	scope := string(crmcontracts.WorklistScopeTeam)
	if auth.TeamWeekReachOf(ctx) == auth.ReachesEveryTeam {
		scope = string(crmcontracts.WorklistScopeAll)
	}
	cursor := ""
	remaining := 3
	for page := 0; remaining > 0; page++ {
		if page == 5 {
			chosen.partial = true
			break
		}
		day, err := service.Worklist(ctx, scope, "", ids.Nil, 100, cursor)
		if err != nil {
			return err
		}
		chosen.partial = chosen.partial || len(day.SourcesUnavailable) > 0 || cut
		for _, item := range day.Queue {
			if item.Owner == nil || item.Owner.Id == nil || !allowed[ids.UUID(*item.Owner.Id)] {
				continue
			}
			remaining -= chosen.append([]crmcontracts.WorklistItem{item}, 1, settings, w.mail.PublicBaseURL, words)
			if remaining == 0 {
				break
			}
		}
		if day.NextCursor == nil {
			break
		}
		cursor = *day.NextCursor
	}

	target := mailcopy.Destination(w.mail.PublicBaseURL, mailcopy.TeamFragment(settings.TeamID.String(), ""))
	if settings.ScopeChoice() == identity.RoutineTeam {
		chosen.title = words.MailTeam + " · " + mailcopy.OneLine(team) + " · " + words.Date(chosen.day)
		chosen.action, chosen.target = words.MailTeamDay, target
	} else {
		chosen.body.Action(words.MailTeamDay, target)
	}

	*original = *chosen
	return nil
}

func (s *morningSelection) append(items []crmcontracts.WorklistItem, limit int, settings identity.Delivery, base string, words mailcopy.Copy) int {
	shown := 0
	for _, item := range items {
		if s.seen[item.Id] {
			continue
		}
		if id, err := ids.Parse(item.Id); err == nil && s.excluded[id] {
			continue
		}
		if settings.CombineRoutine != nil && *settings.CombineRoutine && string(item.Source) == "notice" {
			continue
		}
		row, ok := mailWorkItem(item, words, s.zone)
		if !ok {
			continue
		}
		s.body.Item(row)
		writeMailItemLink(&s.body, item, base, words)
		s.seen[item.Id] = true
		s.included = append(s.included, morningItem{source: string(item.Source), id: item.Id, team: s.team})
		shown++
		s.shown++
		if shown == limit {
			break
		}
	}
	return shown
}

// appendHome writes the deals Home lists as the email's body. It names the
// deals that owe a move, then the other work due today, then the one
// suggested call. It ends with a count of the rest.
func (s *morningSelection) appendHome(home crmcontracts.HomeDeals, settings identity.Delivery, base string, words mailcopy.Copy) {
	plan := planHomeMail(home.Deals)
	s.appendHomeObligations(plan.obligations, base, words)
	s.appendWork(morningWork(home, s.day, s.zone), len(plan.obligations) > 0, settings, base, words)
	s.appendHomeSuggestion(plan.suggestion, base, words)
	s.appendHomeRest(plan.rest, words)
	if home.Counts.SystemIssues > 0 {
		s.body.Paragraph(fmt.Sprintf(words.MorningSystemIssues, home.Counts.SystemIssues))
		s.shown++
	}
}

// appendWork adds up to three work items. After a deals block they get a
// heading of their own, and a heading that ends up over nothing is taken back.
func (s *morningSelection) appendWork(items []crmcontracts.WorklistItem, headed bool, settings identity.Delivery, base string, words mailcopy.Copy) {
	kept := len(s.body.Blocks)
	if headed {
		s.body.Heading(words.MorningTop)
	}
	if s.append(items, 3, settings, base, words) == 0 {
		s.body.Blocks = s.body.Blocks[:kept]
	}
}

// morningWork is the other work Home lists that is due today, then today's
// meetings.
func morningWork(home crmcontracts.HomeDeals, now time.Time, zone *time.Location) []crmcontracts.WorklistItem {
	var items []crmcontracts.WorklistItem
	for _, item := range home.OtherWork {
		if item.DueAt == nil || !deadline.DayPassed(now, *item.DueAt, zone) {
			items = append(items, item)
		}
	}
	return append(items, home.Meetings...)
}

// homeSectionsLoaded says every source of Home's read answered.
func homeSectionsLoaded(sections crmcontracts.HomeDealsSections) bool {
	for _, section := range []crmcontracts.HomeSectionState{sections.Deals, sections.OtherWork, sections.Meetings} {
		if section.State != crmcontracts.HomeSectionStateStateLoaded {
			return false
		}
	}
	return true
}
