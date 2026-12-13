// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every contract request body that declares a required id must be accounted for.
//
// The defect behind this gate: oapi-codegen renders a REQUIRED body id as a
// non-pointer openapi_types.UUID, and encoding/json leaves an absent key at the
// zero value with no error. Nothing downstream distinguishes "the caller named
// this record" from "the caller named nothing" — so the zero UUID reaches a
// lookup or a link-target check, matches no row, and the caller is told a record
// it never mentioned does not exist. `create_record` for a deal and a project
// were unusable for exactly that reason.
//
// The obligation is derived from the generated contract, not from a list of the
// bodies someone remembered: the walk finds every request body with such a field
// and requires each to be either PROBED (a mapping refuses it by name, proved in
// the owning module's test) or WAIVED with a reason. A new required id upstream
// fails here until someone decides which it is. A waiver whose body no longer
// declares a required id fails too.
//
// Where the guard goes: httperr.RequireBodyID is the one implementation, called
// from the point where the decoded body becomes store input — a mapping where the
// module has one (deals), the store entry point where it does not, because that is
// the door every transport comes through. Never in the HTTP handler alone, which
// is what left the MCP twin and the REST route answering differently.

import (
	"go/ast"
	"sort"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const generatedContract = "internal/contracts/api_gen.go"

// probedRequiredIDBodies are the bodies whose mapping refuses an omitted id by
// name today, proved by a TestEveryRequired...BodyIDIsNamedWhenAbsent in the
// module that owns the mapping.
var probedRequiredIDBodies = map[string]bool{
	"MessengerConnectRequest":           true,
	"MessengerSendRequest":              true,
	"ReviewChannelDeliveryRequest":      true,
	"ConnectTeamsChannelsJSONBody":      true,
	"WebsiteInquiryAssignmentRequest":   true,
	"WebsiteInquiryExistingRequest":     true,
	"MergeMembersRequest":               true,
	"MeetingInvitationRequest":          true,
	"AssignLegalEntityMemberRequest":    true,
	"MeetingProposalRequest":            true,
	"LinkLeadCompanyRequest":            true,
	"CreateOutcomeReviewRequest":        true,
	"UndoCallOutcomeRequest":            true,
	"CreateDealRequest":                 true,
	"AddDealRoomDocumentRequest":        true,
	"AddAttachmentLinkRequest":          true,
	"CreateProjectRequest":              true,
	"TransferProjectOwnershipRequest":   true,
	"HandOverUserWorkRequest":           true,
	"CreateContractRequest":             true,
	"AdvanceDealRequest":                true,
	"CreateStageRequest":                true,
	"MoveDealPipelineRequest":           true,
	"ApplyTagRequest":                   true,
	"SetActivityDealRelevanceRequest":   true,
	"ListMemberChangeRequest":           true,
	"MergeTagsRequest":                  true,
	"RecordConsentRequest":              true,
	"RecordCommunicationContextRequest": true,
	"IssueDoubleOptInJSONBody":          true,
	"SetProjectStakeholderRequest":      true,
	"ContactCaseDecisionRequest":        true,
	"DraftIntroRequestJSONBody":         true,
	"DraftIntroNoteJSONBody":            true,
	"SetProjectCompanyRequest":          true,
	"CreateRecordGrantRequest":          true,
	"ShareCompanyContactsRequest":       true,
	"CreateRecordAssignmentRequest":     true,
	"MergeContactJSONBody":              true,
	"LinkFinanceSourceCustomerRequest":  true,
	"RecordConversationClaimRequest":    true,
	"MergeCompanyJSONBody":              true,
	"MergeDealJSONBody":                 true,
	"RelinkActivityJSONBody":            true,
	"RelinkThreadRequest":               true,
	"RelinkActivitiesRequest":           true,
	"DraftCompanyEmailJSONBody":         true,
	"AcceptExtractionRequest":           true,
	"FileChatCaptureRequest":            true,
	"CreateDealRoomRequest":             true,
	"RaiseNoticeRequest":                true,
}

// unguardedRequiredIDBodies is what is left, and every entry is a WAIVER rather
// than a gap: none can produce the defect. Every body that could has a guard and
// a probe. A retired route's waiver rests on its 501, and the walk sees only the
// body. Whoever restores the route owes that body a guard and a probe.
//
// The list is kept — rather than deleted along with the last real gap — because
// the walk fails on a body it can neither find probed nor find waived. A required
// id added upstream therefore lands here as a failure until someone decides which
// it is, which is the difference between having fixed eleven things and having
// closed the class.
var unguardedRequiredIDBodies = gatekit.Waive(map[string]string{
	"DeclareExistingCustomerNoticeRequest":   "DeclareNoticeInput.validate refuses a zero legal_entity_id as a 422 naming the field, before any lookup",
	"SetTransitionPolicyRequest":             "the route is retired and answers 501 without reading its body",
	"SetChannelConnectionLegalEntityRequest": "requireLiveLegalEntity refuses a zero legalEntityId as a 422 naming the field, because no live legal entity has the zero id",
	"ConnectSharedMailboxRequest":            "ConnectShared reads the reader team under lock first and refuses a zero reader_team_id as a 422 naming the field",
	// Not a request body at all: the GDPR data-subject-request ENTITY, whose `id`
	// is its own primary key rather than a caller-supplied reference. Waived
	// because the name heuristic above cannot tell the two apart, and narrowing
	// the heuristic to exclude it would risk excluding a real body.
	"OwnershipRequest":      "not a request body — a handover request as the server answers it; every id is read from the stored request",
	"EditAccessRequest":     "not a request body — an edit access request as the server answers it; every id is read from the stored request",
	"DataSubjectRequest":    "not a request body — the DSR entity; `id` is its own key, not a caller-supplied reference",
	"SchedulingTeamRequest": "not a request body — a colleague's link that names the caller, as the server answers it",
	// Multipart never decodes into this generated type. The handler
	// (activities/handlers_attachment.go) calls ParseMultipartForm and
	// FormValue("entity_id"), so an absent part yields "" and ids.Parse already
	// refuses it as a 422 naming the field. It cannot become a zero UUID reaching
	// a lookup, which is the only hazard this gate is about.
	"UploadAttachmentMultipartBody": "multipart; FormValue + ids.Parse already refuses an absent part as a 422",
	// Not a request body either: the ask as it is SERVED. Every path that
	// mentions it does so under `responses`, and the writes decode
	// IntroRequestInput / IntroRequestDecisionInput / IntroRequestCompleteInput /
	// IntroRequestCancelInput instead — none of which declares a required id the
	// caller could omit. Its ids are the row's own, written by the store from the
	// authenticated principal, so no absent key can become a zero UUID reaching a
	// lookup. Waived for the reason DataSubjectRequest is: the name heuristic
	// cannot tell a served entity from a body.
	"IntroRequest": "not a request body — the ask as served; every reference is a response, and the writes decode the *Input types",
	// Served by the registry: the handler passes the raw body to
	// Registry.Invoke, which refuses an absent required argument by name.
	"ProgressDealRequest": "registry-served; never decoded into this type, and Invoke refuses an absent to_stage_id by name",
	// Served by the registry for both readiness verbs, as ProgressDealRequest is.
	"CreateWhatsAppConnectionRequest": "the store refuses a zero readerTeamId with a ReaderTeamError, a 422 naming the field, before it seals anything",
	"CompleteWhatsAppSignupRequest":   "the store refuses a zero readerTeamId with a ReaderTeamError, a 422 naming the field, before it writes or subscribes anything",
	"CreateZaloOAConnectionRequest":   "the store refuses a zero readerTeamId with a ReaderTeamError, a 422 naming the field, before it seals anything",
	"MeetingReadyRequest":             "registry-served; never decoded into this type, and Invoke refuses an absent activity_id by name",
	"FileAttachmentOnContractRequest": "FileAttachmentOnContract refuses a zero contract_id as a 422 naming the field, before any lookup",
})

func TestEveryContractBodyWithARequiredIDIsAccountedFor(t *testing.T) {
	t.Parallel()
	bodies := contractBodiesWithARequiredID(t)
	if len(bodies) == 0 {
		t.Fatalf("no request body in %s declares a required non-pointer UUID — the walk is reading "+
			"the wrong shape", generatedContract)
	}
	// Registered only past the vacuity guard: on that Fatal every entry would
	// report as unmatched, burying the one failure that explains all of them.
	defer unguardedRequiredIDBodies.AssertAllMatched(t)

	names := make([]string, 0, len(bodies))
	for name := range bodies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if probedRequiredIDBodies[name] || unguardedRequiredIDBodies.Waived(t, name) {
			continue
		}
		t.Errorf("%s declares required id(s) %v and is neither probed nor waived. An absent key "+
			"decodes to the zero UUID with no error, so it reaches a lookup that matches nothing and "+
			"the caller is told a record it never named does not exist. Guard it in the mapping both "+
			"transports share and probe it, or add it to unguardedRequiredIDBodies with a reason.",
			name, bodies[name])
	}
	// A stale entry is a failure: it would outlive the thing it describes and
	// make the gap look different from what it is.
	for name := range probedRequiredIDBodies {
		if _, still := bodies[name]; !still {
			t.Errorf("probedRequiredIDBodies names %s, which no longer declares a required "+
				"non-pointer UUID — drop the entry", name)
		}
	}
}

