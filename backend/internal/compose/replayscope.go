// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Replay governance (API-CC-8): a replay is a read, so a recorded body only
// goes back on the wire if the caller can still see the record it carries.
// Without this a stored response is a receipt that outlives the authority it
// was produced under, and "revocation denies the next request" stops being
// true of the retry — a rep whose grant or ownership is pulled would keep
// collecting the frozen snapshot for the rest of the 24h window.
//
// This table is also the replayable set itself: presence here is what makes an
// operation replay-safe, so the promise cannot be granted without someone
// answering what governs it. Whatever a route does NOT re-check carries its
// reason in the same entry — never silently.

// replayTarget locates the row-scoped record inside a recorded response:
// which table it lives in, and where its id sits in the body. `activity`
// scopes through its links rather than an owner column, so it takes the
// link-walk primitive instead of the owner one. A route that probes nothing
// carries the reason instead.
//
// `object` records which RBAC object governs each body. The OBJECT half of
// the gate is not re-run yet and the field is documentation for now: the
// action to re-check is per-route data, not derivable — `ActionRead` is
// stricter than the original write required (a create-only role would have
// every retry refused), and the HTTP method does not carry it either, since
// `POST /v1/deals/{id}/advance`, `/merge` and `/offers/{id}/send` are updates.
// Guessing it turns legitimate retries into 403s, which is a worse failure
// than the gap.
type replayTarget struct {
	object      string // RBAC object governing the body, re-required on every replay
	objectNote  string // …or why no object grant governs it
	table       string // row-scoped table the body's record lives in
	tableField  string // …or the body field naming that table, for a polymorphic reference
	moduleProbe string // …or the key of a module-owned visibility probe, where the scope rule lives inside a module
	idPath      string // dotted path to the record id inside the recorded body
	pathParam   string // …or the route parameter naming its parent record, for a projection whose body omits it
	rowNote     string // why the body carries no row-scoped record
	// retired says the recorded body shows the route archived its own primary
	// record, so the replay probes that record for scope, not for life.
	retired func(body string) bool
	// altTable is the table to probe when the recorded body carries altMarker,
	// for a route that answers more than one record shape. A send answers its
	// ACTIVITY when it went now and its SCHEDULED SEND when it will go later
	// (ADR-0104), and the two ids name different tables — probing the wrong one
	// turns a legitimate retry into a 404, which a client then "recovers" from
	// with a fresh key and a second message.
	altTable  string
	altMarker string // the body field whose presence means altTable
	// companions are the OTHER row-scoped records a recorded body names.
	//
	// The primary record is what the replay is FOR; a companion is a record
	// the body points at, and pointing at one discloses that it exists and
	// what it was to this call. QuickCaptureContactResult hands back the contact
	// created plus the company_id they were attached to, and probing only
	// the contact returned an employer id to a caller who may since have lost
	// sight of that employer. PromoteLeadResponse has the same shape twice
	// over.
	//
	// A companion missing from the body is not a failure: these fields are
	// optional, and an absent one names no record. One that is PRESENT and no
	// longer visible refuses the whole replay rather than being edited out —
	// masking would hand the caller a body the product never produced, and the
	// caller is retrying an operation whose answer they are entitled to only
	// while they can still see what it says.
	companions []companionRef
}

// companionRef is one record a body points at, and where its id sits.
type companionRef struct {
	table  string
	idPath string
}

