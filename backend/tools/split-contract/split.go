// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"unicode"
)

const (
	modulePath    = "github.com/margince/margince/backend/internal/contracts"
	rootPackage   = "crmcontracts"
	commonDir     = "common"
	generatedFile = "api_gen.go"
)

// pkg is one generated package: where it lives and what it is called.
type pkg struct {
	dir  string
	name string
}

var rootPkg = pkg{name: rootPackage}

func (p pkg) path() string {
	if p.dir == "" {
		return modulePath
	}
	return modulePath + "/" + p.dir
}

func (p pkg) file() string {
	if p.dir == "" {
		return generatedFile
	}
	return p.dir + "/" + generatedFile
}

// tagPackage names a tag's package: Custom Fields lives in customfields as
// customfieldsapi, so it never shadows the module that serves it.
func tagPackage(tag string) pkg {
	var dir strings.Builder
	for _, r := range tag {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			dir.WriteRune(unicode.ToLower(r))
		}
	}
	return pkg{dir: dir.String(), name: dir.String() + "api"}
}

func split(source []byte, spec contract) (map[string][]byte, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, generatedFile, source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	g, err := readGenerated(file, set)
	if err != nil {
		return nil, err
	}
	seeds, err := g.seeds(spec.ops)
	if err != nil {
		return nil, err
	}
	pinned, err := g.models(spec.shared)
	if err != nil {
		return nil, err
	}
	home, err := g.place(g.reach(seeds), pinned)
	if err != nil {
		return nil, err
	}
	return g.emit(home)
}

// place gives each owner its package. A pinned model, or one no operation or
// more than one tag reaches, goes to common. So does everything a common model
// uses, so common imports no tag. The server parts stay in the root.
func (g *generated) place(reached map[string][]string, pinned map[string]bool) (map[string]pkg, error) {
	home, shared := g.firstHomes(reached, pinned)
	g.shareClosure(home, shared)
	if err := g.checkServerUses(home); err != nil {
		return nil, err
	}
	return home, nil
}

// firstHomes places each owner by the tags that reach it, and lists the ones
// bound for common.
func (g *generated) firstHomes(reached map[string][]string, pinned map[string]bool) (map[string]pkg, []string) {
	home := map[string]pkg{}
	var shared []string
	for _, name := range g.order {
		tags := reached[name]
		switch {
		case pinned[name]:
			shared = append(shared, name)
		case len(tags) == 1:
			home[name] = tagPackage(tags[0])
		case len(tags) > 1 || !g.isServerPart(name):
			shared = append(shared, name)
		default:
			home[name] = rootPkg
		}
	}
	return home, shared
}

// shareClosure moves the shared owners to common, and everything they use with
// them, so common imports no tag.
func (g *generated) shareClosure(home map[string]pkg, shared []string) {
	common := pkg{dir: commonDir, name: commonDir + "api"}
	for len(shared) > 0 {
		name := shared[len(shared)-1]
		shared = shared[:len(shared)-1]
		if home[name] == common {
			continue
		}
		home[name] = common
		for ref := range g.owners[name].refs {
			if g.owners[ref] != nil && ref != name && home[ref] != common {
				shared = append(shared, ref)
			}
		}
	}
}

// checkServerUses refuses a moved owner that uses one the server keeps, which
// the moved package could not import.
func (g *generated) checkServerUses(home map[string]pkg) error {
	for name, at := range home {
		if at == rootPkg {
			continue
		}
		for ref := range g.owners[name].refs {
			if target, ok := home[ref]; ok && target == rootPkg && g.owners[ref] != nil {
				return fmt.Errorf("%s moves to %s but uses %s, which stays with the server", name, at.dir, ref)
			}
		}
	}
	return nil
}

// declaredNames maps every top-level name to its owner, constants included.
func (g *generated) declaredNames() map[string]string {
	names := map[string]string{}
	for owner, entry := range g.owners {
		for _, decl := range entry.decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						names[s.Name.Name] = owner
					case *ast.ValueSpec:
						for _, id := range s.Names {
							names[id.Name] = owner
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil {
					names[d.Name.Name] = owner
				}
			}
		}
	}
	return names
}

// packagesOf lists the packages in a stable order, the root first.
func packagesOf(home map[string]pkg) []pkg {
	seen := map[pkg]bool{rootPkg: true}
	out := []pkg{rootPkg}
	for _, p := range home {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	slices.SortFunc(out[1:], func(a, b pkg) int { return strings.Compare(a.dir, b.dir) })
	return out
}