// contractBodiesWithARequiredID maps each generated request-body type to the wire
// names of its required (non-pointer) UUID fields.
//
// Non-pointer IS the generator's spelling of "required", which is what makes the
// set derivable. A pointer field is optional and absent means absent, so it
// carries none of this hazard.
func contractBodiesWithARequiredID(t *testing.T) map[string][]string {
	t.Helper()
	file, err := gatekit.ParseFile(generatedContract, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", generatedContract, err)
	}
	out := map[string][]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok {
			return true
		}
		structType, isStruct := spec.Type.(*ast.StructType)
		if !isStruct || !isRequestBodyName(spec.Name.Name) {
			return true
		}
		var required []string
		for _, field := range structType.Fields.List {
			if !isRequiredUUIDField(field) {
				continue
			}
			if name := jsonFieldName(field); name != "" {
				required = append(required, name)
			}
		}
		if len(required) > 0 {
			sort.Strings(required)
			out[spec.Name.Name] = required
		}
		return true
	})
	return out
}

// isRequestBodyName reports whether a generated type name is a request body.
// The generator's three shapes: a named schema (…Request), an inline JSON body
// (…JSONBody), and a multipart form (…MultipartBody).
func isRequestBodyName(name string) bool {
	return strings.HasSuffix(name, "Request") ||
		strings.HasSuffix(name, "JSONBody") ||
		strings.HasSuffix(name, "MultipartBody")
}

// isRequiredUUIDField reports whether a struct field is a bare (non-pointer)
// openapi_types.UUID.
func isRequiredUUIDField(field *ast.Field) bool {
	sel, ok := field.Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "UUID" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "openapi_types"
}

// jsonFieldName reports the wire name a field's json tag binds.
func jsonFieldName(field *ast.Field) string {
	if field.Tag == nil {
		return ""
	}
	tag := strings.Trim(field.Tag.Value, "`")
	marker := `json:"`
	_, after, ok := strings.Cut(tag, marker)
	if !ok {
		return ""
	}
	rest := after
	value := rest[:strings.IndexByte(rest, '"')]
	name, _, _ := strings.Cut(value, ",")
	if name == "-" {
		return ""
	}
	return name
}
