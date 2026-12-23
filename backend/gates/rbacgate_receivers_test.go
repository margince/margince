// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

// Which methods the RBAC gate reads as a store's entry points.

import (
	"go/ast"
	"strings"
)

// storeReceiver matches the store and service receivers by SUFFIX, not
// by exact name. A module whose store is called MirrorStore or RunStore
// is no less a store, and matching only the bare names left those
// outside this gate entirely — invisible coverage reads exactly like
// real coverage.
func storeReceiver(name string) bool {
	return strings.HasSuffix(name, "Store") || strings.HasSuffix(name, "Service")
}

// takesContext keeps the gate on ENTRY POINTS. A method that takes no
// context does no request work: option setters (WithClock, SetClock),
// accessors and constructors. Demanding an auth gate of them would grow a
// ratification list that says nothing about the real entry points.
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
