// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// What the contract does not say about a census write: the fields a valid
// request needs beyond its required ones, the writes this app cannot send,
// and the places that do not answer 409 record_archived yet.

import (
	"context"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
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
	"inviteUser":                withFields(AnyMap{"role": "rep"}),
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
	"createSignal":              signalOnLiveCompany,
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
}

// withFields sets fields to the values a valid request holds.
func withFields(fields AnyMap) func(b *requestBuilder, req *censusRequest) {
	return func(_ *requestBuilder, req *censusRequest) {
		body := req.fields()
		for name, value := range fields {
			body[name] = value
		}
	}
}

// reviewedNextMonth sets a review day the server's own clock reads as ahead.
func reviewedNextMonth(_ *requestBuilder, req *censusRequest) {
	req.fields()["review_on"] = time.Now().UTC().AddDate(0, 1, 0).Format(time.DateOnly)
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

// pathID is the id segment of the request path at index, counting /v1 as 0.
func (r *censusRequest) pathID(index int) string {
	segments := strings.Split(strings.TrimPrefix(r.path, "/"), "/")
	return segments[index]
}

// bulkVerbOfPlace picks the verb that takes the field the census place is.
func bulkVerbOfPlace(b *requestBuilder, req *censusRequest) {
	body := req.fields()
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
		req.path = strings.Replace(req.path, req.pathID(2), b.archived, 1)
	}
	policy["form_id"] = req.pathID(2)
	policy["routing"] = AnyMap{"owners": []string{b.me}}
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
	req.path = strings.Replace(req.path, req.pathID(2), list.ID, 1)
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

// dealBesideStage moves a deal to a stage of its own pipeline: the archived
// stage takes a deal made on a live stage beside it, and an archived deal
// takes the default pipeline's won stage.
func dealBesideStage(b *requestBuilder, req *censusRequest) {
	if b.place.in == "path" {
		req.fields()["to_stage_id"] = apptest.DefaultPipeline(b.t, b.e).Won
		return
	}
	pipeline, others := stagesBeside(b, b.archived)
	deal := made(b.t, b.e, "/v1/deals", AnyMap{"name": "Census deal", "pipeline_id": pipeline, "stage_id": others[0], "source": "manual"})
	req.path = strings.Replace(req.path, req.pathID(2), deal.ID, 1)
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
