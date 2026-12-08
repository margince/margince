// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Every capture connector's "could not reach the provider" error is the shared
// connector outage.
//
// A sync reads connector.ErrUnreachable as weather and a job reads it as a
// provider that gave no usable answer. A connector whose outage error is a bare
// errors.New is neither: its blip reaches the job list as a failure nobody could
// classify, and the sync records it as an internal fault.
//
// The corpus is every package-level Err…Unreachable under the capture module,
// so a new connector is judged the day it lands. An alias of another judged
// sentinel (`ErrUnreachable = graph.ErrUnreachable`) passes through that one.

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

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

// wantMinimumOutageSentinels is the census floor: eleven ship today, and a walk
// that found fewer has lost the tree it judges.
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
	byPackage := map[string]string{} // "<package name>.<name>" → key, for aliases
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
					sentinels[key] = outageSentinel{key: key, value: value.Values[i], file: src.File,
						pos: src.fset.Position(name.Pos()).String()}
					byPackage[src.File.Name.Name+"."+name.Name] = key
				}
			}
		}
	}
	if len(sentinels) < wantMinimumOutageSentinels {
		t.Fatalf("found %d Err…Unreachable declarations under internal/modules/capture, want at least %d: "+
			"the connectors moved, and this census is judging nothing", len(sentinels), wantMinimumOutageSentinels)
	}
	for key, sentinel := range sentinels {
		if outageSentinelsOutsideConnector.Waived(t, key) {
			continue
		}
		if !wrapsSharedOutage(sentinel, sentinels, byPackage, map[string]bool{}) {
			t.Errorf("%s: %s does not wrap connector.ErrUnreachable, so a sync files its outage as internal "+
				"and a job reports it as unclassified. Declare it as fmt.Errorf(\"…: %%w\", connector.ErrUnreachable)",
				sentinel.pos, key)
		}
	}
}

// wrapsSharedOutage answers whether the sentinel's value names
// connector.ErrUnreachable, directly or through an alias of another judged
// sentinel.
func wrapsSharedOutage(sentinel outageSentinel, all map[string]outageSentinel, byPackage map[string]string, seen map[string]bool) bool {
	if seen[sentinel.key] {
		return false
	}
	seen[sentinel.key] = true
	connectorAlias := importAliasOf(sentinel.file, "github.com/margince/margince/backend/internal/shared/ports/connector")
	found := false
	ast.Inspect(sentinel.value, func(node ast.Node) bool {
		sel, ok := node.(*ast.SelectorExpr)
		if !ok || found {
			return !found
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if pkg.Name == connectorAlias && sel.Sel.Name == "ErrUnreachable" {
			found = true
			return false
		}
		if aliased, ok := all[byPackage[pkg.Name+"."+sel.Sel.Name]]; ok {
			found = wrapsSharedOutage(aliased, all, byPackage, seen)
		}
		return !found
	})
	return found
}
