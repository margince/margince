// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// Reading a unit's declared HOME into the manifest: the changes to the core's
// Home layout and the whole replacement a unit may offer.

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"

	"github.com/margince/margince/backend/pkg/extension"
)

// declaredHomeChange is one change to Home's layout as the manifest and the
// SPA registry carry it. Fields a change does not use are left out.
type declaredHomeChange struct {
	Action  string `json:"action"`
	Section string `json:"section,omitempty"`
	After   string `json:"after,omitempty"`
	Export  string `json:"export,omitempty"`
	Object  string `json:"object,omitempty"`
	Reason  string `json:"reason"`
}

// declaredHomeReplacement is the whole Home a unit offers.
type declaredHomeReplacement struct {
	Export string `json:"export"`
	Object string `json:"object"`
	Reason string `json:"reason"`
}

type declaredHome struct {
	Changes []declaredHomeChange     `json:"changes,omitempty"`
	Replace *declaredHomeReplacement `json:"replace,omitempty"`
}

// homeDecl is embedded in unitManifest: the unit's tailoring of Home, nil when
// it declares none.
type homeDecl struct {
	Home *declaredHome `json:"home,omitempty"`
}

// readHome reads the Home field, a pointer to an extension.Home literal. The
// result passes the published Home.Validate the boot runs. Every export and
// object it names is checked against the unit's files and operations by
// checkHomes.
func (r *unitReader) readHome(expr ast.Expr, file *ast.File) (*declaredHome, error) {
	ext := importAlias(file, extensionPkgPath)
	addr, ok := expr.(*ast.UnaryExpr)
	if !ok || addr.Op != token.AND {
		return nil, r.errAt(expr, "Home must be &extension.Home{...}")
	}
	home := &declaredHome{}
	err := r.homeFields(addr.X, ext, "Home", func(name string, value ast.Expr) error {
		switch name {
		case "Changes":
			changes, err := r.readHomeChanges(value, ext)
			home.Changes = changes
			return err
		case "Replace":
			replace, err := r.readHomeReplacement(value, ext)
			home.Replace = replace
			return err
		}
		return r.errAt(value, "Home field %s is not derivable by this generator", name)
	})
	if err != nil {
		return nil, err
	}
	if err := homeValue(home).Validate(extension.Name(r.unit)); err != nil {
		return nil, r.errPos(expr, "%v", err)
	}
	if err := r.homeObjectsGated(home); err != nil {
		return nil, r.errPos(expr, "%v", err)
	}
	return home, nil
}

// homeFields walks the keyed fields of one literal of the published type.
func (r *unitReader) homeFields(expr ast.Expr, ext, typeName string, visit func(name string, value ast.Expr) error) error {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok || (lit.Type != nil && !isSelector(lit.Type, ext, typeName)) {
		return r.errAt(expr, "%s must be an extension.%s literal", typeName, typeName)
	}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return r.errAt(e, "%s fields must be keyed", typeName)
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return r.errAt(kv.Key, "%s fields must be keyed by name", typeName)
		}
		if err := visit(key.Name, kv.Value); err != nil {
			return err
		}
	}
	return nil
}

