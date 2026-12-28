// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The generator's doc comments name the schema or operation each type is for.
var (
	modelFor     = regexp.MustCompile(`^(\w+) defines model for (\S+)\.$`)
	operationFor = regexp.MustCompile(`^(\w+) defines (?:parameters|body) for (\w+)[ .]`)
)

// owned is one top-level name and the declarations that move with it: a type,
// the constants of its enum and its methods.
type owned struct {
	decls []ast.Decl
	refs  map[string]bool
}

// generated is the unpartitioned file, read as declarations keyed by owner.
type generated struct {
	file   *ast.File
	set    *token.FileSet
	owners map[string]*owned
	order  []string
	// routes maps a registered route to the operation's Go name.
	routes map[route]string
}

func readGenerated(file *ast.File, set *token.FileSet) (*generated, error) {
	g := &generated{file: file, set: set, owners: map[string]*owned{}, routes: map[route]string{}}
	for _, decl := range file.Decls {
		name := ownerOf(decl)
		if name == "" {
			continue
		}
		entry := g.owners[name]
		if entry == nil {
			entry = &owned{refs: map[string]bool{}}
			g.owners[name] = entry
			g.order = append(g.order, name)
		}
		entry.decls = append(entry.decls, decl)
		for _, id := range g.usedNames(decl) {
			entry.refs[id.Name] = true
		}
		ast.Inspect(decl, g.recordRoute)
	}
	if len(g.routes) == 0 {
		return nil, errors.New("found no route the chi router registers")
	}
	return g, nil
}

// recordRoute reads r.Get(options.BaseURL+"/path", wrapper.Op) from the router.
func (g *generated) recordRoute(n ast.Node) bool {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return true
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	handler, isSel := call.Args[1].(*ast.SelectorExpr)
	sum, isSum := call.Args[0].(*ast.BinaryExpr)
	if !ok || !isSel || !isSum {
		return true
	}
	lit, ok := sum.Y.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return true
	}
	path, err := strconv.Unquote(lit.Value)
	if err != nil {
		return true
	}
	g.routes[route{method: strings.ToUpper(method.Sel.Name), path: path}] = handler.Sel.Name
	return true
}

// usedNames lists the identifiers in decl that the parser resolved to a
// declaration at file level. A local that shadows a type, as a wrapper's
// `var IdempotencyKey IdempotencyKey` does, keeps its own name.
func (g *generated) usedNames(decl ast.Decl) []*ast.Ident {
	skip := map[*ast.Ident]bool{}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Field:
			for _, name := range node.Names {
				skip[name] = true
			}
		case *ast.SelectorExpr:
			skip[node.Sel] = true
		case *ast.KeyValueExpr:
			if key, ok := node.Key.(*ast.Ident); ok {
				skip[key] = true
			}
		case *ast.FuncDecl:
			skip[node.Name] = true
		case *ast.TypeSpec:
			skip[node.Name] = true
		case *ast.ValueSpec:
			for _, name := range node.Names {
				skip[name] = true
			}
		}
		return true
	})
	var used []*ast.Ident
	ast.Inspect(decl, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !skip[id] && id.Obj != nil && g.file.Scope.Objects[id.Name] == id.Obj {
			used = append(used, id)
		}
		return true
	})
	return used
}

// ownerOf names what a declaration moves with: an enum's constants and a
// type's methods go where the type goes.
func ownerOf(decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.GenDecl:
		if len(d.Specs) == 0 {
			return ""
		}
		switch spec := d.Specs[0].(type) {
		case *ast.TypeSpec:
			return spec.Name.Name
		case *ast.ValueSpec:
			if id, ok := spec.Type.(*ast.Ident); ok {
				return id.Name
			}
			return spec.Names[0].Name
		}
	case *ast.FuncDecl:
		if d.Recv == nil {
			return d.Name.Name
		}
		typ := d.Recv.List[0].Type
		if star, ok := typ.(*ast.StarExpr); ok {
			typ = star.X
		}
		if id, ok := typ.(*ast.Ident); ok {
			return id.Name
		}
	}
	return ""
}

// docOf is the generator's doc comment on the owner's type declaration, which
// for an enum comes after the block of its values.
func docOf(entry *owned) string {
	for _, decl := range entry.decls {
		if d, ok := decl.(*ast.GenDecl); ok && d.Tok == token.TYPE && d.Doc != nil {
			return strings.TrimPrefix(d.Doc.List[0].Text, "// ")
		}
	}
	return ""
}

