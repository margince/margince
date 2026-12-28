// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// What create_record and update_record accept, per record_type: the shapes the
// two tools are gated on, and the refusal a key outside them earns.
//
// Without them the `fields` argument is an opaque object and the only way to
// learn a name is to guess and read the error: a real session spent three
// round-trips discovering name → display_name for a company and then
// display_name → full_name for a contact, and never did find that a contact's
// company is not a field at all. A tool surface that requires trial and
// error to use is a tool surface that will be used wrongly.
//
// The names are REFLECTED off the generated contract structs rather than
// listed here, because a hand-copied list is a second source of truth that
// drifts the moment crm.yaml changes — and it would drift silently, in a
// description no test reads. internal/contracts is generated from crm.yaml, so
// reflecting off it means the tool refuses exactly what the decoder refuses.
//
// The shapes themselves are PUBLISHED rather than recited into the two tools'
// input schemas — see recordfieldsdoc.go, which renders them as a document and
// says why the tools name it instead of carrying it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	relationshipsapi "github.com/margince/margince/backend/internal/contracts/relationships"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// createShapes and updateShapes bind each record_type to the crm.yaml body its
// writes decode into. The keys are the seam's EntityType vocabulary, not
// re-spelled literals: record_type IS that vocabulary, and a tool describing a
// type the seam does not serve would be describing nothing.
var (
	createShapes = map[datasource.EntityType]reflect.Type{
		datasource.EntityContact:       reflect.TypeFor[contactsapi.CreateContactRequest](),
		datasource.EntityCompany:       reflect.TypeFor[companiesapi.CreateCompanyRequest](),
		datasource.EntityDeal:          reflect.TypeFor[dealsapi.CreateDealRequest](),
		datasource.EntityLead:          reflect.TypeFor[leadsapi.CreateLeadRequest](),
		datasource.EntityActivity:      reflect.TypeFor[activitiesapi.CreateActivityRequest](),
		datasource.EntityProject:       reflect.TypeFor[projectsapi.CreateProjectRequest](),
		datasource.EntityRelationship:  reflect.TypeFor[relationshipsapi.CreateRelationshipRequest](),
		datasource.EntityProduct:       reflect.TypeFor[offersapi.CreateProductRequest](),
		datasource.EntityOfferTemplate: reflect.TypeFor[offersapi.CreateOfferTemplateRequest](),
		datasource.EntityOffer:         reflect.TypeFor[offersapi.CreateOfferRequest](),
		datasource.EntityDealRoom:      reflect.TypeFor[dealsapi.CreateDealRoomRequest](),
	}
	// An activity patch cannot reach its LINKS: UpdateActivityRequest declares
	// no link field, so this list has none to describe. A relationship patch
	// cannot reach its ENDPOINTS for the same structural reason and a stronger
	// domain one — an edge's ends are what it IS, so moving one is an archive
	// plus a new edge, never an update.
	updateShapes = map[datasource.EntityType]reflect.Type{
		datasource.EntityContact:       reflect.TypeFor[contactsapi.UpdateContactRequest](),
		datasource.EntityCompany:       reflect.TypeFor[companiesapi.UpdateCompanyRequest](),
		datasource.EntityDeal:          reflect.TypeFor[dealsapi.UpdateDealRequest](),
		datasource.EntityLead:          reflect.TypeFor[leadsapi.UpdateLeadRequest](),
		datasource.EntityActivity:      reflect.TypeFor[activitiesapi.UpdateActivityRequest](),
		datasource.EntityProject:       reflect.TypeFor[projectsapi.UpdateProjectRequest](),
		datasource.EntityRelationship:  reflect.TypeFor[relationshipsapi.UpdateRelationshipRequest](),
		datasource.EntityProduct:       reflect.TypeFor[offersapi.UpdateProductRequest](),
		datasource.EntityOfferTemplate: reflect.TypeFor[offersapi.UpdateOfferTemplateRequest](),
		datasource.EntityOffer:         reflect.TypeFor[offersapi.UpdateOfferRequest](),
	}
)

// recordFieldsUnkeyed is why create_record's and update_record's `fields`
// declares no keys: they are the named record type's own, including the
// workspace's custom fields, and the per-type vocabulary is published as a
// document (recordfieldsdoc.go) rather than recited into every listing.
//
// A function rather than a shared map, so a spec one tool hands out cannot
// write through to the other's.
func recordFieldsUnkeyed() map[string]string {
	return map[string]string{
		"$.fields": "fields is keyed by the record type's own field names, custom fields included",
	}
}