// The row-scoped tables, and the RBAC objects that mirror them word for word.
// One spelling each, so a typo cannot make two entries disagree in silence.
const (
	tableContact       = "contact"
	tableCompany       = "company"
	tableDeal          = "deal"
	tableLead          = "lead"
	tableProject       = "project"
	tableActivity      = "activity"
	tableVoiceProfile  = "voice_profile"
	tableSignal        = "signal"
	tableScheduledSend = "scheduled_send"

	// jsonNull is the literal a present-but-null JSON field decodes to. A field
	// that is present and null carries no record id, which for a discriminator
	// is the same answer as absent.
	jsonNull = "null"

	// probeApproval keys the approvals-owned visibility probe compose injects.
	probeApproval = "approval"

	// probeContract keys the contracts-owned visibility probe. A contract has
	// no owner column, so the generic row-scope path refuses its table outright
	// (auth.ScopeClauseFor rejects a name it does not know) — a replay routed
	// through it would answer 500 for a retry that should replay the stored 201.
	probeContract = "contract"

	// probeDealRoom keys the dealrooms-owned visibility probe. A Deal Room
	// carries no owner column either — its visibility IS its deal's — so the
	// generic row-scope path refuses deal_room by name, exactly as it does
	// contract.
	probeDealRoom = "deal_room"

	// probeBulkBatch keys the bulk engine's own probe. A batch's answer names
	// the records it left alone, and only the batch's stored result says
	// which, so the probe reads it back (bulkwithhold.go).
	probeBulkBatch = "bulk_batch"

	// probeSalesGoalPlan keys the reporting probe for a sales goal plan,
	// whose owner names it and which carries no row of its own to scope.
	probeSalesGoalPlan = "sales_goal_plan"

	// probeDealSuggestion keys the deals-owned suggestion probe. A suggestion
	// has no owner column: it is visible only to a reader who may see its
	// company and every piece of its evidence, a rule only the deals store
	// evaluates.
	probeDealSuggestion = "deal_suggestion"

	// The fields a body names another record by, spelled where the table that
	// uses them is.
	dealIDField           = "deal_id"
	companionContactField = "contact_id"
	companionCompanyField = "company_id"
	companionLeadField    = "lead_id"
	wrappedContactID      = "contact.id"

	objectOffer         = "offer"
	objectPipeline      = "pipeline"
	objectCustomField   = "custom_field"
	objectSignal        = "signal"
	objectOfferTemplate = "offer_template"
	objectProduct       = "product"
	objectIntegrations  = "integrations"
	// objectRetentionPolicy governs the retention ladder AND the controller's
	// two decisions about what a statutory obligation holds: what an
	// installation keeps and what it is held to keeping are one authority.
	objectRetentionPolicy = "retention_policy"
)

// Reasons that recur across entries. Named so the same claim reads as one
// claim rather than several that happen to agree.
const (
	noOwnerCatalog          = "catalog config, no owner column"
	fieldCatalogGate        = "the field catalog is admin-gated inside customfields, which holds no policy.coreObjects entry"
	noOwnerTemplate         = "workspace-shared template config, no owner column"
	noOwnerStage            = "stage config under its pipeline, no owner column"
	noOwnerSignal           = "company-level signal, no owner column"
	profileVersionRow       = "a profile version under its parent profile, with no owner column of its own"
	noBodyRetentionDecision = "the response carries no body, so a replay has no record to re-check; the retention authority governs the decision and retention_policy has no owner column"
)

// replayableOperations mirrors the contract operations that declare the
// IdempotencyKey parameter, keyed by "METHOD <chi route pattern>" exactly like
// agentPolicies. Requests outside this set pass through untouched even when
// they carry the header — the contract scopes the promise, not the client.
// TestIdempotentOperationsMirrorTheContract derives the expected set from
// api/crm.yaml, and TestReplayScopeCoversEveryIdempotentOperation holds each
// entry's governance to what the contract says that route answers.
//
// bookPublicMeeting declares the parameter but is deliberately absent (the
// gate's idempotencyExemptions entry): the anonymous edge binds ONE shared
// system principal for every visitor, so the claim table's per-principal scope
// cannot tell callers apart — one visitor's key + body would replay another's
// recorded confirmation. The anonymous surface needs its own dedupe scope
// (workspace + request digest) before the header's promise can be honored;
// until then the slot's natural key refuses a duplicate booking.
const (
	replayMemberAdminObject = "user_admin"
	replaySalesTargetObject = "sales_target"
	salesGoalPlanOwnerParam = "owner_id"
	salesGoalPlanReplayNote = "a plan carries no owner column a scope reads; it answers the seller's draft and history, so the reporting module owns the probe"
)

