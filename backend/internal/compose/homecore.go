// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/pkg/extension"
)

type corePanel struct {
	spec extension.HomeDefinition
	read func(context.Context, *panelDay) ([]extension.HomeRow, error)
}

func (p corePanel) Definition() extension.HomeDefinition { return p.spec }

type dealsWidget struct{ corePanel }

func (dealsWidget) SettingsSchema() []extension.HomeSetting { return dealFields() }

type coreProcessor struct{ description HomeDescription }

func (p coreProcessor) Definition() extension.HomeDefinition { return p.description.Definition }
func (p coreProcessor) Activation() extension.HomeActivation { return p.description.Activation }
func (p coreProcessor) Diagnostics() []extension.HomeOutcome { return p.description.Outcomes }

type configurableProcessor struct{ coreProcessor }

func (p configurableProcessor) SettingsSchema() []extension.HomeSetting {
	return p.description.Settings
}

// The bare IDs are already stored in layouts, preferences and attempt records.
// Extension IDs always contain a dot.
func (d homeDirectory) registerCore() error {
	for _, section := range extension.HomeSections() {
		widget, err := panelFor(section)
		if err != nil {
			return err
		}
		if err := d.addCore(string(section), widget); err != nil {
			return err
		}
	}
	for _, desc := range coreProcessors() {
		job := coreProcessor{desc}
		var model extension.HomeComponent = job
		if len(desc.Settings) > 0 {
			model = configurableProcessor{job}
		}
		if err := d.addCore(desc.ID, model); err != nil {
			return err
		}
	}
	return d.checkCoreInputs()
}

// Shared mail labels can help a private check, but never grant access to mail.
func (d homeDirectory) checkCoreInputs() error {
	for id, entry := range d {
		if entry.unit != "" {
			continue
		}
		for _, in := range entry.spec.Inputs {
			source, found := d[in.From]
			if id != string(PrivateAssessment) || in.From != sharedLabels || !in.Optional || in.Fallback != "read_message" || !found || !slices.Contains(source.spec.Outputs, in.Port) {
				return fmt.Errorf("invalid input for core processor %q", id)
			}
		}
	}
	return nil
}

func (d homeDirectory) addCore(id string, model extension.HomeComponent) error {
	spec := model.Definition()
	if _, exists := d[id]; exists || id == "" || spec.Name != coreName(id) || spec.Name.Validate() != nil || spec.Version < 1 || spec.Object == "" {
		return fmt.Errorf("invalid or duplicate core Home component %q", id)
	}
	entry := homeEntry{model: model, spec: spec}
	_, known := jobs.SpecFor(spec.Binding.Name)
	if err := entry.validate(id, extension.Extension{}, known && spec.Binding.Kind == homeJobBinding); err != nil {
		return fmt.Errorf("core Home %s: %w", id, err)
	}
	d[id] = entry
	return nil
}

func coreName(id string) extension.Name { return extension.Name(strings.ReplaceAll(id, "_", "-")) }

//nolint:ireturn // Only panels with configurable fields implement HomeSettings.
func panelFor(section extension.HomeSection) (extension.HomeComponent, error) {
	name := coreName(string(section))
	p := corePanel{spec: extension.HomeDefinition{
		Name: name, Version: 1, Object: panelActivityObject, Scope: personalScope, Capabilities: []string{"content"},
		Outputs: []extension.HomePort{{Name: name, Unit: "row", Version: 1}},
	}}
	switch section {
	case extension.HomeSectionPipeline:
		p.spec.Object = panelDealObject
		p.spec.Capabilities = append(p.spec.Capabilities, "settings")
		p.read = readDealRows
		return dealsWidget{p}, nil
	case extension.HomeSectionLeads:
		p.spec.Object = panelLeadObject
		p.read = readLeadRows
	case extension.HomeSectionWin:
		p.spec.Object = panelDealObject
		p.read = readProgressRows
	case extension.HomeSectionMeetings, extension.HomeSectionOtherWork, extension.HomeSectionWorkQueue:
		p.read = func(ctx context.Context, day *panelDay) ([]extension.HomeRow, error) {
			return readWorkRows(ctx, day, section)
		}
	default:
		return nil, fmt.Errorf("home section %s needs a content provider", section)
	}
	return p, nil
}