// contractFieldNames reports the wire field names a contract body accepts, in
// a stable order. It reads json tags, so it sees exactly what the decoder
// binds: the AdditionalProperties catch-all (`json:"-"`) is not a field name
// and is described separately, since its accepted keys are per-workspace.
func contractFieldNames(t reflect.Type) []string {
	names := make([]string, 0, t.NumField())
	for field := range t.Fields() {
		tag := field.Tag.Get("json")
		name := tag
		if before, _, ok := strings.Cut(tag, ","); ok {
			name = before
		}
		if name == "" || name == "-" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// acceptedFieldNames is what a write's fields may name, sorted: the contract
// body's own fields less the ones this surface withholds. The parent ids its
// route carries in its path count too.
func acceptedFieldNames(shape reflect.Type, parents, withheld []string) []string {
	names := slices.DeleteFunc(contractFieldNames(shape), func(name string) bool {
		return slices.Contains(withheld, name)
	})
	names = append(names, parents...)
	sort.Strings(names)
	return names
}

// recordFieldsDescription is the `fields` description both write tools carry.
//
// It NAMES the vocabulary rather than reciting it. Reciting it cost 18% of the
// whole tool listing — every record type's shape and every advisory, in two
// tools, held by every client on every session and re-sent on every step of
// every Surface-B run — to answer a question one call asks once. The document is
// the same text, published at RecordFieldsURI, and margince://schema/query
// already establishes that a vocabulary belongs there.
//
// What stays is what a caller needs BEFORE it can decide to go and read: that
// the document exists, and what happens to a key this tool does not know. The
// second half is why the first is safe — rejectUnknownFields refuses by name and
// answers with the whole accepted list, so a caller that writes without reading
// is corrected rather than left to guess again.
//
// It NAMES the document rather than ordering a read, and that difference is
// measured rather than stylistic. Phrased as an instruction — "Read <uri>
// first" — a weak binding obeyed it eagerly: ministral spent its one graded turn
// fetching the vocabulary in scenarios with no write coming at all, including
// ones whose right answer was to stop.
//
// It says a wrong guess is REFUSED, and deliberately does not say how many calls
// recovering takes. Unknown-key and shape validation are separate gates and
// neither reports more than one fault, so two distinct mistakes cost two calls —
// a UAT run proved exactly that. Promising one would be a sentence a caller can
// disprove, which costs more than the silence it replaced.
const recordFieldsDescription = "The crm.yaml body for the record_type. The fields each " +
	"record_type takes, which of them are REQUIRED, and their shapes are published at " +
	RecordFieldsURI + ", and answered by describe_record_fields. That document, not this " +
	"description, is what says what a write may name. An extra key must be cf_<slug> for a " +
	"custom field; any other key is refused BY NAME " +
	"and never dropped in silence, so a wrong guess is answered with the vocabulary rather than lost. " +
	"An rfc3339 value carries Z or the offset the user gave. " +
	"Any field holding a sentence (a description, a summary, a note) is written in whoami's " +
	"prose_language, whatever language this conversation is in."

// rejectUnknownFields refuses a `fields` payload carrying keys the record type
// cannot store, naming them and the ones it accepts.
//
// The provider's decode refuses the same keys, so no door drops one. This check
// runs first to answer with the record type's vocabulary. A cf_ key passes:
// whether that field is active is the store's question.
func rejectUnknownFields(shapes writeShapes, recordType string, fields json.RawMessage) error {
	shape, ok := shapes.types[datasource.EntityType(recordType)]
	if !ok {
		// An unknown record_type is the provider's refusal to make, and it
		// names the served vocabulary when it does.
		return nil
	}
	var submitted map[string]json.RawMessage
	if err := json.Unmarshal(fields, &submitted); err != nil {
		// `fields` is a JSON object in every record type's contract, so a
		// payload that is not one is the caller's mistake and says so here —
		// carrying the decoder's own words rather than discarding them.
		return &BadArgsError{Field: fieldsArg, Cause: fmt.Errorf("fields must be a JSON object: %w", err)}
	}
	// A literal null decodes into a nil map with NO error and therefore no
	// unknown keys, so it would pass this check and reach the provider as a
	// write carrying no fields at all.
	if submitted == nil {
		return &BadArgsError{Field: fieldsArg, Cause: errors.New("fields must be a JSON object, not null")}
	}
	accepted := make(map[string]struct{})
	for _, name := range acceptedFieldNames(shape, shapes.parents[recordType], shapes.withheld[recordType]) {
		accepted[name] = struct{}{}
	}
	var unknown []string
	for key := range submitted {
		if _, ok := accepted[key]; ok || datasource.IsCustomFieldKey(key) {
			continue
		}
		unknown = append(unknown, key)
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	// Split along PROVENANCE, not along sentence structure: the refused keys are
	// the caller's own text and ride in Cause, where the echo bound applies, while
	// the accepted list is reflected off the contract and rides in Guidance, which
	// is not bounded. Bounded together, one long unknown key consumes the whole
	// budget and cuts the accepted list mid-word — deleting the actionable half of
	// a message whose reader has just proved it does not know the vocabulary.
	//
	// The claim is about this tool's VOCABULARY, never about what the record can
	// store: an activity stores links, so "cannot store links" would be false and
	// would send the caller looking for the wrong fix.
	return &BadArgsError{
		// The argument the caller must change is `fields` — not one of the
		// unknown KEYS inside it, which are not contract fields at all and
		// which a client cannot look up. A refusal naming a key the schema does
		// not have points at nothing.
		Field: fieldsArg,
		Cause: fmt.Errorf("%s does not accept %s", recordType, strings.Join(unknown, ", ")),
		Guidance: "accepts " + shapes.acceptedBy(recordType, shape) +
			" (or cf_<slug> for an active custom field)",
	}
}

// The example is UTC: a model copies an example's offset, and a fixed one
// filed day-only entries at noon in a zone nobody named. The rule also sits
// on required arguments, so it never says to leave a value out.
const timestampRule = "RFC 3339 WITH Z or the user's offset (…T14:35:00Z); never invent an hour or offset."

// timestampNote is appended to every date-time argument the tool surface
// takes. "format": "date-time" is RFC 3339, which REQUIRES a zone offset — but
// a model reading the bare format keyword writes a local wall-clock time, and
// the decoder then refuses a value that looks correct. Two failed calls were
// spent on exactly that before the reason was visible, so the requirement is
// stated where it is read rather than left implied by a keyword.
const timestampNote = `,"description":"` + timestampRule + `"`

// windowRule is the rule for a time the model must choose, such as a search
// window or a slot to book. The model picks that hour, so only the offset is
// fixed.
const windowRule = "RFC 3339 WITH Z or the user's offset (…T14:35:00Z); never invent an offset."

const windowNote = `,"description":"` + windowRule + `"`

// pastDayNeedsATime is the activity-write sentence for a day named without an
// hour. An omitted occurred_at is the call's own moment; the server dates a day.
// meetingStatusRule is the sentence create_record and update_record carry about
// an activity's meeting_status. log_activity says it on the field itself, where
// it costs the tool's window less.
const meetingStatusRule = ` Set meeting_status held only when the user says the meeting took place.`

const pastDayNeedsATime = ` No occurred_at means now; a past day with no time: its date, occurred_precision "day".`

// argumentSchemaFor is schemaFor for a tool ARGUMENT. Every date-time member
// it derives carries `rule`, like a hand-written one. A result schema has no
// use for it.
func argumentSchemaFor[T any](rule string) json.RawMessage {
	return describedSchema[T]("", rule)
}

func noteTimestamps(node *jsonSchema, rule string) {
	if node == nil {
		return
	}
	if node.Format == formatDateTime && node.Description == "" {
		node.Description = rule
	}
	for _, member := range node.Properties {
		noteTimestamps(member, rule)
	}
	noteTimestamps(node.Items, rule)
	if node.AdditionalProperties != nil {
		noteTimestamps(node.AdditionalProperties.Schema, rule)
	}
}

// proseLanguageNote is the description on every argument that stores a
// sentence a colleague will later read.
//
// The surface used to say nothing here, and a model with no instruction infers
// a language from whatever context it has — a workspace named in German, a
// Berlin timezone, records somebody else wrote — so an entirely English
// conversation produced German notes in an English workspace. whoami answers
// the language, but only a caller that thinks to ask; the schema is read on
// every call, which is why the instruction lives here too.
//
// It names no language itself. These specs are compiled once and served to
// every installation, so the value is whoami's to resolve per caller and this
// text's job is to send the model there.
//
// Two lines rather than one repeated: every byte here is re-sent on every step
// of every Surface-B run and held by every client for a whole session, and the
// same forty words twice made log_activity the second most expensive tool on
// the surface. The second field names the first instead of restating it.
const proseLanguageNote = `"Prose a colleague reads. Write it in whoami's prose_language, whatever language this conversation is in; do not translate names or quoted text."`

// proseLanguageSeeSubject points a second prose argument at the rule above
// rather than paying for it twice.
const proseLanguageSeeSubject = `"Prose a colleague reads. Same language rule as subject."`

// stageIDNote is appended to every stage-id argument the tool surface takes.
// Two tools declared it as a bare format:uuid, which named the requirement
// without making it obtainable: the id lives in pipeline configuration, and
// until list_pipelines existed nothing on this surface yielded one. Saying where
// it comes from is the difference between a correct refusal and a dead end. The
// semantic half is here because it is what decides the tier — a caller that
// picks a stage without reading it cannot tell an immediate move from one that
// will wait on a human.
const stageIDNote = `,"description":"The target stage, by id. Obtain it from ` + pipelinesSource + `, since a deal you have read carries only the stage it is already IN. That stage's semantic decides what happens next: open executes immediately, won or lost is staged for a human's approval."`

// jsonString renders s as a JSON string literal so a description built at init
// time can be spliced into a hand-written schema literal safely.
//
// strconv.Quote, not json.Marshal, because it cannot fail: this runs while a
// tool spec is being built, where there is no error to return and nothing
// honest to degrade to. Go and JSON string quoting agree on every character
// these descriptions contain; they diverge only on control characters (Go emits
// \x1b, which JSON rejects), and TestDescriptionsCarryNoControlCharacters
// forbids those rather than leaving the difference to chance.
func jsonString(s string) string {
	return strconv.Quote(s)
}

// UpdatableFields reports the wire field names a patch of recordType may carry,
// and whether this surface serves that type at all. It reads updateShapes, so a
// caller asking "could a restore write this key back?" is asking the same
// question the write tool answers when it refuses an unknown field — one shape,
// not a second list that drifts from it.
func UpdatableFields(recordType datasource.EntityType) ([]string, bool) {
	shape, served := updateShapes[recordType]
	if !served {
		return nil, false
	}
	return contractFieldNames(shape), true
}

// fieldsArg is the argument name every refusal above blames, as the contract
// spells it: the payload is `fields` on both the create and the patch shape.
const fieldsArg = "fields"

// writeShapes pairs the reflected types a decoder binds against with the
// rendered shape a refusal hands back, so the two halves of "what this record
// type accepts" cannot be looked up from different places and disagree.
type writeShapes struct {
	types map[datasource.EntityType]reflect.Type
	// rendered is gen-recordfields' own line for each record type: every field
	// with its JSON type, its closed vocabulary where it has one, and a `?` on
	// the ones the body may omit.
	rendered map[string]string
	// parents are the parent ids a create names among its fields, which its
	// REST route carries in its path.
	parents map[string][]string
	// withheld are body fields the REST route takes and this tool refuses.
	withheld map[string][]string
}

var (
	createWriteShapes = writeShapes{
		types: createShapes, rendered: createRecordShapes, parents: createParentFields, withheld: createWithheldFields,
	}
	updateWriteShapes = writeShapes{types: updateShapes, rendered: updateRecordShapes}
)

// acceptedBy renders what this record type accepts, for a caller that has just
// proved it does not know.
//
// THE SHAPE, not the names. A bare name list answers the question the caller
// already half-knew and leaves the next two refusals in place: a measured run
// was told `company` accepts `domains`, sent `["example.test"]`, was
// refused for an array of strings, and then had to be told the item shape; a
// second was told `relationship` accepts `kind` only after omitting it. Every
// one of those facts is in gen-recordfields' line, which the tool DESCRIPTION
// deliberately does not recite because reciting it there cost 18% of the whole
// listing on every call. A refusal is paid only when it happens, and it is
// paid by the caller who needs it.
//
// Falls back to the names when a record type has no rendered line — a shape the
// generator did not reach is still a vocabulary this caller is owed.
func (w writeShapes) acceptedBy(recordType string, shape reflect.Type) string {
	if rendered, ok := w.rendered[recordType]; ok && rendered != "" {
		return rendered
	}
	return strings.Join(contractFieldNames(shape), ", ")
}

// CreateParents names the parent ids create_record takes among a record
// type's fields, which its REST route carries in its path.
func CreateParents(recordType string) []string {
	return slices.Clone(createParentFields[recordType])
}
