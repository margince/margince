// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Under internal/, a function that maps absent text, a pointer to a UUID or a storekit.Page uses the shared form.
// It misses an inline block, even a PageInfo literal. It also misses a method, a generic and a body spelled another way.

import (
	"go/ast"
	"go/printer"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const optionalPackage = "internal/shared/kernel/optional/"

const (
	useOrEmpty  = "optional.OrEmpty"
	useNonEmpty = "optional.NonEmpty"
	useUUIDCast = "(*openapi_types.UUID)(id), which keeps nil, or the same cast to *ids.UUID"
	usePageInfo = "storekit.Page.PageInfo"
)

// sharedType is a type by the import that declares it.
type sharedType struct{ pkg, name string }

func sharedTypeOf[T any]() sharedType {
	named := reflect.TypeFor[T]()
	return sharedType{named.PkgPath(), named.Name()}
}

func (n sharedType) spelledBy(file *ast.File, expr ast.Expr) bool {
	return callsPackageFunc(file, expr, n.pkg, n.name)
}

var (
	storePage  = sharedTypeOf[storekit.Page]()
	wirePage   = sharedTypeOf[commonapi.PageInfo]()
	kernelUUID = sharedTypeOf[ids.UUID]()
	// These contract names alias one type, whose reflected name no file spells.
	contractUUIDs = []sharedType{
		{"github.com/oapi-codegen/runtime/types", "UUID"},
		{wirePage.pkg, "Id"},
	}
)

// These stop compiling when a name this gate reads is renamed.
var (
	_ func(storekit.Page) commonapi.PageInfo = storekit.Page.PageInfo
	_ commonapi.Id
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
	if storePage.spelledBy(file, from) && wirePage.spelledBy(file, to) {
		return usePageInfo
	}
	replacement, bodies := "", []string(nil)
	if target, ok := otherSideUUID(file, from, to); ok {
		replacement, bodies = useUUIDCast, []string{
			`{ if $ == nil { return nil } return new(` + target + `(*$)) }`,
			`{ if $ == nil { return nil } ` + firstLocal(fn) + ` := ` + target + `(*$) return &` + firstLocal(fn) + ` }`,
		}
	}
	for _, text := range textMappings {
		if printedNode(from) == text.from && printedNode(to) == text.to {
			replacement, bodies = text.replacement, text.bodies
		}
	}
	body := printedNode(fn.Body)
	if !slices.ContainsFunc(bodies, func(want string) bool { return body == strings.ReplaceAll(want, "$", param.Names[0].Name) }) {
		return ""
	}
	return replacement
}

// otherSideUUID spells the type to points at, when from and to are one UUID on two sides of the wire.
func otherSideUUID(file *ast.File, from, to ast.Expr) (string, bool) {
	source, isPointer := from.(*ast.StarExpr)
	target, alsoPointer := to.(*ast.StarExpr)
	if !isPointer || !alsoPointer {
		return "", false
	}
	contract := func(expr ast.Expr) bool {
		return slices.ContainsFunc(contractUUIDs, func(n sharedType) bool { return n.spelledBy(file, expr) })
	}
	crosses := kernelUUID.spelledBy(file, source.X) && contract(target.X) || contract(source.X) && kernelUUID.spelledBy(file, target.X)
	return printedNode(target.X), crosses
}

// firstLocal is the name the first assignment of fn declares.
func firstLocal(fn *ast.FuncDecl) string {
	for _, stmt := range fn.Body.List {
		if assign, ok := stmt.(*ast.AssignStmt); ok {
			return printedNode(assign.Lhs[0])
		}
	}
	return ""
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
	kernel, store, wire := `import "`+kernelUUID.pkg+`"; `, `import "`+storePage.pkg+`"; `, `import "`+wirePage.pkg+`"; `
	contract := `import openapi_types "` + contractUUIDs[0].pkg + `"; `
	for src, want := range map[string]string{
		`func anyName(v *string) string { if v == nil { return "" }; return *v }`:                                                                 useOrEmpty,
		`func inverse(r *string) string { if r != nil { return *r }; return "" }`:                                                                 useOrEmpty,
		`func blank(v string) *string { if v == "" { return nil }; return &v }`:                                                                   useNonEmpty,
		kernel + contract + `func out(id *ids.UUID) *openapi_types.UUID { if id == nil { return nil }; w := openapi_types.UUID(*id); return &w }`: useUUIDCast,
		kernel + contract + `func in(id *openapi_types.UUID) *ids.UUID { if id == nil { return nil }; return new(ids.UUID(*id)) }`:                useUUIDCast,
		kernel + wire + `func out(id *ids.UUID) *commonapi.Id { if id == nil { return nil }; w := commonapi.Id(*id); return &w }`:                 useUUIDCast,
		kernel + wire + `func in(id *commonapi.Id) *ids.UUID { if id == nil { return nil }; w := ids.UUID(*id); return &w }`:                      useUUIDCast,
		`import key "` + kernelUUID.pkg + `"; import . "` + contractUUIDs[0].pkg + `"; ` +
			`func f(id *key.UUID) *UUID { if id == nil { return nil }; return new(UUID(*id)) }`: useUUIDCast,
		store + wire + `func page(p storekit.Page) commonapi.PageInfo { return commonapi.PageInfo{} }`:                                                                 usePageInfo,
		`import sk "` + storePage.pkg + `"; ` + wire + `func f(p sk.Page) commonapi.PageInfo {}`:                                                                       usePageInfo,
		kernel + contract + `func parentOf(id *ids.UUID) *openapi_types.UUID { return lookup[*id] }`:                                                                   "",
		kernel + contract + `func given(id *ids.UUID) *openapi_types.UUID { if id == nil || id.IsZero() { return nil }; return new(openapi_types.UUID(*id)) }`:         "",
		`import ids "example.test/ids"; ` + contract + `func f(id *ids.UUID) *openapi_types.UUID { if id == nil { return nil }; return new(openapi_types.UUID(*id)) }`: "",
		`func shown(v *string) string { if v == nil { return "<nil>" }; return *v }`:                                                                                   "",
		`func trimmed(v *string) string { if v == nil { return "" }; return strings.TrimSpace(*v) }`:                                                                   "",
		`func (s store) method(v *string) string { if v == nil { return "" }; return *v }`:                                                                             "",
		`func two(v *string, w string) string { if v == nil { return "" }; return *v }`:                                                                                "",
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
	"internal/compose/approvalinbox.go:decisionReason":                 ownCopy,
	"internal/compose/approvalinbox.go:optionalID":                     ownCopy,
	"internal/compose/attention/handled.go:optionalText":               ownCopy,
	"internal/compose/briefs/briefhandlers.go:nullableText":            ownCopy,
	"internal/compose/briefs/briefhandlers.go:reopenRefToWire":         ownCopy,
	"internal/compose/bulkhandlers.go:bulkOwner":                       ownCopy,
	"internal/compose/bulkskip.go:wireOwner":                           ownCopy,
	"internal/compose/chatsync/deliverypreview.go:optionalPreviewRoot": ownCopy,
	"internal/compose/company.go:nonEmptyString":                       ownCopy,
	"internal/compose/company360/suggestioncites.go:nonEmpty":          ownCopy,
	"internal/compose/company360/workattention.go:namedOrNobody":       ownCopy,
	"internal/compose/companyscan/write.go:nonEmpty":                   ownCopy,
	"internal/compose/contact360/lasttouch.go:wireActivityID":          ownCopy,
	"internal/compose/contact360/providerclaimfold.go:emptyToNil":      ownCopy,
	"internal/compose/csvimportdraft.go:optionalText":                  ownCopy,
	"internal/compose/csvimportvalidate.go:sentText":                   ownCopy,
	"internal/compose/extcoreread.go:optional": "the certification check of transcript_propose/next_steps digests this source, because the " +
		"case names a variable optional too: an edit marks that site's paid records stale",
	"internal/compose/extingresscrm.go:nonEmpty":             ownCopy,
	"internal/compose/handlers_ai_routing.go:optionalString": ownCopy,
	"internal/compose/handlers_connectorapp.go:sent":         ownCopy,
	"internal/compose/importwire/issues.go:TextOrAbsent":     ownCopy,
	"internal/compose/integrationsmapping.go:derefString":    ownCopy,
	"internal/compose/magic/watching.go:labelOrNil":          ownCopy,
	"internal/compose/recordaccess.go:optionalUUID":          ownCopy,
	"internal/compose/replydraftmodel.go:stringValue":        ownCopy,
	"internal/compose/sellerday/facts.go:derefString":        ownCopy,
	"internal/compose/toolroutes.go:actionOf":                ownCopy,
	"internal/compose/weekly/weeklyhandlers.go:nullableText": ownCopy,
	"internal/compose/weekly/weeklyoutlook.go:derefMeasure":  ownCopy,
	"internal/modules/contacts/linkedinrenormalize.go:stored": "the certification checks of growth_fit/growth_fit and summarize/company_dossier digest this source, " +
		"because contacts.IndustryWords names a parameter stored too: an edit marks the paid records of both sites stale",
	"internal/modules/ai/handlers_usage.go:optionalSummary":          ownCopy,
	"internal/modules/automation/handlers_automations.go:wireSetter": ownCopy,
	"internal/modules/finance/mirror.go:nullable":                    ownCopy,
	"internal/modules/integrations/runstore.go:nullableUUID":         ownCopy,
	"internal/modules/search/graphpairs.go:stated":                   ownCopy,
	"internal/modules/weeklyplan/handlers.go:nullableText":           ownCopy,
})

const ownCopy = "a second spelling of a shared mapping: a change to the shared one does not reach it, so the two can drift apart"
