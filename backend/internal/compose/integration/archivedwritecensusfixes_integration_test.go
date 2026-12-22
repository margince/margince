// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// What the contract does not say about a census write: the fields a valid
// request needs beyond its required ones.

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// censusRequestFixes completes the request of a write whose contract does not
// say all a valid request needs.
var censusRequestFixes = map[string]func(b *requestBuilder, req *censusRequest){
	"addDealRoomDocument":       withFields(AnyMap{"group_key": "legal"}),
	"createDealRoom":            withFields(AnyMap{"title": "Census room"}),
	"createLead":                withFields(AnyMap{"full_name": "Census Lead"}),
	"createWebForm":             withFields(AnyMap{"allowed_origins": []string{"https://site.example"}}),
	"dismissRelationshipNudge":  withFields(AnyMap{"days": 7}),
	"dismissRelationshipNudges": withFields(AnyMap{"days": 7}),
	"inviteUser":                inviteeOfItsOwn,
	"openDealRoomThread":        withFields(AnyMap{"source": "manual"}),
	"recordAIFeedback":          withFields(AnyMap{"verdict": "confirmed"}),
	"recordConsent":             withFields(AnyMap{"wording": "I agree to hear about new offers."}),
	"recordSalesDecision":       reviewedNextMonth,
	"upsertPartner":             withFields(AnyMap{"partner_kinds": []string{"consulting"}}),
	"updateVoiceCorpusSource":   withFields(AnyMap{"included": false}),
	"createContact":             withFields(AnyMap{"linkedin_url": apptest.ContactProfile()}),
	"addDealLine":               withFields(AnyMap{"currency": "EUR", "description": "Census line"}),
	"recordIntroduction":        toColleague("introduced_user_id"),
	"shareCompanyContacts":      toColleague("subject_id"),
	"createRecordGrant":         toColleague("subject_id"),
	"createRecordLink":          linkBetweenRecords,
	"createRelationship":        relationshipWithEndpoint,
	"createSignal":              signalOnLiveCompany,
	"pinWorklistRow":            worklistRowSource,
	"unpinWorklistRow":          worklistRowSource,
	"markWorklistRowsDone":      worklistRowSource,
	"reopenWorklistRows":        worklistRowSource,
	"executeBulkChange":         bulkVerbOfPlace,
	"previewBulkChange":         bulkVerbOfPlace,
	"linkContactEmployer":       withLiveCompany,
	"previewWebFormHandling":    policyOfPathForm,
	"saveWebFormHandling":       policyOfPathForm,
	"addListMember":             listOfCensusKind,
	"removeListMember":          listOfCensusKind,
	"advanceDeal":               dealBesideStage,
	"progressDeal":              dealBesideStage,
	"createDeal":                dealStageOfPipeline,
	"retryHandSentDelivery":     stoppedDeliveryOfCensusState,
	"updatePipeline":            billingStageOfPipeline,
	"recordCallOutcome":         callOutcomeRequest,
	"undoCallOutcome":           undoCallOutcomeRequest,
}

func linkBetweenRecords(b *requestBuilder, req *censusRequest) {
	body := AnyMap{"link_type": "related_to", "from_type": b.kind, "to_type": b.kind}
	other := "from_id"
	if b.place.at == other {
		other = "to_id"
	}
	body[b.place.at], body[other] = b.archived, b.liveRecord(b.place.door)
	req.body = body
}

// The sampled body fills all six endpoints. Each relationship kind accepts only two.
func relationshipWithEndpoint(b *requestBuilder, req *censusRequest) {
	body := AnyMap{"source": "manual", b.place.at: b.archived}
	switch b.place.at {
	case "company_id":
		body["kind"], body["contact_id"] = "employment", b.liveRecord("archiveContact")
	case "contact_id":
		body["kind"], body["company_id"] = "employment", b.liveRecord("archiveCompany")
	case "counterparty_company_id":
		body["kind"], body["company_id"] = "partner_of", b.liveRecord("archiveCompany")
	case "counterparty_contact_id":
		body["kind"], body["contact_id"] = "works_with", b.liveRecord("archiveContact")
	case "deal_id":
		body["kind"], body["contact_id"] = "deal_stakeholder", b.liveRecord("archiveContact")
	case "project_id":
		body["kind"], body["contact_id"] = "project_stakeholder", b.liveRecord("archiveContact")
	default:
		b.t.Fatalf("no relationship for endpoint %s", b.place.at)
	}
	req.body = body
}