// seeds names, per tag, the owners its operations use directly.
func (g *generated) seeds(ops map[route]operation) (map[string][]string, error) {
	tagOfOp := map[string]string{}
	for key, op := range ops {
		name, ok := g.routes[key]
		if !ok {
			return nil, fmt.Errorf("%s %s is in the contract, and the router registers no handler for it", key.method, key.path)
		}
		tagOfOp[name] = op.tag
	}
	byModel := g.modelOwners()
	seeds := map[string][]string{}
	for _, name := range g.order {
		if m := operationFor.FindStringSubmatch(docOf(g.owners[name])); m != nil && m[1] == name {
			tag, ok := tagOfOp[m[2]]
			if !ok {
				return nil, fmt.Errorf("%s is for operation %s, which no route registers", name, m[2])
			}
			seeds[tag] = append(seeds[tag], name)
		}
	}
	for _, op := range ops {
		for _, schema := range op.schemas {
			if model, ok := byModel[schema]; ok {
				seeds[op.tag] = append(seeds[op.tag], model)
			} else if g.owners[typeName(schema)] != nil {
				seeds[op.tag] = append(seeds[op.tag], typeName(schema))
			}
		}
	}
	return seeds, nil
}

// typeName is the generator's Go name for a schema: each run of letters and
// digits, capitalised. A schema with a description carries that description
// as its doc comment instead of the generator's "defines model for" line.
func typeName(schema string) string {
	var out strings.Builder
	upper := true
	for _, r := range schema {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
		}
		out.WriteRune(r)
		upper = false
	}
	return out.String()
}

// serverParts are the generator's chi server types, which stay with the
// interface they serve.
var serverParts = map[string]bool{
	"ServerInterface": true, "ServerInterfaceWrapper": true, "Unimplemented": true,
	"ChiServerOptions": true, "MiddlewareFunc": true,
}

// isServerPart reports whether owner belongs to the server, not to a model.
// That is a part listed above, a handler constructor, an error type, or an
// unexported type the router keys its context with.
func (g *generated) isServerPart(name string) bool {
	if serverParts[name] || !unicode.IsUpper([]rune(name)[0]) {
		return true
	}
	for _, decl := range g.owners[name].decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (fn.Recv == nil || fn.Name.Name == "Error") {
			return true
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.CONST {
			if spec, ok := gen.Specs[0].(*ast.ValueSpec); ok && spec.Type != nil {
				if id, ok := spec.Type.(*ast.Ident); ok && !unicode.IsUpper([]rune(id.Name)[0]) {
					return true
				}
			}
		}
	}
	return false
}

// reach follows each tag's seeds through the names the declarations use.
func (g *generated) reach(seeds map[string][]string) map[string][]string {
	reached := map[string]map[string]bool{}
	for tag, start := range seeds {
		stack := slices.Clone(start)
		for len(stack) > 0 {
			name := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			entry := g.owners[name]
			if entry == nil || reached[name][tag] {
				continue
			}
			if reached[name] == nil {
				reached[name] = map[string]bool{}
			}
			reached[name][tag] = true
			for ref := range entry.refs {
				if ref != name {
					stack = append(stack, ref)
				}
			}
		}
	}
	out := map[string][]string{}
	for name, tags := range reached {
		for tag := range tags {
			out[name] = append(out[name], tag)
		}
		slices.Sort(out[name])
	}
	return out
}

// models resolves schema names to the owners the generator declared for them.
func (g *generated) models(schemas []string) (map[string]bool, error) {
	byModel := g.modelOwners()
	owners := map[string]bool{}
	for _, schema := range schemas {
		owner, ok := byModel[schema]
		if !ok && g.owners[typeName(schema)] != nil {
			owner, ok = typeName(schema), true
		}
		if !ok {
			return nil, fmt.Errorf("schema %s is marked %s, and the generated code declares no type for it", schema, sharedModel)
		}
		owners[owner] = true
	}
	return owners, nil
}

// modelOwners maps a schema to its type by the generator's doc comment. A
// dotted name is a nested type, and the schema's own line names the parent.
func (g *generated) modelOwners() map[string]string {
	byModel := map[string]string{}
	for _, name := range g.order {
		if m := modelFor.FindStringSubmatch(docOf(g.owners[name])); m != nil && m[1] == name && !strings.Contains(m[2], ".") {
			byModel[m[2]] = name
		}
	}
	return byModel
}
