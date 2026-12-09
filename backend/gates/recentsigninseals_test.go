// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

//go:build !integration

package gates

// Every function that seals a secret into the key vault asks for a recent
// sign-in first, or says here why it does not.
//
// The check is auth.RequireRecentSignIn; agents and jobs have no session and
// pass it. A writer added later is found by type, not by name. It fails until
// it asks or gets a reason.

import (
	"go/ast"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const keyvaultPackagePath = modulePath + "/internal/platform/keyvault"

// minimumVaultSealers is the count of sealing functions the tree holds today,
// rounded down. A walk that finds fewer has stopped seeing them.
const minimumVaultSealers = 15

// sealsWithoutAsking names each function, as "file func", that seals into the
// key vault and does not call auth.RequireRecentSignIn, with the reason.
//
// gatekit:fixture the verdict per sealing function: expected data about the
// tree, which TestEveryVaultSealAsksForARecentSignIn holds complete both ways.
var sealsWithoutAsking = map[string]string{
	// The sealer behind config.Save. saveSealed asks before it calls this, and
	// the settings write asks again.
	"internal/compose/storedconfig.go vaultSealer": "config.saveSealed asks before it seals",

	// Links for one contact or invitee, staged by a rep's everyday work. They
	// open one page; they are no credential of the installation.
	"internal/compose/controllermailwiring.go confirmLinkVault.Put":           "a consent confirmation link for one contact",
	"internal/modules/activities/scheduling_secrets.go Store.sealBookingLink": "a booking link for one meeting invitee",

	// A member's own account, connected to their own seat. Not an admin act, and
	// an OAuth grant arrives on a browser redirect, which cannot show a prompt.
	"internal/modules/capture/registry_grant.go Registry.Grant":      "the member's own mailbox",
	"internal/modules/chatlinks/membergrants.go Store.ConnectMember": "the member's own chat account",
	"internal/modules/identity/mfa.go Service.StartTOTPEnrolment":    "the member's own second factor, confirmed with a code",

	// Renewals and moves nobody starts: there is no session to ask.
	"internal/modules/capture/channelbotrefresh.go Registry.LiveBotUsing":       "a provider renewed a bot token in the background",
	"internal/modules/capture/credentialbackfill.go Registry.backfillWorkspace": "moves a stored credential into the vault at boot",
	"internal/modules/capture/registry_rotation.go rotationSink.Rotated":        "a provider rotated a mailbox credential during a pull",
	"internal/modules/capture/zalotokens.go ZaloRenewer.storeRenewedPair":       "a renewal of the Zalo token pair the account holds, in the background or on Check setup; Zalo issues the pair, no caller types it",
	"internal/modules/chatlinks/memberrefresh.go Store.memberSecret":            "a background refresh of a member's chat grant",

	// A random value the server makes to check a provider's notifications.
	// Nobody types or sees it.
	"internal/modules/chatlinks/channelwatch.go Store.sealWatchCredential": "a server-made notification secret",

	// An extension's own code stores what it fetched. The admin act that starts
	// an extension's OAuth grant asks through Require on integrations.
	"internal/platform/extsecrets/store.go store.write": "an extension stores its own material",
}

func TestEveryVaultSealAsksForARecentSignIn(t *testing.T) {
	t.Parallel()
	// sealers maps each function that calls keyvault.Vault.Put to whether it asks.
	sealers := map[string]bool{}
	for _, pkg := range typedModule(t) {
		if pkg.path == keyvaultPackagePath {
			continue
		}
		for _, file := range pkg.files {
			path := filepath.ToSlash(gatekit.SourceFileSet().Position(file.Pos()).Filename)
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil || !callsMatching(pkg.info, fn.Body, isVaultPut) {
					continue
				}
				name := path + " " + sealerName(fn)
				sealers[name] = callsMatching(pkg.info, fn.Body, isRecentSignInCheck)
			}
		}
	}
	if len(sealers) < minimumVaultSealers {
		t.Fatalf("found %d function(s) that seal into the key vault and expected at least %d; "+
			"the type match has stopped seeing them", len(sealers), minimumVaultSealers)
	}
	for _, name := range slices.Sorted(maps.Keys(sealers)) {
		asks := sealers[name]
		reason, exempt := sealsWithoutAsking[name]
		switch {
		case asks && exempt:
			t.Errorf("%s asks for a recent sign-in and is also excused in sealsWithoutAsking (%q). Drop the entry.", name, reason)
		case !asks && !exempt:
			t.Errorf("%s seals a secret into the key vault and does not call auth.RequireRecentSignIn.\n"+
				"Saving a credential needs a recent sign-in. Call auth.RequireRecentSignIn before the seal, "+
				"or add the function to sealsWithoutAsking with the reason it must not ask.", name)
		}
	}
	for name := range sealsWithoutAsking {
		if _, found := sealers[name]; !found {
			t.Errorf("sealsWithoutAsking names %s, which no longer seals into the key vault. Drop the entry.", name)
		}
	}
}

// callsMatching reports whether body holds a call whose callee matches.
func callsMatching(info *types.Info, body ast.Node, matches func(*types.Func) bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		var ident *ast.Ident
		switch fun := call.Fun.(type) {
		case *ast.SelectorExpr:
			ident = fun.Sel
		case *ast.Ident:
			ident = fun
		default:
			return true
		}
		if fn, ok := info.Uses[ident].(*types.Func); ok && matches(fn) {
			found = true
		}
		return !found
	})
	return found
}

// isVaultPut matches keyvault.Vault.Put and the Put of every vault type the
// keyvault package declares.
func isVaultPut(fn *types.Func) bool {
	if fn.Name() != "Put" || fn.Pkg() == nil || fn.Pkg().Path() != keyvaultPackagePath {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() != nil
}

func isRecentSignInCheck(fn *types.Func) bool {
	return fn.Name() == "RequireRecentSignIn" && fn.Pkg() != nil && fn.Pkg().Path() == authPackagePath
}

// sealerName names a declaration as the census keys spell it: "Store.write"
// for a method, "storeSecret" for a function.
func sealerName(fn *ast.FuncDecl) string {
	if recv := receiverTypeName(fn); recv != "" {
		return recv + "." + fn.Name.Name
	}
	return fn.Name.Name
}
