// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

// Which methods the RBAC gate reads as a store's entry points.

import (
	"go/ast"
	"strings"
)

// storeReceiver matches the store and service receivers by suffix. A module
// whose store is called MirrorStore or RunStore is a store too, and a match on
// the bare names would leave it outside this gate unseen.
func storeReceiver(name string) bool {
	return strings.HasSuffix(name, "Store") || strings.HasSuffix(name, "Service")
}

// takesContext keeps the gate on entry points. A method that takes no context
// does no request work: option setters (WithClock, SetClock), accessors and
// constructors. An auth gate on them would say nothing about the real entry points.
func takesContext(fn *ast.FuncDecl) bool {
	for _, param := range fn.Type.Params.List {
		if sel, ok := param.Type.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "context" && sel.Sel.Name == "Context" {
				return true
			}
		}
	}
	return false
}
