// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Every capture connector's "could not reach the provider" error is the shared
// connector outage.
//
// A sync reads connector.ErrUnreachable as weather, and a job as a provider with
// no usable answer. A bare errors.New outage reads as unclassified and internal.
// The corpus is every package-level Err…Unreachable under the capture module.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// A recipient the provider will not deliver to is its own class,
// connector.ErrRecipientUnreachable, and no outage.
var outageSentinelName = regexp.MustCompile(`^Err\w*Unreachable$`)

const recipientRefusal = "Recipient"

// outageSentinelsOutsideConnector ratifies an Err…Unreachable that is not a
// provider outage a job or a sync reads.
var outageSentinelsOutsideConnector = gatekit.Waive(map[string]string{
	"internal/modules/capture.ErrChannelProviderUnreachable": "a setup refusal the channel handler turns into " +
		"its own wire code; a bot check returns it, and no job or sync reads it",
})

// wantMinimumOutageSentinels is the census floor, the declarations that ship. A
// walk that finds fewer has lost the tree it judges.
const wantMinimumOutageSentinels = 11

type outageSentinel struct {
	key   string // "<dir>.<name>"
	value ast.Expr
	file  *ast.File
	pos   string
}

func TestEveryCaptureOutageErrorIsTheSharedConnectorOutage(t *testing.T) {
	t.Parallel()
	defer outageSentinelsOutsideConnector.AssertAllMatched(t)

	sentinels := map[string]outageSentinel{}
	byPackage := map[string]string{}
	for _, src := range tierFiles(t, filepath.Join("internal", "modules", "capture")) {
		dir := filepath.ToSlash(filepath.Dir(src.Path))
		for _, decl := range src.File.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range value.Names {
					if !outageSentinelName.MatchString(name.Name) || strings.Contains(name.Name, recipientRefusal) || i >= len(value.Values) {
						continue
					}
					key := dir + "." + name.Name
					sentinels[key] = outageSentinel{
						key: key, value: value.Values[i], file: src.File,
						pos: src.fset.Position(name.Pos()).String(),
					}
					byPackage[src.File.Name.Name+"."+name.Name] = key
				}
			}
		}
	}
	if len(sentinels) < wantMinimumOutageSentinels {
		t.Fatalf("found %d Err…Unreachable declarations under internal/modules/capture, want at least %d: "+
			"the connectors moved, and this census is judging nothing", len(sentinels), wantMinimumOutageSentinels)
	}
	judge := outageJudge{all: sentinels, byPackage: byPackage}
	for key, sentinel := range sentinels {
		if outageSentinelsOutsideConnector.Waived(t, key) {
			continue
		}
		if !judge.wraps(sentinel, map[string]bool{}) {
			t.Errorf("%s: %s does not wrap connector.ErrUnreachable, so a sync files its outage as internal "+
				"and a job reports it as unclassified. Declare it as fmt.Errorf(\"…: %%w\", connector.ErrUnreachable)",
				sentinel.pos, key)
		}
	}
}

// outageJudge decides whether a declaration keeps connector.ErrUnreachable
// reachable for errors.Is: as an alias, a %w operand of fmt.Errorf or an
// errors.Join operand. A %v operand keeps the text and loses the error.
type outageJudge struct {
	all       map[string]outageSentinel
	byPackage map[string]string // "<package name>.<name>" → key, for aliases
}

const connectorImport = "github.com/margince/margince/backend/internal/shared/ports/connector"

func (j outageJudge) wraps(sentinel outageSentinel, seen map[string]bool) bool {
	if seen[sentinel.key] {
		return false
	}
	seen[sentinel.key] = true
	return j.keeps(sentinel.value, sentinel.file, seen)
}