var replayableOperations = map[string]replayTarget{
	"POST /v1/users/{id}/merge":       {object: replayMemberAdminObject, rowNote: "the response is only a boolean acknowledgment; it contains no member record or private content"},
	"POST /v1/scheduling/invitations": {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/scheduling/proposals":   {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/analytics/decisions":    {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/forecast/calls":         {object: "forecast", rowNote: "the answer is the call the caller just recorded under their own write authority; it carries no deal or other row-scoped record"},    //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/analytics/reports":      {object: "report_definition", rowNote: "the answer is the report the caller just created and owns; it carries no row-scoped record, only the selection they sent"}, //nolint:goconst // the replay gates read this map's keys as string literals
	"PUT /v1/analytics/sales-goals/{owner_id}/{year}/draft": {
		object: replaySalesTargetObject, moduleProbe: probeSalesGoalPlan, pathParam: salesGoalPlanOwnerParam, rowNote: salesGoalPlanReplayNote,
	},
	"POST /v1/analytics/sales-goals/{owner_id}/{year}/publish": {
		object: replaySalesTargetObject, moduleProbe: probeSalesGoalPlan, pathParam: salesGoalPlanOwnerParam, rowNote: salesGoalPlanReplayNote,
	},
	// Row-scoped records: both gates apply, and the object and the table are
	// the same word by construction (policy.coreObjects mirrors the table).
	"POST /v1/contacts": {object: tableContact, table: tableContact, idPath: "id"},
	"POST /v1/contacts/{id}/employer": {
		object: tableContact, table: tableContact, idPath: wrappedContactID,
		companions: []companionRef{{table: tableCompany, idPath: companionCompanyField}},
	},
	"POST /v1/contacts/quick-capture": {
		object: tableContact, table: tableContact, idPath: wrappedContactID,
		companions: []companionRef{{table: tableCompany, idPath: companionCompanyField}},
	},
	"PATCH /v1/contacts/{id}":      {object: tableContact, table: tableContact, idPath: "id"},
	"POST /v1/contacts/{id}/merge": {object: tableContact, table: tableContact, idPath: "id"},
	"POST /v1/leads/{id}/promote": {
		object: tableContact, table: tableContact, idPath: wrappedContactID,
		companions: []companionRef{
			{table: tableLead, idPath: companionLeadField},
			{table: tableDeal, idPath: dealIDField},
		},
	},
	"POST /v1/companies":                     {object: tableCompany, table: tableCompany, idPath: "id"},
	"PATCH /v1/companies/{id}":               {object: tableCompany, table: tableCompany, idPath: "id"},
	"POST /v1/companies/{id}/merge":          {object: tableCompany, table: tableCompany, idPath: "id"},
	"POST /v1/deals/{id}/merge":              {object: tableDeal, table: tableDeal, idPath: "id"},
	"POST /v1/companies/{id}/share-contacts": {object: tableCompany, table: tableCompany, pathParam: "id"}, //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/companies/{id}/link-contacts": {
		object: tableCompany, table: tableCompany, pathParam: "id",
		companions: []companionRef{
			{table: tableContact, idPath: "data[]." + companionContactField},
			{table: tableCompany, idPath: "data[]." + companionCompanyField},
			{table: tableDeal, idPath: "data[]." + dealIDField},
			{table: tableProject, idPath: "data[].project_id"},
		},
	},
	// The rejection answers the archived company alongside the domain decision
	// it recorded, so the replayed record is the company and the gate
	// resolves against its own row — the admission carries no authority of its
	// own, and the same company grant governs both halves. Replay matters
	// more here than for an ordinary archive: a retried reject would find the
	// record already archived and refuse, telling the caller their own retry
	// had failed while the standing domain refusal was in place all along.
	"POST /v1/companies/{id}/reject": {object: tableCompany, table: tableCompany, idPath: "company.id"},
	// A profile-field or fact write is an assertion ABOUT the company and
	// is governed by its grant, so the replay gate resolves against the
	// company row — the sidecar carries no independent authority. The
	// replayed body is the sidecar row, which has no id of its own on the wire.
	"PATCH /v1/companies/{id}/profile-fields/{field}":        {object: tableCompany, table: tableCompany, pathParam: "id"},
	"POST /v1/companies/{id}/profile-fields/{field}/confirm": {object: tableCompany, table: tableCompany, pathParam: "id"},
	"POST /v1/companies/{id}/facts":                          {object: tableCompany, table: tableCompany, pathParam: "id"},
	"PATCH /v1/companies/{id}/facts/{factKey}":               {object: tableCompany, table: tableCompany, pathParam: "id"},
	"DELETE /v1/companies/{id}/facts/{factKey}":              {object: tableCompany, rowNote: "the removal answers 204: the row is gone, so a replay has no record to re-probe — what the original write was gated on was the company named in the path, and that gate ran then"},
	"POST /v1/companies/{id}/facts/{factKey}/confirm":        {object: tableCompany, table: tableCompany, pathParam: "id"},
	"POST /v1/deals":              {object: tableDeal, table: tableDeal, idPath: "id"},
	"PATCH /v1/deals/{id}":        {object: tableDeal, table: tableDeal, idPath: "id"},
	"POST /v1/deals/{id}/advance": {object: tableDeal, table: tableDeal, idPath: "id"},
	// A suggestion's decision answers the suggestion, evidence titles and all,
	// so a replay clears the suggestion's own visibility rule again; the deal
	// an acceptance opened rides beside it as a companion.
	"POST /v1/deal-suggestions/{id}/accept": {
		object: tableDeal, moduleProbe: probeDealSuggestion, idPath: "suggestion.id",
		companions: []companionRef{{table: tableDeal, idPath: dealIDField}},
	},
	"POST /v1/deal-suggestions/{id}/dismiss": {object: tableDeal, moduleProbe: probeDealSuggestion, idPath: "id"},
	"POST /v1/contracts":                     {object: probeContract, moduleProbe: probeContract, idPath: "id", rowNote: "a contract carries no owner column; visibility is inherited from its deal or company, so the contracts store owns the probe"}, //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/deal-rooms":                    {object: probeDealRoom, moduleProbe: probeDealRoom, idPath: "id", rowNote: "a Deal Room carries no owner column; its visibility is its parent deal's, so the dealrooms store owns the probe"},
	"POST /v1/projects":                      {object: tableProject, table: tableProject, idPath: "id"},
	"PATCH /v1/projects/{id}":                {object: tableProject, table: tableProject, idPath: "id"},
	"POST /v1/projects/{id}/advance":         {object: tableProject, table: tableProject, idPath: "id"},
	"POST /v1/bulk/execute": {
		objectNote:  "one route over three record types: the change was gated per record on the caller's grant and write authority when it ran",
		moduleProbe: probeBulkBatch, idPath: "batch_id",
	},
	"POST /v1/bulk/{id}/undo": {
		objectNote:  "one route over three record types: the undo was gated per record on the caller's grant and write authority when it ran",
		moduleProbe: probeBulkBatch, idPath: "batch_id",
	},
	"POST /v1/users/{id}/handover":         {object: replayMemberAdminObject, rowNote: "the response is counts, not a record: each moved row was gated on the caller's write authority when it ran, and a replay hands back the numbers alone"},
	"POST /v1/projects/transfer-ownership": {object: tableProject, rowNote: "the response is a count, not a record: the handover's rows were each gated on the caller's write authority when it ran, and a replay hands back the number alone"},
	"POST /v1/leads":                       {object: tableLead, table: tableLead, idPath: "id"},
	"PATCH /v1/leads/{id}":                 {object: tableLead, table: tableLead, idPath: "id"},
	// The demote answers the lead it restored plus the contact it was demoted
	// FROM — a second record, beside the one the replay is keyed on.
	"POST /v1/leads/{id}/demote": {
		object: tableLead, table: tableLead, idPath: "lead.id",
		companions: []companionRef{{table: tableContact, idPath: companionContactField}},
	},
	// The reopen answers the lead it put back, keyed on the same row the
	// disqualify it reverses was keyed on.
	"POST /v1/leads/{id}/reopen":             {object: tableLead, table: tableLead, idPath: "id"},
	"POST /v1/leads/{id}/partner-acceptance": {object: tableLead, table: tableLead, idPath: "id"},
	"POST /v1/activities":                    {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/tasks":                         {object: tableActivity, table: tableActivity, idPath: "id"},
	"PATCH /v1/activities/{id}":              {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/activities/{id}/relink":        {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/activities/relink-thread":      {object: tableActivity, rowNote: "the response is a count, not a record: every row moved was gated on the caller's write authority when it ran, and a replay hands back the number alone"},
	"POST /v1/activities/relink-bulk":        {object: tableActivity, rowNote: "the response is a count, not a record: every named row was gated on the caller's sight and write authority when it ran, or nothing moved at all"},
	// A send answers its outbound ACTIVITY when it went now, and its SCHEDULED
	// SEND when the caller asked for it later — different tables behind the
	// same "id". scheduled_at is the discriminator because only the second
	// shape carries one.
	//
	// Spelled as a literal rather than through activities.FieldScheduledAt
	// because the fitness gate reads this table with go/ast and can only
	// resolve literals; a constant here would fail it with a parse complaint
	// rather than a finding anyone could act on.
	"POST /v1/activities/{id}/send-email": {
		object: tableActivity, table: tableActivity, idPath: "id",
		altTable: tableScheduledSend, altMarker: "scheduled_at",
	},
	// The account-started send answers with the outbound activity it wrote,
	// so its replay is gated on that activity exactly as the reply's is. The
	// route carries no id of its own — the origin is in the body — which is
	// why the target is resolved from the RESPONSE's id rather than a path
	// parameter.
	"POST /v1/emails": {
		object: tableActivity, table: tableActivity, idPath: "id",
		altTable: tableScheduledSend, altMarker: "scheduled_at",
	},
	// The channel reply answers with the outbound activity it wrote, so its
	// replay is gated on that activity exactly as the mail send's is. It matters
	// more here, not less: a channel send is irreversible with no provider-side
	// idempotency key behind it, so a retried request that re-executed would put
	// a second copy in the customer's chat.
	"POST /v1/activities/{id}/send-message": {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/bookings":                     {object: tableActivity, table: tableActivity, idPath: "id"},
	"POST /v1/voice-profiles":               {object: tableVoiceProfile, table: tableVoiceProfile, idPath: "id"},

	// Send anyway answers the outbound activity its decision released, gated
	// on that activity like every other send.
	"POST /v1/communication-reviews/{id}/direct-send": {object: tableActivity, table: tableActivity, idPath: "id", altTable: tableScheduledSend, altMarker: "scheduled_at"},

	"POST /v1/voice-profiles/{id}/corpus/clear": {object: tableVoiceProfile, table: tableVoiceProfile, idPath: "id"},

	// Bodies with no owner column of their own that hand back a record which
	// has one. An offer without its deal's scope would return that deal's
	// pricing and buyer snapshot to someone who can no longer open the deal.
	"POST /v1/deals/{id}/offers":      {object: objectOffer, table: tableDeal, idPath: dealIDField},
	"POST /v1/offers/{id}/regenerate": {object: objectOffer, table: tableDeal, idPath: dealIDField},
	"POST /v1/offers/{id}/send":       {object: objectOffer, table: tableDeal, idPath: dealIDField},
	"POST /v1/offers/{id}/render":     {object: objectOffer, table: tableDeal, idPath: dealIDField},
	// A call outcome names its item by kind and id. A lead it closed or promoted is probed for scope only.
	"POST /v1/home/call-outcomes": {
		objectNote: "the outcome is gated per write by the activity, deal and lead stores; the answer names the item by kind",
		tableField: "item.kind", idPath: "item.id", retired: leadLeftWithOutcome,
		companions: []companionRef{{table: tableContact, idPath: "opened.contact_id"}, {table: tableDeal, idPath: "opened.deal_id"}},
	},
	"POST /v1/home/call-outcomes/undo": {
		objectNote: "the undo is gated per write by the activity, deal and lead stores; the answer names the item by kind",
		tableField: "item.kind", idPath: "item.id",
		companions: []companionRef{{table: tableContact, idPath: "opened.contact_id"}, {table: tableDeal, idPath: "opened.deal_id"}},
	},
	"POST /v1/record-grants": {
		objectNote: "sharing is gated by the manage-sharing permission, which is not an entry in policy.coreObjects",
		tableField: "record_type", idPath: "record_id",
	},

	// Workspace-shared configuration and catalog rows: no owner column, so
	// object RBAC is the whole gate rather than half of it.
	// The controller's decisions about a held record, a legal hold and the
	// archive, each gated on the retention authority when it first ran. The
	// four 204 decisions carry no body, so a replay re-serves the same empty
	// answer. A legal hold also ran the record's own delete grant, which a
	// replay does not re-check.
	"POST /v1/retention/restrictions/{activityId}/release":         {object: objectRetentionPolicy, rowNote: noBodyRetentionDecision},
	"POST /v1/retention/restrictions/{activityId}/pin":             {object: objectRetentionPolicy, rowNote: noBodyRetentionDecision}, //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/retention/legal-holds/{entityType}/{recordId}/place": {object: objectRetentionPolicy, rowNote: noBodyRetentionDecision}, //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/retention/legal-holds/{entityType}/{recordId}/lift":  {object: objectRetentionPolicy, rowNote: noBodyRetentionDecision},
	"POST /v1/retention/archive/delete": {
		object:  objectRetentionPolicy,
		rowNote: "the response names activity ids and keep reasons only, no record content; the retention authority governs the deletion and retention_policy has no owner column",
	},
	"POST /v1/pipelines":       {object: objectPipeline, rowNote: "pipeline has no owner and is governed by object grants only (auth.EnsureVisible's own note)"},
	"PATCH /v1/pipelines/{id}": {object: objectPipeline, rowNote: "pipeline config, no owner column"},
	// A catalog reorder retried after a lost answer replays rather than laying
	// the same order over one somebody set since.
	"PUT /v1/pipelines/order": {object: objectPipeline, rowNote: "pipeline config, no owner column"},
	// A stage reorder moves the version its If-Match is judged against, so a
	// retry must replay rather than re-execute into its own version_skew.
	"PUT /v1/pipelines/{id}/stage-order": {object: objectPipeline, rowNote: "pipeline config, no owner column"},
	"POST /v1/stages":                    {object: objectPipeline, rowNote: noOwnerStage},
	"PATCH /v1/stages/{id}":              {object: objectPipeline, rowNote: noOwnerStage}, //nolint:goconst // the replay gates read this map's keys as string literals
	// A criterion is stage config one level down, governed by the same
	// pipeline grant and carrying no owner column of its own.
	"POST /v1/stages/{id}/exit-criteria": {object: objectPipeline, rowNote: noOwnerStage},
	"POST /v1/products":                  {object: objectProduct, rowNote: noOwnerCatalog},
	"POST /v1/offer-templates":           {object: objectOfferTemplate, rowNote: noOwnerTemplate},
	"PUT /v1/offer-templates/{id}":       {object: objectOfferTemplate, rowNote: noOwnerTemplate},
	"POST /v1/signals":                   {object: objectSignal, table: tableSignal, idPath: "id"},
	"PATCH /v1/signals/{id}":             {object: objectSignal, table: tableSignal, idPath: "id"},
	"POST /v1/signals/{id}/resolve":      {object: objectSignal, table: tableSignal, idPath: "id"},
	"POST /v1/contacts/{id}/consent":     {object: tableContact, table: tableContact, pathParam: "id"},
	"POST /v1/company/site-reads":        {object: tableCompany, rowNote: "an ingestion job against the installation's own company (A107), not a customer record"},

	"POST /v1/company/site-reads/{readId}/confirm":   {object: tableCompany, rowNote: "the installation's singleton company profile — one company per installation (A107), so there is no row to scope"},
	"POST /v1/voice-profiles/{id}/builds":            {object: tableVoiceProfile, table: tableVoiceProfile, pathParam: "id"},
	"POST /v1/voice-profiles/{id}/draft-rejections":  {object: tableVoiceProfile, table: tableVoiceProfile, pathParam: "id"},
	"POST /v1/voice-profiles/{id}/sources":           {object: tableVoiceProfile, table: tableVoiceProfile, pathParam: "id"},
	"POST /v1/voice-profiles/{id}/sources/sent-mail": {object: tableVoiceProfile, rowNote: "the response holds counts and the corpus meter only; no mail text and no source"},

	"POST /v1/voice-profiles/{id}/versions/{profileVersion}/apply":    {object: tableVoiceProfile, table: tableVoiceProfile, pathParam: "id"},
	"POST /v1/voice-profiles/{id}/versions/{profileVersion}/reject":   {object: tableVoiceProfile, table: tableVoiceProfile, pathParam: "id"},
	"POST /v1/voice-profiles/{id}/versions/{profileVersion}/rollback": {object: tableVoiceProfile, table: tableVoiceProfile, pathParam: "id"},

	// Assignments take their authority from the record they hang on: the store
	// runs auth.EnsureVisible / auth.EnsureWritableLive against the parent
	// company, deal or project, so there is no object grant of this module's
	// own for the middleware to re-check, and the row that governs the write is
	// the PARENT's rather than the assignment's.
	// Both carry the parent in the RESPONSE body, so a replay re-probes the
	// record the assignment hangs on rather than re-serving a stored answer.
	// Without that, a caller who wrote an assignment and later lost sight of
	// its parent could replay the key and read it back — the store is not
	// entered a second time, so its own gate never runs. `record_type` names
	// the table exactly as the record-grant route above does.
	"POST /v1/records/{record_type}/{record_id}/assignments": {
		objectNote: "authority is the parent record's own — auth.Require plus auth.EnsureWritableLive on company/deal/project",
		tableField: "record_type", idPath: "record_id",
	},
	// A handover or edit access request answers with the record it asks for.
	// So a replay re-probes that record as the assignment routes do.
	"POST /v1/records/{record_type}/{id}/ownership-request": {
		objectNote: "authority is the record's own — auth.Require update plus auth.EnsureVisibleLive when the request is filed",
		tableField: "record_type", idPath: "record_id",
	},
	"POST /v1/records/{record_type}/{id}/edit-access-request": { //nolint:goconst // the route key; its other spellings are generated
		objectNote: "authority is the record's own — auth.Require update plus auth.EnsureVisibleLive when the request is filed",
		tableField: "record_type", idPath: "record_id",
	},
	"POST /v1/records/{record_type}/{id}/ownership-offer": {
		objectNote: "authority is the record's own — auth.HoldWritableLive and the caller as owner when the offer is filed",
		tableField: "record_type", idPath: "record_id",
	},
	"PATCH /v1/assignments/{id}": {
		objectNote: "authority is the parent record's own — auth.Require plus auth.EnsureWritableLive on the stored parent",
		tableField: "record_type", idPath: "record_id",
	},

	// Surfaces whose module gates on something other than a coreObject, so
	// there is no object grant for this middleware to re-check.
	// The two administered lead vocabularies are gated like the field catalog
	// they extend — auth.Require on "custom_field" in every store entry point —
	// and their rows are workspace-shared config with no owner column.
	"POST /v1/lead-origins":              {object: objectCustomField, rowNote: noOwnerCatalog},
	"PATCH /v1/lead-origins/{id}":        {object: objectCustomField, rowNote: noOwnerCatalog},
	"POST /v1/acquisition-sources":       {object: objectCustomField, rowNote: noOwnerCatalog},
	"PATCH /v1/acquisition-sources/{id}": {object: objectCustomField, rowNote: noOwnerCatalog},
	"POST /v1/loss-reasons":              {object: objectCustomField, rowNote: noOwnerCatalog},
	//nolint:goconst // a route key, as every key of this map is; the generated tables repeat it as their own data
	"POST /v1/activity-review-templates": {object: objectCustomField, rowNote: noOwnerCatalog},
	"POST /v1/partner-stages":            {object: objectCustomField, rowNote: noOwnerCatalog},
	"PATCH /v1/partner-stages/{id}":      {object: objectCustomField, rowNote: noOwnerCatalog},
	"PATCH /v1/loss-reasons/{id}":        {object: objectCustomField, rowNote: noOwnerCatalog},
	"PUT /v1/loss-reasons/legacy/{text_hash}": {
		object: objectCustomField, rowNote: "a mapping is workspace config keyed by a note's hash: it names no deal and has no owner column",
	},
	"POST /v1/record-roles": {object: objectCustomField, rowNote: noOwnerCatalog},
	// A health assessment hangs on the project and has no owner of its own, so
	// the row a replay must re-probe is the PROJECT: telling somebody how a
	// delivery is going is something to say only to a caller who may still open
	// it. Read from the ROUTE rather than the stored body, because the route is
	// what the caller asked about and the body is what a previous call chose to
	// record.
	"POST /v1/projects/{id}/health-assessments":                             {object: tableProject, table: tableProject, pathParam: "id"},
	"POST /v1/projects/{id}/health-assessments/{assessment_id}/corrections": {object: tableProject, table: tableProject, pathParam: "id"},
	"POST /v1/projects/{id}/health-assessments/{assessment_id}/undo":        {object: tableProject, table: tableProject, pathParam: "id"},
	"PATCH /v1/record-roles/{id}":                                           {object: objectCustomField, rowNote: noOwnerCatalog},
	"POST /v1/lead-disqualify-reasons":                                      {object: objectCustomField, rowNote: noOwnerCatalog},
	"PATCH /v1/lead-disqualify-reasons/{id}":                                {object: objectCustomField, rowNote: noOwnerCatalog},
	"POST /v1/custom-fields":                                                {objectNote: fieldCatalogGate, rowNote: noOwnerCatalog},
	"PATCH /v1/custom-fields/{id}":                                          {objectNote: fieldCatalogGate, rowNote: noOwnerCatalog},
	"PATCH /v1/custom-fields/{id}/options":                                  {objectNote: fieldCatalogGate, rowNote: noOwnerCatalog},
	"POST /v1/custom-fields/{id}/retire":                                    {objectNote: fieldCatalogGate, rowNote: noOwnerCatalog},
	// An approval is row-scoped through its TARGET (approvals.decidable =
	// decision grants AND targetVisible), and that rule lives inside the
	// approvals module — so the probe is borrowed rather than reimplemented
	// here, where a second copy would drift from the one decide.go enforces.
	// Withdrawing the promise instead is not the alternative it looks like:
	// the first attempt decides the approval and mints a single-use token, so
	// a retry would re-execute, fail as already-decided, and lose the token
	// for good.
	"POST /v1/approvals/{id}/approve": {objectNote: "the approval row IS the authority object (ADR-0036); the approvals engine gates it", moduleProbe: probeApproval, pathParam: "id"},
	"POST /v1/data-subject-requests":  {objectNote: "DSR intake is gated by the privacy module's own case rules", rowNote: "a DSR case row, not a domain record"},
	"PUT /v1/onboarding/state":        {objectNote: "per-workspace onboarding progress, gated by session membership in identity", rowNote: "workspace progress, not a record"},

	// The provider connection is installation-wide configuration: one row per
	// provider, no tenant record to scope, gated by the integrations object.
	"PUT /v1/provider-connections/{provider}":   {object: objectIntegrations, rowNote: "the installation's single connection for one provider — one row per provider, so there is no record to scope"},
	"PATCH /v1/provider-connections/{provider}": {object: objectIntegrations, rowNote: "the installation's single connection for one provider — one row per provider, so there is no record to scope"},

	// Replay matters more here than anywhere else in this map: the body queues
	// a PAID provider call, so a retry that re-executed would buy the same
	// answer twice. The one-live-run index already makes a duplicate a no-op;
	// this makes the retry return the same run rather than race that index.
	//
	// The body is a ProviderRun: a spend-ledger row, not a row-scoped record.
	// It carries no contact values — only a state, a cost and the categories
	// that were requested — so there is nothing in it that a contact's row
	// scope would protect. The contact grant still gates the ORIGINAL request
	// through the handler's own EnsureVisible; what a replay hands back is the
	// receipt, which names no subject.
	"POST /v1/contacts/{id}/enrichment-runs": {object: tableContact, rowNote: "a run receipt: state, cost and requested categories, carrying no contact values to scope"},

	"POST /v1/users":                                 {object: replayMemberAdminObject, rowNote: "a member record carries no row scope; the user_admin grant that governed the invitation governs its replay"}, //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/users/{id}/resend-invite":              {object: replayMemberAdminObject, rowNote: "a member record carries no row scope; the user_admin grant that governed the invitation governs its replay"}, //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/contacts/{id}/consent/privacy-notice":  {object: tableContact, table: tableContact, pathParam: "id"},                                                                                             //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/contacts/{id}/consent/confirm-request": {object: tableContact, table: tableContact, pathParam: "id"},                                                                                             //nolint:goconst // the replay gates read this map's keys as string literals
	"POST /v1/contacts/{id}/consent/double-opt-in":   {object: tableContact, table: tableContact, pathParam: "id"},                                                                                             //nolint:goconst // the replay gates read this map's keys as string literals
}
