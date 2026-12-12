// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Every file that destroys a credential after its commit also queues it for the vault's sweep.
//
// A failed keyvault.DeleteDetached only logs, so the vault_secret_retired row
// keyvault.Retire writes is the credential's last name. keyvault.Settle's caller
// and a direct vault Delete owe the same Retire. The check is per file, where a
// caller's transaction and its delete sit together; it cannot see a Retire in the
// wrong transaction.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// detachedDelete matches a vault destroy outside the keyvault package: the
// detached helpers, a Delete on a vault value, and a Delete handed a keyvault.Ref.
var detachedDelete = regexp.MustCompile(`\bkeyvault\.(?:DeleteDetached|Settle)\(|\b\w*[vV]ault(?:\(\))?\.Delete\(|\.Delete\([^)\n]*keyvault\.Ref\(`)

// detachedDeleteWords holds a word of every detachedDelete match, so a file without one is not scanned.
var detachedDeleteWords = requiredWords(detachedDelete)

// retireCall matches the queue write.
var retireCall = regexp.MustCompile(`\bkeyvault\.Retire\(`)

// namedUntilDestroyed are the callers whose refs a row keeps naming until the
// vault confirms the delete, so a sweep of their own finds them again.
//
// gatekit:fixture each file whose retry reads its refs from a row, with that row
var namedUntilDestroyed = map[string]string{
	"internal/modules/capture/channelcredentialreap.go": "the archived channel_connection row names its refs until credentials_destroyed_at is set, and channel_credential_reap retries from it",
	"internal/modules/activities/scheduling_secrets.go": "the erased-link pass deletes a meeting link before it clears link_ref and retries from the row; a link no row names goes through keyvault.Discard",
	"internal/compose/deploymentsecretseal.go":          "the settings row names the sealed deployment credential until its delete is confirmed, and the next boot retries from it",
	"internal/compose/controllerpayloadsweep.go":        "the outbound row names its payload ref until ClearPayloadRef, which runs after the delete, and the sweep retries from it",
	"internal/compose/controllermailwiring.go":          "the payload adapter's Delete serves callers that clear the payload ref only after it succeeds",
	"internal/compose/datareset_credentials.go":         "the data reset reads its refs from the rows it is about to wipe, and its orphan census finds them again on a rerun",
}

func TestEveryDetachedCredentialDeleteIsQueued(t *testing.T) {
	t.Parallel()
	callers := map[string]bool{}
	root := "internal"
	err := gatekit.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := gatekit.ReadFile(path)
		if err != nil {
			return err
		}
		if mayHoldFolded(string(body), detachedDeleteWords...) && detachedDelete.Match(body) {
			callers[filepath.ToSlash(path)] = retireCall.Match(body)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	// The tree destroys credentials after a commit in many modules, so an empty
	// census means the pattern went blind, not that nobody does.
	if len(callers) == 0 {
		t.Fatal("no vault delete found; the pattern no longer matches the tree")
	}
	for path, retires := range callers {
		if _, named := namedUntilDestroyed[path]; named || retires {
			continue
		}
		t.Errorf("%s destroys a credential after its commit but never calls keyvault.Retire.\n"+
			"Retire the ref in the transaction that stops naming it, so a failed delete stays queued for the "+
			"credential sweep. A ref sealed for a write that did not commit goes through keyvault.Discard.", path)
	}
	for path := range namedUntilDestroyed {
		if _, calls := callers[path]; !calls {
			t.Errorf("namedUntilDestroyed lists %s, which no longer deletes from the vault; drop the entry.", path)
		}
	}
}
