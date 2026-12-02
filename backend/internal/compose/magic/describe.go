// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

// Saying what a machine write DID, who did it, and why — or not showing it.
//
// "A record was updated" was the sentence for every `update` the ledger holds,
// and a background job writes one per record it touches: a mailbox backfill put
// 1,200 identical lines on the page, each naming no record and saying nothing a
// reader could act on. An update is shown only when this file can say what it
// changed; the rest is housekeeping, counted in not_shown.

import (
	"encoding/json"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// The job names used more than once below.
const (
	bySystem        = "magic.by.system"
	byWebsiteReader = "magic.by.website_reader"
	byMailReader    = "magic.by.mail_reader"
	byMailFiling    = "magic.by.mail_filing"
	byAutomation    = "magic.by.automation"
	// A release correction repairing older records.
	byDataCorrection  = "magic.by.data_correction"
	whyDataCorrection = "magic.why.data_correction"

	whySiteUnnamed = "magic.why.site_read_unnamed"
)

// description is what one audit row says to a reader.
type description struct {
	summary crmcontracts.MagicSentence
	// reason is why the machinery did it, where the row records a why.
	reason *crmcontracts.MagicSentence
}

// cohortKeys are the counters the contacts module audits when it files
// captured mail under a contact (contacts.PromoteContactCohortTx).
var cohortKeys = []string{"cohort_linked", "cohort_promoted"}

// bookkeepingFields are after-image keys that record the machinery's own state
// rather than anything about the record. A change touching only these tells a
// reader nothing. They are the whole rule for a record type presentedField does
// not govern, and an internal classification for the types it does.
var bookkeepingFields = map[string]bool{
	"updated_at": true, "version": true, "chunk_count": true, "checksum": true,
	"audience_reason": true, "owed_verdict_ruleset": true, "reply_verdict_by": true,
	// The mail reader's sorting of one message into "needs a reply or not". It
	// feeds the reply lists; as a line it read "Changed owed verdict" once per
	// email, which named an internal column and told the reader nothing.
	"owed_verdict": true, "reply_verdict": true,
	// The task or proposal has its own audit; source linkage adds no second result.
	"commitment_admission": true, "task_activity_id": true,
	// Why a contact is visible to its owner alone. It follows the visibility
	// field, which a line shows on its own; as a line by itself it read
	// "Changed narrowing reason", an internal state the reader cannot act on.
	"narrowing_reason": true,
}

// describe answers what an admitted audit row means to a reader, and whether it
// means anything at all.
func describe(e entry) (description, bool) {
	if e.ParentType != nil {
		return describePlaced(e)
	}
	if e.Action != actionUpdate {
		meaning, ok := meaningOf(e.Action)
		if !ok {
			return description{}, false
		}
		key, ok := meaning.sentenceFor(e.EntityType)
		if !ok {
			return description{}, false
		}
		if e.ActivityKind != nil {
			if byKind, named := activityKindSentences[e.Action][*e.ActivityKind]; named {
				key = byKind
			}
		}
		return description{summary: crmcontracts.MagicSentence{Key: key}}, true
	}
	after := objectOf(e.After)
	if hasAny(after, cohortKeys) {
		return description{
			summary: crmcontracts.MagicSentence{Key: "magic.action.mail_filed"},
			reason:  &crmcontracts.MagicSentence{Key: "magic.why.mail_filed"},
		}, true
	}
	evidence := objectOf(e.Evidence)
	// A lookup counts what it moved. Zero is a refresh that observed what the
	// record already held: an observation, not work done for anybody. A row
	// without the count predates it and keeps the older reading below.
	if technical, ok := evidence["technical"].(map[string]any); ok {
		if count, counted := technical["changes"].(float64); counted {
			if count <= 0 {
				return description{}, false
			}
			return description{
				summary: crmcontracts.MagicSentence{Key: "magic.action.company_profile_read"},
				reason:  &crmcontracts.MagicSentence{Key: "magic.why.public_records"},
			}, true
		}
	}
	if facts, ok := evidence["facts"].([]any); ok && len(facts) > 0 && len(changedFields(e.EntityType, objectOf(e.Before), after)) == 0 {
		return description{
			summary: crmcontracts.MagicSentence{Key: "magic.action.company_profile_read"},
			reason:  &crmcontracts.MagicSentence{Key: "magic.why.public_records"},
		}, true
	}
	fields := changedFields(e.EntityType, objectOf(e.Before), after)
	if len(fields) == 0 {
		return description{}, false
	}
	if reason := forecastCorrectionReason(evidence); reason != nil {
		return description{
			summary: crmcontracts.MagicSentence{Key: "magic.action.forecast_changed"},
			reason:  reason,
		}, true
	}
	if key, plain := plainChangeKey(fields, after); plain {
		return description{
			summary: crmcontracts.MagicSentence{Key: key},
			reason:  reasonFromEvidence(evidence, after),
		}, true
	}
	if key, rest, completion := completionChangeKey(fields, after); completion {
		values := map[string]string{fieldsValueKey: strings.Join(rest, ", ")}
		return description{
			summary: crmcontracts.MagicSentence{Key: key, Values: &values},
			reason:  reasonFromEvidence(evidence, after),
		}, true
	}
	values := map[string]string{fieldsValueKey: strings.Join(fields, ", ")}
	return description{
		summary: crmcontracts.MagicSentence{Key: "magic.action.fields_changed", Values: &values},
		reason:  reasonFromEvidence(evidence, after),
	}, true
}

// calendarGuestFields are the image keys a calendar sync writes about guests.
// Named one by one they read as a list of field names, so they share a line.
var calendarGuestFields = setOf(
	"guest answers changed", "guest links added", "guests added", "guests left out", "guests retired",
)

// plainChangeKey names a change that reads as one action, not a list of fields.
// Those are a calendar sync of guests, and a task marked done or reopened.
func plainChangeKey(fields []string, after map[string]any) (string, bool) {
	if len(fields) == 1 && fields[0] == isDoneField {
		if done, _ := after["is_done"].(bool); done {
			return "magic.action.task_done", true
		}
		return "magic.action.task_reopened", true
	}
	for _, field := range fields {
		if !calendarGuestFields[field] {
			return "", false
		}
	}
	return "magic.action.guests_synced_from_calendar", true
}

const isDoneField = "is done"

// fieldsValueKey names the sentence value that lists the changed fields.
const fieldsValueKey = "fields"

// completionChangeKey reads a completion written with other fields as a verb
// plus the rest, so "Done" is never listed as a field.
func completionChangeKey(fields []string, after map[string]any) (key string, rest []string, ok bool) {
	for _, field := range fields {
		if field != isDoneField {
			rest = append(rest, field)
		}
	}
	if len(rest) == len(fields) {
		return "", nil, false
	}
	if done, _ := after["is_done"].(bool); done {
		return "magic.action.task_done_fields_changed", rest, true
	}
	return "magic.action.task_reopened_fields_changed", rest, true
}

// changedFields lists, readably and sorted, the fields an update moved: every
// after-image key a reader is shown whose value differs from before.
func changedFields(entityType string, before, after map[string]any) []string {
	var out []string
	for k, v := range after {
		if !presentedField(entityType, k) {
			continue
		}
		if b, had := before[k]; had && equalJSON(b, v) {
			continue
		}
		out = append(out, strings.ReplaceAll(k, "_", " "))
	}
	sort.Strings(out)
	return out
}

func forecastCorrectionReason(evidence map[string]any) *crmcontracts.MagicSentence {
	correction, ok := evidence[deals.CloseDateCorrectionKind].(string)
	if !ok {
		return nil
	}
	switch deals.CloseDateAction(correction) {
	case deals.CloseDateActionDowngradeAndReview:
		return &crmcontracts.MagicSentence{Key: "magic.why.forecast_review"}
	case deals.CloseDateActionAutoApply, deals.CloseDateActionProvisionalConfirm:
		return forecastDateReason(evidence)
	default:
		return nil
	}
}

func forecastDateReason(evidence map[string]any) *crmcontracts.MagicSentence {
	sample, sampleOK := evidence[deals.CloseDateSampleCountKey].(float64)
	median, medianOK := evidence[deals.CloseDateMedianDaysKey].(float64)
	stages, stagesOK := evidence[deals.CloseDateRemainingStagesKey].(float64)
	if !sampleOK || !medianOK || !stagesOK || sample < deals.CloseDateMinHistory || median <= 0 || stages < 1 ||
		math.Trunc(sample) != sample || math.Trunc(stages) != stages ||
		math.IsNaN(median) || math.IsInf(median, 0) || math.IsInf(sample, 0) || math.IsInf(stages, 0) {
		return &crmcontracts.MagicSentence{Key: "magic.why.forecast_date"}
	}
	values := map[string]string{
		"sample_count":     strconv.FormatFloat(sample, 'f', -1, 64),
		"median_days":      strconv.FormatFloat(median, 'f', -1, 64),
		"remaining_stages": strconv.FormatFloat(stages, 'f', -1, 64),
	}
	return &crmcontracts.MagicSentence{Key: "magic.why.forecast_date_basis", Values: &values}
}

// reasonFromEvidence turns the source an enrichment recorded into a why.
func reasonFromEvidence(evidence, after map[string]any) *crmcontracts.MagicSentence {
	switch evidence["source"] {
	case "site_read":
		if site := siteOf(evidence, after); site != "" {
			values := map[string]string{"site": site}
			return &crmcontracts.MagicSentence{Key: "magic.why.site_read", Values: &values}
		}
		return &crmcontracts.MagicSentence{Key: whySiteUnnamed}
	case "capture_enrich":
		return &crmcontracts.MagicSentence{Key: "magic.why.signature"}
	}
	if why, ok := evidence[storekit.EvidenceKeyStatedReason].(string); ok && strings.TrimSpace(why) != "" {
		values := map[string]string{"why": strings.TrimSpace(why)}
		return &crmcontracts.MagicSentence{Key: "magic.why.stated", Values: &values}
	}
	return nil
}

// siteOf names the website a site read took its values from, or "" when the
// row does not say.
//
// The website reader records the page it read as `source_url`; older rows
// carry `source_ref` (`site_read:https://host/path`). A logo row records the
// IMAGE's address instead, which is often a CDN host — naming that as the
// site would send the reader to the wrong place, so an address that is the
// written logo itself names nothing.
func siteOf(evidence, after map[string]any) string {
	raw, _ := evidence["source_url"].(string)
	if raw == "" {
		ref, _ := evidence["source_ref"].(string)
		raw = strings.TrimPrefix(ref, "site_read:")
	}
	if raw == "" {
		return ""
	}
	if logo, ok := after["logo"].(string); ok && logo == raw {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(u.Host, "www.")
}

// dataTaskActorPrefix is the actor every data-task batch writes under
// (datatask.Acting): one release correction, named by its task id.
const dataTaskActorPrefix = "system:datatask:"

// isDataCorrection says the row is a release correction repairing older
// records, not business work done for the reader. Its lines are maintenance:
// one run over thousands of records is one operation, not thousands of
// outcomes.
func isDataCorrection(e entry) bool {
	return strings.HasPrefix(e.ActorID, dataTaskActorPrefix)
}

// actorLabel names who acted, as a reader would call them.
//
// The ledger's actor ids are internal names (`link-reconcile`,
// `system:technical-lookup`); the page shows what the job IS. An id this map
// does not know falls back to its kind — an agent, the system, a mailbox —
// which is less than a name and still more than nothing.
func actorLabel(e entry) crmcontracts.MagicSentence {
	if isRetention(e) {
		return crmcontracts.MagicSentence{Key: "magic.by.retention"}
	}
	if key, ok := actorKeys[e.ActorID]; ok {
		return crmcontracts.MagicSentence{Key: key}
	}
	switch {
	case isDataCorrection(e):
		return crmcontracts.MagicSentence{Key: byDataCorrection}
	case strings.HasPrefix(e.ActorID, "connector:"):
		return crmcontracts.MagicSentence{Key: "magic.by.mailbox"}
	case strings.HasPrefix(e.ActorID, "automation:"):
		return crmcontracts.MagicSentence{Key: byAutomation}
	case e.ActorType == string(crmcontracts.MagicActorTypeMagicActorAgent):
		return crmcontracts.MagicSentence{Key: "magic.by.agent"}
	}
	return crmcontracts.MagicSentence{Key: bySystem}
}

// actorKeys are the background jobs a reader meets on this page, by the actor
// id their audit rows carry.
var actorKeys = map[string]string{
	"link-reconcile":             byMailFiling,
	"cohort-promote":             byMailFiling,
	"system:technical-lookup":    "magic.by.company_lookup",
	"agent:deepread":             byWebsiteReader,
	"system:deep_read":           byWebsiteReader,
	"system:contact_auto_enrich": byWebsiteReader,
	"system:capture_auto_enrich": byWebsiteReader,
	"agent:enrich":               "magic.by.signature_reader",
	"agent:overnight":            "magic.by.overnight_agent",
	"system:overnight":           "magic.by.overnight_agent",
	"system:capture_classify":    byMailReader,
	"system:owed_verdict":        byMailReader,
	"agent:signal-scan":          byMailReader,
	"system:auto_apply":          "magic.by.auto_apply",
	"system:automation":          byAutomation,
	"system:lead-router":         "magic.by.lead_routing",
	"system:audience_rescope":    bySystem,
	"system:forecast-snapshot":   bySystem,
	"system:notice-case-open":    bySystem,
	"system:handbook-corpus":     bySystem,
	"agent:knowledge-ingest":     bySystem,
	"routing-seed":               bySystem,
}

// isRetention reports an audit row the retention engine wrote.
func isRetention(e entry) bool {
	_, ok := objectOf(e.Evidence)["retention_action"]
	return ok
}

func objectOf(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func hasAny(m map[string]any, keys []string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

// equalJSON compares two decoded JSON values by their encoding.
func equalJSON(a, b any) bool { //craft:ignore naked-any values decoded from an audit image's JSON have no static type
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ja) == string(jb)
}
