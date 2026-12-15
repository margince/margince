// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"context"
	"go/ast"
	"slices"

	"github.com/margince/margince/backend/pkg/extension"
)

// declaredChatHooks is the chat message a unit's hook reads, as the manifest
// records it. The unit may send it on to its provider, so an operator is told
// before the unit runs.
type declaredChatHooks struct {
	Counterparty   bool     `json:"counterparty"`
	Reads          []string `json:"reads"`
	TextCharacters int      `json:"text_characters"`
	Reasons        []string `json:"reasons"`
}

// chatHooksDecl is embedded in unitManifest: what of each captured chat
// message the unit's hook reads, nil for a unit with no hook.
type chatHooksDecl struct {
	ChatHooks *declaredChatHooks `json:"chat_hooks,omitempty"`
}

// readChatHooks reads the ChatHooks literal and holds it to the published
// Validate the boot runs. A unit that sets no hook gets no manifest entry.
func (r *unitReader) readChatHooks(expr ast.Expr, file *ast.File) (*declaredChatHooks, error) {
	ext := importAlias(file, extensionPkgPath)
	lit, ok := expr.(*ast.CompositeLit)
	if !ok || (lit.Type != nil && !isSelector(lit.Type, ext, "ChatHooks")) {
		return nil, r.errAt(expr, "ChatHooks must be an extension.ChatHooks literal")
	}
	var hooks extension.ChatHooks
	for _, e := range lit.Elts {
		if err := r.readChatHooksField(&hooks, e); err != nil {
			return nil, err
		}
	}
	if err := hooks.Validate(); err != nil {
		return nil, r.errPos(expr, "%v", err)
	}
	if hooks.Counterparty == nil {
		return nil, nil //nolint:nilnil // a unit with no hook has no manifest entry, as for mail hooks
	}
	reasons := slices.Clone(hooks.Reasons)
	slices.Sort(reasons)
	return &declaredChatHooks{
		Counterparty: true, Reads: extension.ChatViewReads(),
		TextCharacters: extension.ChatTextCharacters, Reasons: reasons,
	}, nil
}

// readChatHooksField reads one keyed field. A hook is set when its value is
// anything but nil; the reader records that it is there, not what it does.
func (r *unitReader) readChatHooksField(hooks *extension.ChatHooks, e ast.Expr) error {
	kv, ok := e.(*ast.KeyValueExpr)
	if !ok {
		return r.errAt(e, "ChatHooks fields must be keyed")
	}
	k, ok := kv.Key.(*ast.Ident)
	if !ok {
		return r.errAt(kv.Key, "ChatHooks fields must be keyed by name")
	}
	switch k.Name {
	case "Counterparty":
		if !isNilIdent(kv.Value) {
			hooks.Counterparty = func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error) {
				return extension.ChatCounterparty{}, nil
			}
		}
	case "Reasons":
		reasons, err := r.readStringSlice(kv.Value, "ChatHooks.Reasons")
		if err != nil {
			return err
		}
		hooks.Reasons = reasons
	default:
		return r.errAt(kv, "ChatHooks field %s is not derivable by this generator", k.Name)
	}
	return nil
}