// withFields sets fields to the values a valid request holds.
func withFields(fields AnyMap) func(b *requestBuilder, req *censusRequest) {
	return func(_ *requestBuilder, req *censusRequest) {
		maps.Copy(req.fields(), fields)
	}
}

// inviteeOfItsOwn invites an address no other census request holds, since a
// waiting invitation refuses a second one before the request is read.
func inviteeOfItsOwn(_ *requestBuilder, req *censusRequest) {
	req.fields()["role"] = "rep"
	req.fields()["email"] = "census-" + ids.NewV7().String()[24:] + "@example.test"
}

// reviewedNextMonth sets a review day the server's own clock reads as ahead.
func reviewedNextMonth(b *requestBuilder, req *censusRequest) {
	req.fields()["review_on"] = clocktest.Now(b.t).AddDate(0, 1, 0).Format(time.DateOnly)
}

// fields is the request's JSON object body, made when it has none.
func (r *censusRequest) fields() AnyMap {
	body, ok := r.body.(map[string]any)
	if !ok {
		body = AnyMap{}
		r.body = body
	}
	return body
}

// pathRecord is the id of the record the request path starts with, the
// segment after /v1 and its collection.
func (r *censusRequest) pathRecord() string {
	segments := strings.Split(strings.TrimPrefix(r.path, "/"), "/")
	return segments[2]
}

// bulkVerbOfPlace picks the verb that takes the field the census place is.
func bulkVerbOfPlace(b *requestBuilder, req *censusRequest) {
	body := req.fields()
	if b.kind == "activity" {
		body["verb"], body["record_type"] = "complete", "worklist_item"
		openTaskOfCensusState(b, req)
		return
	}
	switch b.place.at {
	case "tag_id":
		body["verb"] = "add_tag"
	case "list_id":
		body["verb"] = "add_to_list"
	case "stage_id":
		body["verb"], body["record_type"] = "move_stage", "deal"
	default:
		body["verb"], body["owner_id"] = "reassign_owner", b.me
	}
}

func withLiveCompany(b *requestBuilder, req *censusRequest) {
	if _, set := req.fields()["company_id"]; !set {
		req.fields()["company_id"] = b.liveRecord("archiveCompany")
	}
}

// policyOfPathForm names the form of the path in the policy, which must name
// it, and routes each inquiry to the caller.
func policyOfPathForm(b *requestBuilder, req *censusRequest) {
	policy, ok := req.fields()["policy"].(map[string]any)
	if !ok {
		return
	}
	if b.place.at == "policy.form_id" {
		req.path = strings.Replace(req.path, req.pathRecord(), b.archived, 1)
	}
	policy["form_id"] = req.pathRecord()
	policy["routing"] = AnyMap{"owners": []string{b.me}}
}

// worklistLane is the Worklist lane whose rows carry a record of kind.
func worklistLane(kind string) string {
	switch kind {
	case "deal":
		return "deal_at_risk"
	case "contact":
		return "relationship_decay"
	}
	return "customer_waiting"
}

// worklistRowSource names the Worklist lane whose rows carry the census
// record's kind.
func worklistRowSource(b *requestBuilder, req *censusRequest) {
	rows := []any{req.fields()}
	if listed, ok := req.fields()["rows"].([]any); ok {
		rows = listed
	}
	for _, row := range rows {
		if fields, ok := row.(map[string]any); ok {
			fields["source"] = worklistLane(b.kind)
		}
	}
}

// openTaskOfCensusState puts an open task where a bulk completion names the
// census activity: only a task takes complete. It is archived when the census
// record is.
func openTaskOfCensusState(b *requestBuilder, req *censusRequest) {
	task := made(b.t, b.e, "/v1/activities", AnyMap{"kind": "task", "subject": "Census task", "source": "manual"})
	var archived bool
	if err := b.e.Pool.QueryRow(context.Background(), `SELECT archived_at IS NOT NULL FROM activity WHERE id = $1`, b.archived).Scan(&archived); err != nil {
		b.t.Fatalf("reading whether the census activity is archived: %v", err)
	}
	if archived {
		mustCall(b.t, b.e, "DELETE", "/v1/activities/"+task.ID, nil, http.StatusOK, nil)
	}
	var version int64
	if err := b.e.Pool.QueryRow(context.Background(), `SELECT version FROM activity WHERE id = $1`, task.ID).Scan(&version); err != nil {
		b.t.Fatalf("reading the task's version: %v", err)
	}
	if items, ok := req.fields()["items"].([]any); ok && len(items) > 0 {
		if item, ok := items[0].(map[string]any); ok {
			item["id"], item["version"] = task.ID, version
		}
	}
	req.subject = task.ID
}