func (j outageJudge) keeps(expr ast.Expr, file *ast.File, seen map[string]bool) bool {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		pkg, ok := e.X.(*ast.Ident)
		if !ok {
			return false
		}
		if pkg.Name == importAliasOf(file, connectorImport) && e.Sel.Name == "ErrUnreachable" {
			return true
		}
		aliased, ok := j.all[j.byPackage[pkg.Name+"."+e.Sel.Name]]
		return ok && j.wraps(aliased, seen)
	case *ast.CallExpr:
		return j.keepsThroughCall(e, file, seen)
	}
	return false
}

func (j outageJudge) keepsThroughCall(call *ast.CallExpr, file *ast.File, seen map[string]bool) bool {
	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := fn.X.(*ast.Ident)
	if !ok {
		return false
	}
	switch {
	case pkg.Name == importAliasOf(file, "errors") && fn.Sel.Name == "Join":
		return slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return j.keeps(arg, file, seen) })
	case pkg.Name == importAliasOf(file, "fmt") && fn.Sel.Name == "Errorf" && len(call.Args) > 1:
		verbs, ok := formatVerbs(call.Args[0])
		if !ok {
			return false
		}
		for i, arg := range call.Args[1:] {
			if i < len(verbs) && verbs[i] == 'w' && j.keeps(arg, file, seen) {
				return true
			}
		}
	}
	return false
}

// formatVerbs lists the verb each operand of a literal format string meets. A
// `*` width or precision takes an operand of its own. An explicit [n] index is
// refused, so the judge fails closed on a format it cannot follow.
func formatVerbs(format ast.Expr) ([]rune, bool) {
	lit, ok := format.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return nil, false
	}
	text, err := strconv.Unquote(lit.Value)
	if err != nil {
		return nil, false
	}
	var verbs []rune
	inVerb := false
	for _, r := range text {
		switch {
		case !inVerb:
			inVerb = r == '%'
		case r == '%':
			inVerb = false
		case r == '[':
			return nil, false
		case r == '*':
			verbs = append(verbs, '*')
		case unicode.IsLetter(r):
			verbs = append(verbs, r)
			inVerb = false
		}
	}
	return verbs, true
}

func TestTheOutageJudgePassesOnlyWhatErrorsIsCanReach(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		`fmt.Errorf("x: could not reach it: %w", connector.ErrUnreachable)`:                      true,
		`fmt.Errorf("x: %d tries: %w", 3, connector.ErrUnreachable)`:                             true,
		`fmt.Errorf("x: %*d tries: %w", 4, 3, connector.ErrUnreachable)`:                         true,
		`errors.Join(errors.New("x: down"), connector.ErrUnreachable)`:                           true,
		`connector.ErrUnreachable`:                                                               true,
		`fmt.Errorf("x: could not reach it: %v", connector.ErrUnreachable)`:                      false,
		`fmt.Errorf("x: %v: %w", connector.ErrUnreachable, errors.New("other"))`:                 false,
		`fmt.Errorf("x: %[1]w", connector.ErrUnreachable)`:                                       false,
		`fmt.Errorf("x: %+[2]v %w", errors.New("a"), connector.ErrUnreachable, errors.New("b"))`: false,
		`errors.New("x: could not reach it")`:                                                    false,
	}
	for value, want := range cases {
		src := "package x\nimport (\n\"errors\"\n\"fmt\"\n\"" + connectorImport + "\"\n)\nvar ErrUnreachable = " + value + "\n"
		file, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", value, err)
		}
		gen, ok := file.Decls[len(file.Decls)-1].(*ast.GenDecl)
		if !ok {
			t.Fatalf("%s: the fixture's last declaration is not a var", value)
		}
		spec, ok := gen.Specs[0].(*ast.ValueSpec)
		if !ok {
			t.Fatalf("%s: the fixture's var has no value", value)
		}
		sentinel := outageSentinel{key: "x.ErrUnreachable", value: spec.Values[0], file: file}
		judge := outageJudge{all: map[string]outageSentinel{sentinel.key: sentinel}, byPackage: map[string]string{}}
		if got := judge.wraps(sentinel, map[string]bool{}); got != want {
			t.Errorf("%s: judged %v, want %v", value, got, want)
		}
	}
}
