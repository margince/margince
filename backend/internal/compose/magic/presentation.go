// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

// Which changed fields a reader is shown, and how each value is read.
//
// An audit image holds every column a write touched, including internal state.
// A record type a reader edits shows only fields the reader can name. Those are
// its update request's fields, custom fields, declared stored columns, and
// hand-built audit keys the History tab labels. A new column stays hidden, and
// backend/gates/magicfieldcensus_test.go fails until someone classifies it.

import (
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// fieldReading says how a reader reads one field's stored value. A zero kind
// is a value with no printable form, such as an address object.
type fieldReading struct {
	kind      commonapi.MagicFieldChangeType
	precision commonapi.MagicFieldChangePrecision
}

// recordUpdateRequests are the contract bodies a reader edits each record type
// with. Their properties are the fields a reader already knows by name.
var recordUpdateRequests = map[string]reflect.Type{
	typeContact:  reflect.TypeFor[contactsapi.UpdateContactRequest](),
	typeCompany:  reflect.TypeFor[companiesapi.UpdateCompanyRequest](),
	typeDeal:     reflect.TypeFor[dealsapi.UpdateDealRequest](),
	typeLead:     reflect.TypeFor[leadsapi.UpdateLeadRequest](),
	typeProject:  reflect.TypeFor[projectsapi.UpdateProjectRequest](),
	typeActivity: reflect.TypeFor[activitiesapi.UpdateActivityRequest](),
}

// storedColumns are columns no update request names that a reader still
// understands. A deal changes stage through its own route. A probability figure
// is stored apart from who set it. A lead's profile link is set on capture.
var storedColumns = map[string]map[string]fieldReading{
	typeDeal: {
		"stage_id":                 {kind: commonapi.MagicFieldChangeTypeStage},
		"win_probability_override": {kind: commonapi.MagicFieldChangeTypeNumber},
	},
	typeLead: {"linkedin_url": {kind: commonapi.MagicFieldChangeTypeText}},
}

// memberColumns name a seat. Their values are labelled with the member's name.
var memberColumns = map[string]bool{"owner_id": true, "assignee_id": true}

// presentedFields is each governed type's readable fields, derived once.
var presentedFields = derivePresentedFields()

func derivePresentedFields() map[string]map[string]fieldReading {
	out := make(map[string]map[string]fieldReading, len(recordUpdateRequests))
	for entityType, request := range recordUpdateRequests {
		fields := map[string]fieldReading{}
		for field := range request.Fields() {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			fields[name] = readingOfType(name, field.Type)
		}
		maps.Copy(fields, storedColumns[entityType])
		out[entityType] = fields
	}
	return out
}

var (
	dateType  = reflect.TypeFor[openapi_types.Date]()
	instant   = reflect.TypeFor[time.Time]()
	uuidType  = reflect.TypeFor[openapi_types.UUID]()
	plainText = reflect.TypeFor[string]()
	// contractTree holds one package per tag, and an enum lives in the tag
	// that uses it, so any package under it counts as the contract.
	contractTree = path.Dir(reflect.TypeFor[commonapi.MagicFieldChange]().PkgPath()) + "/"
)

// timeReadings are the two calendar types a request property can carry.
var timeReadings = map[reflect.Type]fieldReading{
	dateType: {kind: commonapi.MagicFieldChangeTypeDate, precision: commonapi.MagicFieldChangePrecisionDay},
	instant:  {kind: commonapi.MagicFieldChangeTypeDate, precision: commonapi.MagicFieldChangePrecisionInstant},
}

// readingOfType reads a request property's Go type. An enum is a string type the
// contract package defines; any other named string, such as an email, is text.
func readingOfType(name string, t reflect.Type) fieldReading {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if reading, ok := timeReadings[t]; ok {
		return reading
	}
	switch {
	case strings.HasSuffix(name, values.MinorAmountSuffix) && t.Kind() == reflect.Int64:
		return fieldReading{kind: commonapi.MagicFieldChangeTypeMoney}
	case t == uuidType && memberColumns[name]:
		return fieldReading{kind: commonapi.MagicFieldChangeTypeMember}
	case t == uuidType:
		return fieldReading{kind: commonapi.MagicFieldChangeTypeReference}
	case t.Kind() == reflect.Bool:
		return fieldReading{kind: commonapi.MagicFieldChangeTypeBoolean}
	case t.Kind() >= reflect.Int && t.Kind() <= reflect.Int64:
		return fieldReading{kind: commonapi.MagicFieldChangeTypeNumber}
	case t.Kind() == reflect.String && t != plainText && strings.HasPrefix(t.PkgPath(), contractTree):
		return fieldReading{kind: commonapi.MagicFieldChangeTypeEnum}
	case t.Kind() == reflect.String:
		return fieldReading{kind: commonapi.MagicFieldChangeTypeText}
	}
	return fieldReading{}
}

// presentedField answers whether a reader is shown a change to key on a record
// of entityType. A type no update request governs keeps the deny-list.
func presentedField(entityType, key string) bool {
	if bookkeepingFields[key] || evidenceKeys[key] {
		return false
	}
	fields, governed := presentedFields[entityType]
	if !governed {
		return true
	}
	if _, readable := fields[key]; readable || strings.HasPrefix(key, datasource.CustomFieldPrefix) {
		return true
	}
	return syntheticAuditFields[key] && !DeclaredInternal(entityType, key)
}

// readingFor is how a presented field's value is read; zero when the server
// declares no reading, as for a custom field.
func readingFor(entityType, key string) fieldReading {
	return presentedFields[entityType][key]
}

// PresentsField is presentedField for the census gate.
func PresentsField(entityType, key string) bool { return presentedField(entityType, key) }

// ReadingOf names the kind a presented field is read as, "" for none. The
// census gate checks it against the catalog's foreign keys.
func ReadingOf(entityType, key string) string { return string(readingFor(entityType, key).kind) }

// GovernedRecordTypes are the record types the allowlist applies to, each also
// its table's name.
func GovernedRecordTypes() []string {
	out := make([]string, 0, len(recordUpdateRequests))
	for entityType := range recordUpdateRequests {
		out = append(out, entityType)
	}
	slices.Sort(out)
	return out
}

// DeclaredInternal answers whether a column is classified as internal, so it
// is never shown.
func DeclaredInternal(entityType, column string) bool {
	return internalColumns[entityType][column] || sharedInternalColumns[column] ||
		bookkeepingFields[column] || evidenceKeys[column]
}

// InternalColumnDeclarations is the per-type internal classification, for the
// census to find a declaration that names no column.
func InternalColumnDeclarations() map[string][]string {
	out := map[string][]string{}
	for entityType, columns := range internalColumns {
		for column := range columns {
			out[entityType] = append(out[entityType], column)
		}
	}
	return out
}

// SyntheticAuditFields are the hand-built audit keys the History tab labels,
// for the gate that holds them equal to the frontend's map.
func SyntheticAuditFields() []string {
	out := make([]string, 0, len(syntheticAuditFields))
	for key := range syntheticAuditFields {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}
