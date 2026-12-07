// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// A frozen-only sum loses open foreign-currency and legacy won values.
// Deal readers must compose the shared valuation instead.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
)

var (
	frozenValueSum      = regexp.MustCompile(`(?is)\bsum\s*\([^)]*\bamount_minor_base\b`)
	currencyValueBranch = regexp.MustCompile(`(?is)\bwhen\s+[a-z_]*\.?currency\s*=\s*[^\s]*\s+then\s+[a-z_]*\.?amount_minor\b`)
)

func TestDealTotalsUseTheSharedBaseValuation(t *testing.T) {
	t.Parallel()
	scanned := 0
	for _, path := range handWrittenGoSources(t) {
		if strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
			continue
		}
		if filepath.ToSlash(path) == "internal/modules/deals/basevalue.go" {
			continue
		}
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			t.Fatal(err)
		}
		scanned++
		if bypassesDealValuation(file) {
			t.Errorf("%s values deals without deals.BaseValueSQL; frozen-only totals omit open and legacy deal values", path)
		}
	}
	if scanned < 100 {
		t.Fatalf("only %d files scanned; the valuation census missed its subjects", scanned)
	}
}

func bypassesDealValuation(file *ast.File) bool {
	for _, sql := range gatekit.SQLStatementsOf(file) {
		if frozenValueSum.MatchString(sql) || currencyValueBranch.MatchString(sql) {
			return true
		}
	}
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 5 {
			return true
		}
		callee, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || callee.Sel.Name != "MaskedColumnSQL" {
			return true
		}
		if literal, ok := call.Args[4].(*ast.BasicLit); ok && literal.Kind == token.STRING {
			value, valid := gatekit.LiteralText(literal)
			found = found || valid && value == "amount_minor_base"
		}
		return true
	})
	return found
}

func TestTheValuationCensusSeesFrozenAndComposedCopies(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source string
		want         bool
	}{
		{"frozen sum", "var q = `SELECT sum(d.amount_minor_base) FROM deal d`", true},
		{"split sum", "var q = `SELECT su` + `m(d.amount_minor_base) FROM deal d`", true},
		{"masked frozen column", `func read() { auth.MaskedColumnSQL(ctx, "deal", "amount_minor", "d", "amount_minor_base", arg) }`, true},
		{"native-only branch", "var q = `CASE WHEN d.currency = ` + base + ` THEN d.amount_minor ELSE d.amount_minor_base END`", true},
		{"shared owner", `var q = deals.BaseValueSQL(asOf, base, "d")`, false},
		{"ordinary native sum", "var q = `SELECT sum(d.amount_minor) FROM deal d GROUP BY currency`", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "probe.go", "package probe\n"+tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := bypassesDealValuation(file); got != tc.want {
				t.Errorf("detects copy = %v, want %v", got, tc.want)
			}
		})
	}
}

// singleFieldMaskings are the auth renderings that ask the masks of one field.
var singleFieldMaskings = map[string]bool{"MaskedExpressionSQL": true, "MaskedColumnSQL": true}

// TestABaseValueAnswersToEveryMaskItIsComputedFrom holds a deal's converted
// value to the masks of all its inputs. Masked on one field, the base value
// beside the visible amount gives the rate away, and the rate the currency.
// auth.MaskedDerivedSQL asks fieldmask's registry for every input instead.
func TestABaseValueAnswersToEveryMaskItIsComputedFrom(t *testing.T) {
	t.Parallel()
	derived := derivedColumnPattern(t, fieldmask.Deal)
	files := map[string]*ast.File{}
	for _, path := range handWrittenGoSources(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.ToSlash(path)] = file
	}
	builders := baseValueBuilders(files, derived)
	if !builders["BaseValueSQL"] {
		t.Fatalf("deals.BaseValueSQL is not recognised as a base value; the census reads %d builders", len(builders))
	}
	examined := 0
	for path, file := range files {
		for _, site := range singleFieldBaseValueMaskings(file, derived, builders, &examined) {
			t.Errorf("%s:%s masks a deal's base value on one field; render it through auth.MaskedDerivedSQL", path, site)
		}
	}
	if examined < 30 {
		t.Fatalf("only %d single-field maskings examined; the census missed its subjects", examined)
	}
}