// toColleague names the own-records member in field: the write needs a
// member other than the caller.
func toColleague(field string) func(b *requestBuilder, req *censusRequest) {
	return func(b *requestBuilder, req *censusRequest) {
		req.fields()[field] = b.colleague
	}
}

// signalOnLiveCompany files a signal with evidence on a live company, which a
// signal with evidence must name.
func signalOnLiveCompany(b *requestBuilder, req *censusRequest) {
	body := req.fields()
	if _, ok := body["entity_id"]; !ok {
		body["entity_type"], body["entity_id"] = "company", b.liveRecord("archiveCompany")
	}
}

// listOfCensusKind holds a list of the kind the census record is, or names a
// live contact for the contact list of the path.
func listOfCensusKind(b *requestBuilder, req *censusRequest) {
	if b.place.in != "body" {
		req.fields()["entity_type"] = "contact"
		req.fields()["entity_id"] = b.liveRecord("archiveContact")
		return
	}
	list := made(b.t, b.e, "/v1/lists", AnyMap{"name": "Census list " + b.kind, "entity_type": b.kind, "list_type": "static"})
	req.path = strings.Replace(req.path, req.pathRecord(), list.ID, 1)
	req.fields()["entity_type"] = b.kind
}

// stagesBeside reads the pipeline a stage is on and the other stages of it.
// It reads the table, because an archived stage or pipeline answers 404.
func stagesBeside(b *requestBuilder, stage string) (pipeline string, others []string) {
	rows, err := b.e.Pool.Query(context.Background(), `
		SELECT s.pipeline_id::text, o.id::text FROM stage s JOIN stage o ON o.pipeline_id = s.pipeline_id
		 WHERE s.id = $1 AND o.id <> s.id ORDER BY o.position`, stage)
	if err != nil {
		b.t.Fatalf("reading the stages beside %s: %v", stage, err)
	}
	defer rows.Close()
	for rows.Next() {
		var other string
		if err := rows.Scan(&pipeline, &other); err != nil {
			b.t.Fatalf("reading the stages beside %s: %v", stage, err)
		}
		others = append(others, other)
	}
	if err := rows.Err(); err != nil || len(others) == 0 {
		b.t.Fatalf("no stage beside %s (%v)", stage, err)
	}
	return pipeline, others
}

// firstStageOf is the first stage of a pipeline, archived or live.
func firstStageOf(b *requestBuilder, pipeline string) string {
	var stage string
	if err := b.e.Pool.QueryRow(context.Background(), `SELECT id::text FROM stage WHERE pipeline_id = $1 ORDER BY position LIMIT 1`,
		pipeline).Scan(&stage); err != nil {
		b.t.Fatalf("reading the first stage of %s: %v", pipeline, err)
	}
	return stage
}

// dealBesideStage moves a deal to a stage of its own pipeline. An archived
// stage takes a deal made on a live stage beside it. An archived deal takes
// the default pipeline's won stage.
func dealBesideStage(b *requestBuilder, req *censusRequest) {
	if b.place.in == "path" {
		req.fields()["to_stage_id"] = apptest.DefaultPipeline(b.t, b.e).Won
		return
	}
	pipeline, others := stagesBeside(b, b.archived)
	deal := made(b.t, b.e, "/v1/deals", AnyMap{"name": "Census deal", "pipeline_id": pipeline, "stage_id": others[0], "source": "manual"})
	req.path = strings.Replace(req.path, req.pathRecord(), deal.ID, 1)
}

// dealStageOfPipeline names a stage of the deal's pipeline.
func dealStageOfPipeline(b *requestBuilder, req *censusRequest) {
	body := req.fields()
	switch b.place.at {
	case "stage_id":
		body["pipeline_id"], _ = stagesBeside(b, b.archived)
	case "pipeline_id":
		body["stage_id"] = firstStageOf(b, b.archived)
	default:
		stages := apptest.DefaultPipeline(b.t, b.e)
		body["pipeline_id"], body["stage_id"] = stages.PipelineID, stages.Open
	}
}