func (p corePanel) Content(ctx context.Context, reader extension.HomeReader) ([]extension.HomeRow, error) {
	r, ok := reader.(homeReader)
	if !ok || r.rt == nil || r.rt.deps.pool == nil {
		return nil, apperrors.ErrNotFound
	}
	if err := r.rt.usable(); err != nil {
		return nil, err
	}
	live, day, err := newPanelDay(ctx, r.rt.deps.pool)
	if err != nil {
		return nil, err
	}
	return p.rows(live, day)
}

type panelDay struct {
	OwedDay
	home *briefapi.HomeDeals
	err  error
}

func (day *panelDay) morning(ctx context.Context) (briefapi.HomeDeals, error) {
	if day.home == nil {
		home, err := day.Morning(ctx)
		day.home, day.err = &home, err
	}
	return *day.home, day.err
}

func newPanelDay(ctx context.Context, pool *pgxpool.Pool) (context.Context, *panelDay, error) {
	layouts := HomeLayouts{DB: InstallationDB(pool)}
	var live context.Context
	err := layouts.withReader(ctx, func(current context.Context, _ pgx.Tx, _ ids.UUID) error {
		live = current
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	day := OwedDay{Pool: pool, Attention: newAttentionService(pool, NewApprovalsService(layouts.DB), time.Now)}
	return live, &panelDay{OwedDay: day}, nil
}

// HomePanels shares the morning read only within one authenticated request.
func (x *Extensions) HomePanels(ctx context.Context, sections ...extension.HomeSection) (map[extension.HomeSection][]extension.HomeRow, error) {
	pool := x.binding().pool
	if pool == nil {
		return nil, apperrors.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, corePanelBudget)
	defer cancel()
	live, day, err := newPanelDay(ctx, pool)
	if err != nil {
		return nil, err
	}
	out := make(map[extension.HomeSection][]extension.HomeRow)
	for _, section := range sections {
		entry := x.home[string(section)]
		panel, ok := entry.model.(interface {
			rows(context.Context, *panelDay) ([]extension.HomeRow, error)
		})
		if !ok || entry.unit != "" {
			return nil, apperrors.ErrNotFound
		}
		if err := requirePanelRead(ctx, entry.spec.Object); err != nil {
			return nil, err
		}
		if _, seen := out[section]; seen {
			continue
		}
		rows, err := panel.rows(live, day)
		if err != nil {
			return nil, err
		}
		out[section], err = checkedHomeRows(string(section), rows)
		if err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

const (
	panelDealObject     = "deal"
	panelLeadObject     = "lead"
	panelActivityObject = "activity"
)

func requirePanelRead(ctx context.Context, object string) error {
	switch object {
	case panelDealObject:
		return auth.Require(ctx, panelDealObject, principal.ActionRead)
	case panelLeadObject:
		return auth.Require(ctx, panelLeadObject, principal.ActionRead)
	case panelActivityObject:
		return auth.Require(ctx, panelActivityObject, principal.ActionRead)
	default:
		return apperrors.ErrPermissionDenied
	}
}

func (p corePanel) rows(ctx context.Context, day *panelDay) ([]extension.HomeRow, error) {
	if err := requirePanelRead(ctx, p.spec.Object); err != nil {
		return nil, err
	}
	rows, err := p.read(ctx, day)
	if err != nil {
		return nil, err
	}
	return boundPanelRows(rows), nil
}

func boundPanelRows(rows []extension.HomeRow) []extension.HomeRow {
	if len(rows) > homeRowLimit {
		rows = rows[:homeRowLimit]
		rows[len(rows)-1].Detail += "…"
	}
	for i := range rows {
		row := &rows[i]
		if strings.TrimSpace(row.Title) == "" {
			row.Title = "—"
		}
		budget := homeRowBytes - len(row.ID)
		if budget < utf8.UTFMax {
			continue
		}
		row.Title = panelText(row.Title, budget)
		row.Detail = panelText(row.Detail, budget-len(row.Title))
	}
	return rows
}

func panelText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	if limit < len("…") {
		return ""
	}
	return textcut.BytesMarked(s, limit-len("…"), "…")
}

func readDealRows(ctx context.Context, day *panelDay) ([]extension.HomeRow, error) {
	result, err := (SalesPanels{Pool: day.Pool, Day: day.Attention}).RankedDeals(ctx, nil)
	if err != nil {
		return nil, err
	}
	if len(result.Failed) > 0 {
		return nil, apperrors.ErrNotFound
	}
	rows := make([]extension.HomeRow, 0, len(result.Items))
	for _, deal := range result.Items {
		rows = append(rows, extension.HomeRow{ID: deal.Row.Id.String(), Title: deal.Row.Name, Detail: deal.Action})
	}
	return rows, nil
}

func readLeadRows(ctx context.Context, day *panelDay) ([]extension.HomeRow, error) {
	result, err := day.Attention.LeadPanel(ctx, contacts.LeadCardWindow{})
	if err != nil {
		return nil, err
	}
	byID := make(map[ids.UUID]extension.HomeRow, len(result.Rows))
	for _, lead := range result.Rows {
		byID[lead.ID] = extension.HomeRow{ID: lead.ID.String(), Title: lead.Name, Detail: lead.Status}
	}
	rows := make([]extension.HomeRow, 0, len(result.Order))
	for _, id := range result.Order {
		rows = append(rows, byID[id])
	}
	return rows, nil
}

func readProgressRows(ctx context.Context, day *panelDay) ([]extension.HomeRow, error) {
	home, err := day.morning(ctx)
	if home.Progress == nil && err == nil {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows := make([]extension.HomeRow, 0, len(*home.Progress))
	for _, event := range *home.Progress {
		title := string(event.Kind)
		if event.RecordName != nil && *event.RecordName != "" {
			title = *event.RecordName
		}
		rows = append(rows, extension.HomeRow{ID: event.EventId.String(), Title: title, Detail: string(event.Kind)})
	}
	return rows, nil
}

func readWorkRows(ctx context.Context, day *panelDay, section extension.HomeSection) ([]extension.HomeRow, error) {
	home, err := day.morning(ctx)
	if err != nil {
		return nil, err
	}
	var rows []extension.HomeRow
	if section == extension.HomeSectionWorkQueue {
		parts := home.Sections
		if home.Plan == nil {
			return nil, apperrors.ErrNotFound
		}
		for _, part := range []briefapi.HomeSectionState{parts.Deals, parts.Meetings, parts.OtherWork, parts.Leads} {
			if part.State != briefapi.HomeSectionStateStateLoaded {
				return nil, apperrors.ErrNotFound
			}
		}

		for _, choice := range home.Plan.Items {
			title := choice.Why
			if choice.Headline != nil && *choice.Headline != "" {
				title = *choice.Headline
			}
			rows = append(rows, extension.HomeRow{ID: choice.Obligation, Title: title, Detail: choice.Why})
		}
		return rows, nil
	}
	items, state := home.Meetings, home.Sections.Meetings
	if section == extension.HomeSectionOtherWork {
		items, state = home.OtherWork, home.Sections.OtherWork
	}
	if state.State != briefapi.HomeSectionStateStateLoaded {
		return nil, apperrors.ErrNotFound
	}
	for _, item := range items {
		row := extension.HomeRow{ID: item.Id, Title: string(item.Source)}
		if item.Title != nil && *item.Title != "" {
			row.Title = *item.Title
		}
		if item.Detail != nil {
			row.Detail = *item.Detail
		}
		rows = append(rows, row)
	}
	return rows, nil
}

const (
	processorOff         = "off"
	corePanelBudget      = attention.HomeDayBudget
	dealCheckID          = "deal-check"
	coreProcessorVersion = 1
	checkDisabled        = "disabled"
	checkPartial         = "partial"
	checkDeferred        = "deferred"
	reviewSuperseded     = "superseded"
)

func checkStatus(completed, failed int) string {
	if failed == 0 {
		return processorCompleted
	}
	if completed == 0 {
		return processorFailed
	}
	return checkPartial
}

func coreProcessors() []HomeDescription {
	field := strings.TrimPrefix(sellerday.ReviewTimeKey, sellerday.ReviewProcessor+".")
	review := processorDefinition(sellerday.ReviewProcessor, AgentSchedulerArgs{}.Kind(), panelActivityObject, personalScope, sellerday.ReviewProcessor, "portfolio")
	timing := processorField(review, coreName(field))
	timing.Type, timing.Unit, timing.Effect = timeField, "minute", scheduleEffect
	timing.Default, timing.Choices = "", nil
	review.Outcomes = append(review.Outcomes, extension.HomeOutcome{Code: reviewSuperseded, Port: sellerday.ReviewProcessor})
	review.Settings = []extension.HomeSetting{timing}

	check := processorDefinition(dealCheckID, CloseDateSweepArgs{}.Kind(), panelDealObject, homeOwnerScope, "check", "pass")
	for _, code := range []extension.Name{checkDisabled, checkPartial, checkDeferred} {
		check.Outcomes = append(check.Outcomes, extension.HomeOutcome{Code: code, Port: "check"})
	}
	for _, kind := range verdictCorrections {
		field := processorField(check, coreName(kind))
		if approvals.AutoApplyKinds[deals.VerdictSwitch(kind)] {
			field.Default = "on"
		}
		check.Settings = append(check.Settings, field)
	}

	labels := processorDefinition(sharedLabels, CaptureClassifyArgs{}.Kind(), healthReadObject, homeCompanyScope, "labels", "message")
	labels.Activation = extension.HomeActivation{Control: homeJobBinding, Default: "on", Resume: resumeCheckpoint}
	private := processorDefinition(string(PrivateAssessment), labels.Definition.Binding.Name, panelActivityObject, personalScope, "assessment", processorReader)
	private.Activation = extension.HomeActivation{Control: processorReader, Default: "on", Resume: resumeCheckpoint}
	private.Definition.Inputs = []extension.HomeInput{{From: labels.ID, Port: labels.Definition.Outputs[0], Optional: true, Fallback: "read_message"}}
	private.Outcomes = nil
	for _, code := range []string{mailAccepted, mailLocal, mailReuse, mailBlocked, mailFailed, mailMalformed, mailIncomplete, mailIneligible, mailSpent, mailWaiting, mailStale} {
		private.Outcomes = append(private.Outcomes, extension.HomeOutcome{Code: coreName(code), Port: "assessment"})
	}
	for _, step := range []MailStep{PrivateAssessment, PrivateSuggestions} {
		f := processorField(private, coreName(string(step)))
		f.Default = "on"
		private.Settings = append(private.Settings, f)
	}
	result := []HomeDescription{labels, private, review, check}
	for i, p := range result {
		if len(p.Settings) > 0 {
			result[i].Definition.Capabilities = append(result[i].Definition.Capabilities, "settings")
		}
	}
	return result
}

func processorDefinition(id, kind, object, scope string, port, unit extension.Name) HomeDescription {
	name := coreName(id)
	return HomeDescription{
		ID: id, Definition: extension.HomeDefinition{
			Name: name, Version: coreProcessorVersion, Object: object, Scope: scope,
			Binding: extension.HomeBinding{Kind: homeJobBinding, Name: kind}, Capabilities: []string{homeJobBinding},
			Outputs: []extension.HomePort{{Name: port, Unit: unit, Version: 1}},
		},
		Activation: extension.HomeActivation{Control: name, Default: "on", Resume: "latest"},
		Outcomes:   []extension.HomeOutcome{{Code: processorCompleted, Port: port}, {Code: processorFailed, Port: port}},
	}
}

func processorField(job HomeDescription, name extension.Name) extension.HomeSetting {
	return extension.HomeSetting{
		Name: name, Owner: job.ID, Version: 1, Scope: job.Definition.Scope,
		LabelKey: name, HelpKey: name + "-help", Unit: "switch", Type: choiceField, Choices: []string{processorOff, "on"}, Default: processorOff,
		Effect: actionEffect, Preview: true, Read: homeFieldRead, Write: homeFieldUpdate,
	}
}

// ProcessorSetting returns the key accepted by the owning preview service.
func (d HomeDescription) ProcessorSetting(name extension.Name) (string, bool) {
	if d.Definition.Binding.Kind == "" || strings.Contains(d.ID, ".") {
		return "", false
	}
	for _, field := range d.Settings {
		if field.Name == name {
			if d.ID == sellerday.ReviewProcessor {
				return sellerday.ReviewTimeKey, true
			}
			return strings.ReplaceAll(string(name), "-", "_"), true
		}
	}
	return "", false
}

func (x *Extensions) processorDescriptions(ctx context.Context) []HomeDescription {
	var out []HomeDescription
	for _, desc := range coreProcessors() {
		if auth.Allows(ctx, desc.Definition.Object, principal.ActionRead) {
			out = append(out, desc)
		}
	}
	for _, desc := range x.permittedComponents(ctx) {
		if desc.Definition.Binding.Kind != "" && x.home[desc.ID].unit != "" {
			out = append(out, desc)
		}
	}
	return out
}
