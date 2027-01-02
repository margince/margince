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
	Counterparty bool `json:"counterparty"`
	// BirthHold says the unit may hold a message while it is stored.
	BirthHold      bool     `json:"birth_hold,omitempty"`
	Reads          []string `json:"reads,omitempty"`
	TextCharacters int      `json:"text_characters,omitempty"`
	// RecapInput and RecapOutput say the unit adjusts the chat_summary recap
	// of a linked channel. RecapReads is what either reads; RecapOutput also
	// reads the words the model wrote.
	RecapInput  bool     `json:"recap_input,omitempty"`
	RecapOutput bool     `json:"recap_output,omitempty"`
	RecapReads  []string `json:"recap_reads,omitempty"`
	Reasons     []string `json:"reasons"`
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
	if hooks.Counterparty == nil && hooks.BirthHold == nil && hooks.RecapInput == nil && hooks.RecapOutput == nil {
		return nil, nil //nolint:nilnil // a unit with no hook has no manifest entry, as for mail hooks
	}
	reasons := slices.Clone(hooks.Reasons)
	slices.Sort(reasons)
	decl := &declaredChatHooks{Counterparty: hooks.Counterparty != nil, BirthHold: hooks.BirthHold != nil, Reasons: reasons}
	if decl.Counterparty || decl.BirthHold {
		decl.Reads, decl.TextCharacters = extension.ChatViewReads(), extension.ChatTextCharacters
	}
	if hooks.RecapInput != nil || hooks.RecapOutput != nil {
		decl.RecapInput, decl.RecapOutput = hooks.RecapInput != nil, hooks.RecapOutput != nil
		decl.RecapReads = extension.RecapViewReads()
		if decl.RecapOutput {
			decl.RecapReads = append(decl.RecapReads, extension.RecapNoteReads()...)
		}
	}
	return decl, nil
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
	case "BirthHold":
		if !isNilIdent(kv.Value) {
			hooks.BirthHold = func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error) {
				return extension.ChatCounterparty{}, nil
			}
		}
	case "RecapInput":
		if !isNilIdent(kv.Value) {
			hooks.RecapInput = func(context.Context, extension.RecapView, extension.RecapFacts) (extension.RecapFacts, error) {
				return extension.RecapFacts{}, nil
			}
		}
	case "RecapOutput":
		if !isNilIdent(kv.Value) {
			hooks.RecapOutput = func(context.Context, extension.RecapView, extension.RecapNote) (extension.RecapNote, error) {
				return extension.RecapNote{}, nil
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
