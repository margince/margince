// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Under internal/, absent text, optional UUIDs and store pages are mapped by one shared form.
// Each other copy is waived by name. The census misses a method, a function literal, a
// generic, and a body spelled another way.

import (
	"go/ast"
	"go/printer"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const optionalPackage = "internal/shared/kernel/optional/"

const (
	useOrEmpty  = "optional.OrEmpty"
	useNonEmpty = "optional.NonEmpty"
	useUUIDCast = "(*openapi_types.UUID)(id), which keeps nil, or the same cast to *ids.UUID"
	usePageInfo = "storekit.Page.PageInfo"
)

const (
	contractUUIDPkg = "github.com/oapi-codegen/runtime/types"
	commonAPIPkg    = modulePath + "/internal/contracts/common"
	kernelIDsPkg    = modulePath + "/internal/shared/kernel/ids"
	storePagePkg    = modulePath + "/internal/platform/database/storekit"
)

var mappingHelperScope = gatekit.Scope{
	Roots:   []string{"internal"},
	Subject: func(_ string, file *ast.File) bool { return len(mappingHelpers(file)) > 0 },
}

func TestAMappingHelperIsWrittenOnce(t *testing.T) {
	t.Parallel()
	defer mappingHelperCopies.AssertAllMatched(t)
	home := 0
	for _, parsed := range mappingHelperScope.Files(t) {
		for name, replacement := range mappingHelpers(parsed.File) {
			if strings.HasPrefix(parsed.Path, optionalPackage) {
				home++
				continue
			}
			key := parsed.Path + ":" + name
			if !mappingHelperCopies.Waived(t, key) {
				t.Errorf("%s copies a shared mapping: use %s", key, replacement)
			}
		}
	}
	if home != 2 {
		t.Errorf("%d mapping helpers seen in %s, want OrEmpty and NonEmpty", home, optionalPackage)
	}
}

// mappingHelpers names what replaces each mapping helper file declares, by function name.
func mappingHelpers(file *ast.File) map[string]string {
	found := map[string]string{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || fn.Type.TypeParams != nil ||
			fn.Type.Params.NumFields() != 1 || len(fn.Type.Params.List[0].Names) != 1 || fn.Type.Results.NumFields() != 1 {
			continue
		}
		if replacement := sharedMapping(file, fn); replacement != "" {
			found[fn.Name.Name] = replacement
		}
	}
	return found
}

// textMappings are the bodies that carry a mapping of text, $ standing for the parameter.
var textMappings = []struct {
	replacement, from, to string
	bodies                []string
}{
	{useOrEmpty, "*string", "string", []string{`{ if $ == nil { return "" } return *$ }`, `{ if $ != nil { return *$ } return "" }`}},
	{useNonEmpty, "string", "*string", []string{`{ if $ == "" { return nil } return &$ }`, `{ if $ != "" { return &$ } return nil }`}},
}

func sharedMapping(file *ast.File, fn *ast.FuncDecl) string {
	param := fn.Type.Params.List[0]
	from, to := param.Type, fn.Type.Results.List[0].Type
	switch {
	case callsPackageFunc(file, from, storePagePkg, "Page") && callsPackageFunc(file, to, commonAPIPkg, "PageInfo"):
		return usePageInfo
	case pointsToUUID(file, from, kernelIDsPkg) && pointsToUUID(file, to, contractUUIDPkg),
		pointsToUUID(file, from, contractUUIDPkg) && pointsToUUID(file, to, kernelIDsPkg):
		return useUUIDCast
	}
	body := printedNode(fn.Body)
	for _, text := range textMappings {
		spelled := func(want string) bool { return body == strings.ReplaceAll(want, "$", param.Names[0].Name) }
		if printedNode(from) == text.from && printedNode(to) == text.to && slices.ContainsFunc(text.bodies, spelled) {
			return text.replacement
		}
	}
	return ""
}

func pointsToUUID(file *ast.File, typ ast.Expr, pkg string) bool {
	pointer, ok := typ.(*ast.StarExpr)
	return ok && callsPackageFunc(file, pointer.X, pkg, "UUID")
}

// printedNode is node's source on one line, comments left out.
func printedNode(node ast.Node) string {
	var b strings.Builder
	if err := printer.Fprint(&b, token.NewFileSet(), node); err != nil {
		return err.Error()
	}
	return collapse(b.String())
}

func TestTheMappingHelperCensusSeesACopyUnderAnyName(t *testing.T) {
	t.Parallel()
	const (
		kernel   = `import "` + kernelIDsPkg + `"; `
		contract = `import openapi_types "` + contractUUIDPkg + `"; `
		store    = `import "` + storePagePkg + `"; `
		wire     = `import commonapi "` + commonAPIPkg + `"; `
	)
	for src, want := range map[string]string{
		`func anyName(v *string) string { if v == nil { return "" }; return *v }`:                                  useOrEmpty,
		`func inverse(r *string) string { if r != nil { return *r }; return "" }`:                                  useOrEmpty,
		`func blank(v string) *string { if v == "" { return nil }; return &v }`:                                    useNonEmpty,
		kernel + contract + `func out(id *ids.UUID) *openapi_types.UUID { return nil }`:                            useUUIDCast,
		kernel + contract + `func in(id *openapi_types.UUID) *ids.UUID { return nil }`:                             useUUIDCast,
		`import key "` + kernelIDsPkg + `"; import . "` + contractUUIDPkg + `"; func f(id *key.UUID) *UUID {}`:     useUUIDCast,
		store + wire + `func page(p storekit.Page) commonapi.PageInfo { return commonapi.PageInfo{} }`:             usePageInfo,
		`import sk "` + storePagePkg + `"; import "` + commonAPIPkg + `"; func f(p sk.Page) commonapi.PageInfo {}`: usePageInfo,
		`import ids "example.test/ids"; ` + contract + `func f(id *ids.UUID) *openapi_types.UUID {}`:               "",
		`func shown(v *string) string { if v == nil { return "<nil>" }; return *v }`:                               "",
		`func trimmed(v *string) string { if v == nil { return "" }; return strings.TrimSpace(*v) }`:               "",
		`func (s store) method(v *string) string { if v == nil { return "" }; return *v }`:                         "",
		`func two(v *string, w string) string { if v == nil { return "" }; return *v }`:                            "",
	} {
		got := ""
		for _, replacement := range mappingHelpers(parseGateFixture(t, "package p; "+src)) {
			got = replacement
		}
		if got != want {
			t.Errorf("replacement = %q, want %q for:\n%s", got, want, src)
		}
	}
}

// mappingHelperCopies are the copies left in place, keyed by file and function.
var mappingHelperCopies = gatekit.Waive(map[string]string{
	"internal/compose/approvalinbox.go:decisionReason":                  ownCopy,
	"internal/compose/approvalinbox.go:optionalID":                      ownCopy,
	"internal/compose/attention/handled.go:optionalText":                ownCopy,
	"internal/compose/briefs/briefhandlers.go:nullableText":             ownCopy,
	"internal/compose/briefs/briefhandlers.go:reopenRefToWire":          ownCopy,
	"internal/compose/bulkhandlers.go:bulkOwner":                        ownCopy,
	"internal/compose/bulkskip.go:wireOwner":                            ownCopy,
	"internal/compose/chatsync/deliverypreview.go:optionalPreviewRoot":  ownCopy,
	"internal/compose/company.go:nonEmptyString":                        ownCopy,
	"internal/compose/company360/suggestioncites.go:nonEmpty":           ownCopy,
	"internal/compose/company360/workattention.go:namedOrNobody":        ownCopy,
	"internal/compose/companyscan/write.go:nonEmpty":                    ownCopy,
	"internal/compose/contact360/lasttouch.go:wireActivityID":           ownCopy,
	"internal/compose/contact360/providerclaimfold.go:emptyToNil":       ownCopy,
	"internal/compose/csvimportdraft.go:optionalText":                   ownCopy,
	"internal/compose/csvimportvalidate.go:sentText":                    ownCopy,
	"internal/compose/extcoreread.go:optional":                          ownCopy,
	"internal/compose/extingresscrm.go:nonEmpty":                        ownCopy,
	"internal/compose/handlers_ai_routing.go:optionalString":            ownCopy,
	"internal/compose/handlers_connectorapp.go:sent":                    ownCopy,
	"internal/compose/importwire/issues.go:TextOrAbsent":                ownCopy,
	"internal/compose/integrationsmapping.go:derefString":               ownCopy,
	"internal/compose/magic/watching.go:labelOrNil":                     ownCopy,
	"internal/compose/pipelinetrace/handlers.go:optional":               ownCopy,
	"internal/compose/replydraftmodel.go:stringValue":                   ownCopy,
	"internal/compose/sellerday/facts.go:derefString":                   ownCopy,
	"internal/compose/toolroutes.go:actionOf":                           ownCopy,
	"internal/compose/webformlead/webformlead.go:optional":              ownCopy,
	"internal/compose/weekly/weeklyhandlers.go:nullableText":            ownCopy,
	"internal/compose/weekly/weeklyoutlook.go:derefMeasure":             ownCopy,
	"internal/modules/activities/attachment.go:nullIfEmpty":             ownCopy,
	"internal/modules/activities/attachment.go:uuidOrNil":               ownCopy,
	"internal/modules/activities/audiencerecompute.go:deref":            ownCopy,
	"internal/modules/activities/calendarchange.go:nonEmpty":            ownCopy,
	"internal/modules/activities/extractionactivity.go:ptrOrNil":        ownCopy,
	"internal/modules/activities/kindfields.go:providerOf":              ownCopy,
	"internal/modules/activities/mailassessment.go:nilIfEmpty":          ownCopy,
	"internal/modules/activities/maildraft.go:nullableText":             ownCopy,
	"internal/modules/activities/meetinghistory.go:meetingStatusOrNone": ownCopy,
	"internal/modules/activities/scheduledsenddelivery.go:derefString":  ownCopy,
	"internal/modules/activities/sendattachments.go:orEmpty":            ownCopy,
	"internal/modules/activities/sendcontext.go:legacyPurposeOf":        ownCopy,
	"internal/modules/agents/tools_project360_carry.go:orBlank":         ownCopy,
	"internal/modules/ai/handlers_usage.go:optionalSummary":             ownCopy,
	"internal/modules/approvals/service.go:nullStr":                     ownCopy,
	"internal/modules/assurance/handlers.go:derefString":                ownCopy,
	"internal/modules/automation/handlers_automations.go:wireSetter":    ownCopy,
	"internal/modules/capture/handlers_channel.go:deref":                ownCopy,
	"internal/modules/capture/handlers_channel.go:optionalString":       ownCopy,
	"internal/modules/capture/handlers_channelbusiness.go:optionalUUID": ownCopy,
	"internal/modules/capture/handlers_trace.go:nullableString":         ownCopy,
	"internal/modules/capture/handlers_trace.go:traceUUID":              ownCopy,
	"internal/modules/capture/trace.go:nonEmpty":                        ownCopy,
	"internal/modules/chatlinks/handlers.go:optionalRoot":               ownCopy,
	"internal/modules/chatlinks/messengerwire.go:optionalString":        ownCopy,
	"internal/modules/comms/bounce.go:reasonPtr":                        ownCopy,
	"internal/modules/comms/storecontroller.go:nullableText":            ownCopy,
	"internal/modules/consent/authorizetransmitrecord.go:nullableText":  ownCopy,
	"internal/modules/consent/handlers_notice.go:valueOr":               ownCopy,
	"internal/modules/consent/textversion.go:localeOrNil":               ownCopy,
	"internal/modules/contacts/companysiteread.go:pointerValue":         ownCopy,
	"internal/modules/contacts/enrichment.go:derefOr":                   ownCopy,
	"internal/modules/contacts/ensurechannel.go:emptyToNil":             ownCopy,
	"internal/modules/contacts/ensurerecords.go:nameColumn":             ownCopy,
	"internal/modules/contacts/handlers_employment_import.go:uuidArg":   ownCopy,
	"internal/modules/contacts/legalentitylogo.go:derefString":          ownCopy,
	"internal/modules/contacts/linkedinrenormalize.go:stored":           ownCopy,
	"internal/modules/contacts/promote.go:uuidPtrToIDs":                 ownCopy,
	"internal/modules/contacts/store.go:deref":                          ownCopy,
	"internal/modules/contacts/store.go:uuidPtr":                        ownCopy,
	"internal/modules/deals/maincontact.go:wireSeatRole":                ownCopy,
	"internal/modules/deals/offer_issuer.go:languageOf":                 ownCopy,
	"internal/modules/deals/offer_pdf.go:pdfOfferText":                  ownCopy,
	"internal/modules/deals/store.go:uuidPtr":                           ownCopy,
	"internal/modules/finance/mirror.go:nullable":                       ownCopy,
	"internal/modules/forecasting/handlers_wire.go:derefString":         ownCopy,
	"internal/modules/identity/chatidentity.go:derefChat":               ownCopy,
	"internal/modules/identity/greetingname.go:greetingNameColumn":      ownCopy,
	"internal/modules/identity/meresponse.go:optionalString":            ownCopy,
	"internal/modules/identity/ssologin.go:sentText":                    ownCopy,
	"internal/modules/identity/usertimezone.go:optionalValue":           ownCopy,
	"internal/modules/integrations/runstore.go:nullableUUID":            ownCopy,
	"internal/modules/migration/lease.go:nullable":                      ownCopy,
	"internal/modules/reporting/handlersquery.go:textOrEmpty":           ownCopy,
	"internal/modules/search/graphpairs.go:stated":                      ownCopy,
	"internal/modules/webforms/mapping.go:uuidOf":                       ownCopy,
	"internal/modules/webforms/mapping.go:wireUUID":                     ownCopy,
	"internal/modules/webhooks/deliveryenqueue.go:deref":                ownCopy,
	"internal/modules/weeklyplan/handlers.go:nullableText":              ownCopy,
	"internal/platform/owndomain/stored.go:stored":                      ownCopy,
})

const ownCopy = "this package's callers still call its own copy; delete the copy with the entry when they move"