func (r *unitReader) readHomeChanges(expr ast.Expr, ext string) ([]declaredHomeChange, error) {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, r.errAt(expr, "Home.Changes must be a slice literal")
	}
	out := make([]declaredHomeChange, 0, len(lit.Elts))
	for _, elt := range lit.Elts {
		var c declaredHomeChange
		err := r.homeFields(elt, ext, "HomeChange", func(name string, value ast.Expr) error {
			var err error
			switch name {
			case "Action":
				c.Action, err = r.constValue(value, ext)
			case "Section":
				c.Section, err = r.constValue(value, ext)
			case "After":
				c.After, err = r.constValue(value, ext)
			case "Export":
				c.Export, err = r.stringLit(value, "HomeChange.Export")
			case "Object":
				c.Object, err = r.stringLit(value, "HomeChange.Object")
			case "Reason":
				c.Reason, err = r.stringLit(value, "HomeChange.Reason")
			default:
				err = r.errAt(value, "HomeChange field %s is not derivable by this generator", name)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *unitReader) readHomeReplacement(expr ast.Expr, ext string) (*declaredHomeReplacement, error) {
	addr, ok := expr.(*ast.UnaryExpr)
	if !ok || addr.Op != token.AND {
		return nil, r.errAt(expr, "Home.Replace must be &extension.HomeReplacement{...}")
	}
	var rep declaredHomeReplacement
	err := r.homeFields(addr.X, ext, "HomeReplacement", func(name string, value ast.Expr) error {
		var err error
		switch name {
		case "Export":
			rep.Export, err = r.stringLit(value, "HomeReplacement.Export")
		case "Object":
			rep.Object, err = r.stringLit(value, "HomeReplacement.Object")
		case "Reason":
			rep.Reason, err = r.stringLit(value, "HomeReplacement.Reason")
		default:
			err = r.errAt(value, "HomeReplacement field %s is not derivable by this generator", name)
		}
		return err
	})
	return &rep, err
}

// homeValue is the published declaration the manifest's one was read from, so
// the generator and the boot run one Validate.
func homeValue(h *declaredHome) extension.Home {
	out := extension.Home{}
	for _, c := range h.Changes {
		out.Changes = append(out.Changes, extension.HomeChange{
			Action: extension.HomeAction(c.Action), Section: extension.HomeSection(c.Section),
			After: extension.HomeSection(c.After), Export: c.Export, Object: c.Object, Reason: c.Reason,
		})
	}
	if h.Replace != nil {
		out.Replace = &extension.HomeReplacement{Export: h.Replace.Export, Object: h.Replace.Object, Reason: h.Replace.Reason}
	}
	return out
}

// homeObjectsGated refuses a section or replacement gated on an object none of
// the unit's operations gates on: no grant of it lets a reader use the unit.
func (r *unitReader) homeObjectsGated(h *declaredHome) error {
	objects := []string{}
	for _, c := range h.Changes {
		if c.Action == string(extension.HomeAdd) {
			objects = append(objects, c.Object)
		}
	}
	if h.Replace != nil {
		objects = append(objects, h.Replace.Object)
	}
	for _, object := range objects {
		if !slices.ContainsFunc(r.verbs, func(v declaredVerb) bool { return v.verb.RbacObject == object }) {
			return fmt.Errorf("home is gated on %q, which none of the unit's operations gates on — no grant of it lets a reader use the unit", object)
		}
	}
	return nil
}

// homeExports lists the unit's named frontend exports for Home: each added
// section's, then the replacement's.
func homeExports(h *declaredHome) []string {
	var out []string
	for _, c := range h.Changes {
		if c.Action == string(extension.HomeAdd) {
			out = append(out, c.Export)
		}
	}
	if h.Replace != nil {
		out = append(out, h.Replace.Export)
	}
	return out
}

// checkHomes refuses a unit that names Home exports and ships no frontend
// package, and holds the cross-unit rules: one replacement, one owner for each
// core section. The boot runs the same extension.CheckHomes.
func checkHomes(manifests []derivedManifest) error {
	homes := map[extension.Name]extension.Home{}
	for _, m := range manifests {
		h := m.Manifest.Home
		if h == nil {
			continue
		}
		if len(homeExports(h)) > 0 && m.Unit.Frontend == nil {
			return fmt.Errorf("extensions/%s: declares a Home section or replacement but ships no %s/package.json — each is a component the unit's frontend package exports",
				m.Unit.Name, frontendLayer)
		}
		homes[extension.Name(m.Unit.Name)] = homeValue(h)
	}
	return extension.CheckHomes(homes)
}

// manifestHomes is each unit's declared Home, keyed by unit name.
func manifestHomes(manifests []derivedManifest) map[string]declaredHome {
	out := make(map[string]declaredHome, len(manifests))
	for _, m := range manifests {
		if m.Manifest.Home != nil {
			out[m.Unit.Name] = *m.Manifest.Home
		}
	}
	return out
}