// derivedColumnPattern matches the object's stored columns that fieldmask
// computes from its maskable fields, taken from the registry itself.
func derivedColumnPattern(t *testing.T, object string) *regexp.Regexp {
	t.Helper()
	columns := fieldmask.DerivedFrom(object, fieldmask.Maskable(object))
	if len(columns) == 0 {
		t.Fatalf("fieldmask derives no column of %s, so this census has no subject", object)
	}
	return regexp.MustCompile(`\b(` + strings.Join(columns, "|") + `)\b`)
}

// baseValueBuilders names every string-returning function whose SQL reads a
// derived column, directly or through another such function.
func baseValueBuilders(files map[string]*ast.File, derived *regexp.Regexp) map[string]bool {
	builders := map[string]bool{}
	for grew := true; grew; {
		grew = false
		for _, file := range files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil || builders[fn.Name.Name] || !returnsSQLString(fn) {
					continue
				}
				if readsBaseValue(fn.Body, derived, builders, nil) {
					builders[fn.Name.Name] = true
					grew = true
				}
			}
		}
	}
	return builders
}

// readsBaseValue reports whether the node holds a derived column literal, a
// call to a builder, or a variable the function assigned a base value to.
func readsBaseValue(node ast.Node, derived *regexp.Regexp, builders, assigned map[string]bool) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			found = found || n.Kind == token.STRING && derived.MatchString(gatekit.TextOf(n))
		case *ast.Ident:
			found = found || assigned[n.Name]
		case *ast.CallExpr:
			found = found || builders[calleeName(n)]
		}
		return !found
	})
	return found
}

// singleFieldBaseValueMaskings answers the position of each single-field mask
// rendering a base value, counting every single-field mask it reads.
func singleFieldBaseValueMaskings(file *ast.File, derived *regexp.Regexp, builders map[string]bool, examined *int) []string {
	var sites []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		assigned := map[string]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if assign, ok := n.(*ast.AssignStmt); ok && len(assign.Lhs) == len(assign.Rhs) {
				for i, rhs := range assign.Rhs {
					if ident, isIdent := assign.Lhs[i].(*ast.Ident); isIdent && readsBaseValue(rhs, derived, builders, assigned) {
						assigned[ident.Name] = true
					}
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || !singleFieldMaskings[calleeName(call)] || len(call.Args) < 6 {
				return true
			}
			*examined++
			if readsBaseValue(call.Args[5], derived, builders, assigned) {
				sites = append(sites, fn.Name.Name)
			}
			return true
		})
	}
	return sites
}

func TestTheBaseValueMaskCensusSeesAmountOnlyMasks(t *testing.T) {
	t.Parallel()
	derived := derivedColumnPattern(t, fieldmask.Deal)
	for _, tc := range []struct {
		name, source string
		want         int
	}{
		{"stored column", `func read() { auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "d", "d.amount_minor_base", arg) }`, 1},
		{"masked column", `func read() { auth.MaskedColumnSQL(ctx, tx, "deal", "amount_minor", "d", "amount_minor_base", arg) }`, 1},
		{"through a builder", `func fold(a string) string { return a + ".fx_rate_to_base" }
func read() { auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "d", fold("d"), arg) }`, 1},
		{"through a variable", `func base(a string) string { return a + ".amount_minor_base" }
func read() { value := base("d"); value, err = auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "t", value, arg) }`, 1},
		{"every input", `func read() { auth.MaskedDerivedSQL(ctx, tx, "deal", "amount_minor_base", "d", "d.amount_minor_base", arg) }`, 0},
		{"native amount", `func read() { auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "d", "d.amount_minor", arg) }`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "probe.go", "package probe\n"+tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]*ast.File{"probe.go": file}
			examined := 0
			got := singleFieldBaseValueMaskings(file, derived, baseValueBuilders(files, derived), &examined)
			if len(got) != tc.want {
				t.Errorf("flagged %v, want %d site(s)", got, tc.want)
			}
		})
	}
}
