// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package project360

import (
	"reflect"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
)

// PrincipalAttribution mirrors the attribution fields of AuditHistoryEntry.
// It has the same JSON names, Go types and actor kinds, so one frontend helper
// reads both.
func TestPrincipalAttributionMirrorsTheAuditHistoryEntry(t *testing.T) {
	audit := reflect.TypeFor[complianceapi.AuditHistoryEntry]()
	for field := range reflect.TypeFor[commonapi.PrincipalAttribution]().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		var twin *reflect.StructField
		for candidate := range audit.Fields() {
			if strings.Split(candidate.Tag.Get("json"), ",")[0] == name {
				twin = &candidate
			}
		}
		if twin == nil {
			t.Errorf("AuditHistoryEntry has no field %q", name)
			continue
		}
		if name == "actor_type" {
			continue
		}
		if field.Type != twin.Type {
			t.Errorf("%s is %s here and %s on AuditHistoryEntry", name, field.Type, twin.Type)
		}
	}
	kinds := func(values ...string) string { return strings.Join(values, ",") }
	got := kinds(string(commonapi.PrincipalAttributionActorTypeAgent), string(commonapi.PrincipalAttributionActorTypeBuyer),
		string(commonapi.PrincipalAttributionActorTypeConnector), string(commonapi.PrincipalAttributionActorTypeHuman),
		string(commonapi.PrincipalAttributionActorTypeSystem))
	want := kinds(string(complianceapi.AuditHistoryEntryActorTypeAgent), string(complianceapi.AuditHistoryEntryActorTypeBuyer),
		string(complianceapi.AuditHistoryEntryActorTypeConnector), string(complianceapi.AuditHistoryEntryActorTypeHuman),
		string(complianceapi.AuditHistoryEntryActorTypeSystem))
	if got != want {
		t.Errorf("actor kinds %s differ from AuditHistoryEntry's %s", got, want)
	}
}
