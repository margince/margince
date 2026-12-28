// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package customfields

// A custom field this engine accepts must be one the wire can actually carry.
//
// A cf_* value travels in the contract schema's additionalProperties bag. A
// target whose shapes have none accepts the field and drops every value on read.
// The PROPERTY is derived (reflection over the generated contract structs); only
// the object → shape pairing is written down, and a member missing from that
// pairing fails rather than being skipped.

import (
	"reflect"
	"testing"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	contractsapi "github.com/margince/margince/backend/internal/contracts/contracts"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	relationshipsapi "github.com/margince/margince/backend/internal/contracts/relationships"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// carriageShapes binds each object to the contract types a cf_* value has to
// survive: the body it is WRITTEN in and the schema it is READ back from. Both,
// because carriage on only one half is the shape of the activity defect —
// accepted on the way in, gone on the way out.
var carriageShapes = map[string]struct{ create, read reflect.Type }{
	string(datasource.EntityContact): {
		reflect.TypeFor[contactsapi.CreateContactRequest](), reflect.TypeFor[commonapi.Contact](),
	},
	string(datasource.EntityCompany): {
		reflect.TypeFor[companiesapi.CreateCompanyRequest](), reflect.TypeFor[companiesapi.Company](),
	},
	string(datasource.EntityDeal): {
		reflect.TypeFor[dealsapi.CreateDealRequest](), reflect.TypeFor[commonapi.Deal](),
	},
	string(datasource.EntityLead): {
		reflect.TypeFor[leadsapi.CreateLeadRequest](), reflect.TypeFor[commonapi.Lead](),
	},
	string(datasource.EntityProject): {
		reflect.TypeFor[projectsapi.CreateProjectRequest](), reflect.TypeFor[projectsapi.Project](),
	},
	string(datasource.EntityActivity): {
		reflect.TypeFor[activitiesapi.CreateActivityRequest](), reflect.TypeFor[commonapi.Activity](),
	},
	string(fieldcatalog.TargetContract): {
		reflect.TypeFor[contractsapi.CreateContractRequest](), reflect.TypeFor[commonapi.Contract](),
	},
	// The exclusion, carried here so the assertion below can state why it is
	// excluded rather than assert an absence from FieldObjects.
	string(datasource.EntityRelationship): {
		reflect.TypeFor[relationshipsapi.CreateRelationshipRequest](), reflect.TypeFor[commonapi.Relationship](),
	},
}

// carriesCustomFieldValues reports whether a generated contract struct declares
// the additionalProperties catch-all a cf_* key travels in. oapi-codegen renders
// it as a map field tagged `json:"-"`, populated by the type's own
// marshal/unmarshal — so its presence is exactly the question "can this shape
// hold a key the schema does not name".
func carriesCustomFieldValues(t reflect.Type) bool {
	field, ok := t.FieldByName("AdditionalProperties")
	return ok && field.Type.Kind() == reflect.Map
}

func TestEveryFieldObjectCarriesItsValuesOnTheWire(t *testing.T) {
	for _, object := range FieldObjects {
		shapes, paired := carriageShapes[object]
		if !paired {
			t.Errorf("FieldObjects names %q and carriageShapes has no entry for it, so this gate "+
				"skipped the one member it could not check. Add the pair.", object)
			continue
		}
		for label, shape := range map[string]reflect.Type{"create": shapes.create, "read": shapes.read} {
			if !carriesCustomFieldValues(shape) {
				t.Errorf("object %q is a custom-field target but its %s shape %s declares no "+
					"additionalProperties — a value written there cannot be carried, so the field "+
					"would be creatable and never served", object, label, shape.Name())
			}
		}
	}
}

// The exclusion is excluded for a REASON, and the reason is checkable. When
// upstream gives its shapes carriage, this goes red and says so.
func TestTheExcludedObjectsStillLackTheCarriageThatWouldAdmitThem(t *testing.T) {
	admitted := map[string]bool{}
	for _, object := range FieldObjects {
		admitted[object] = true
	}
	for _, object := range []string{string(datasource.EntityRelationship)} {
		if admitted[object] {
			continue // it is a target now; the gate above governs it
		}
		shapes := carriageShapes[object]
		if carriesCustomFieldValues(shapes.create) && carriesCustomFieldValues(shapes.read) {
			t.Errorf("%q is excluded from FieldObjects for want of wire carriage, and both its "+
				"contract shapes now declare additionalProperties. The reason for the exclusion has "+
				"expired: either wire the store's cf_* columns and admit it, or restate why it stays "+
				"out. For relationship, the privacy question comes first — an edge is excluded from "+
				"piiTables on the premise that its columns are a closed set of business facts.", object)
		}
	}
}

// FieldObjects is no longer the CHECK's set, and that is deliberate: the catalog
// CHECK (migrations/core/0171) is WIDER. This pins the direction of that
// difference, because the safe asymmetry is only one way round — this engine is
// the table's sole writer, so an allowlist narrower than the CHECK refuses
// cleanly, while one wider than the CHECK would fail at INSERT with a
// constraint violation no caller can act on.
func TestEveryFieldObjectIsSpelledTheWayTheCatalogCheckSpellsIt(t *testing.T) {
	// The CHECK's vocabulary is the field-catalog TARGET set, which is wider
	// than datasource.EntityType and deliberately separate from it: a target is
	// something a field may hang off, while an EntityType is something a record
	// provider can be asked about, and Contract is the first member that is the
	// former without being the latter. Asking EntityType here would refuse a
	// spelling the CHECK admits, which is the wrong direction — the safety this
	// test holds is that the allowlist never exceeds what the database accepts.
	vocabulary := map[string]bool{}
	for _, target := range fieldcatalog.Targets() {
		vocabulary[string(target)] = true
	}
	for _, object := range FieldObjects {
		if !vocabulary[object] {
			t.Errorf("FieldObjects names %q, which is not in the entity vocabulary the "+
				"custom_field.object CHECK mirrors — a field for it would be refused by the "+
				"database at INSERT, after the ALTER had already run", object)
		}
	}
}
