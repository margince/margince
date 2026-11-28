// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// The installation's company is read in one place. The company id lives in the
// installation_state row named by database.InstallationCompanyKey, and the
// platform/database package owns the lookup behind it. A second spelling of
// that row's name elsewhere is a second reader of the same fact: one that
// answers differently on the day the row's shape changes, and one that skips the
// proof every database handle takes before it runs a transaction.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	companyKeyLiteral = "installation_company"
	companyKeyOwner   = "internal/platform/database/workspaces.go"
)

func TestOnlyTheDatabasePackageSpellsTheCompanyKey(t *testing.T) {
	t.Parallel()
	paths, err := goFilesUnder("internal")
	if err != nil {
		t.Fatalf("walking internal: %v", err)
	}
	cmdPaths, err := goFilesUnder("cmd")
	if err != nil {
		t.Fatalf("walking cmd: %v", err)
	}
	paths = append(paths, cmdPaths...)
	if len(paths) < 500 {
		t.Fatalf("read %d production files, want at least 500: the walk lost the tree", len(paths))
	}
	owner := false
	for _, path := range paths {
		if isIntegrationTagged(path) {
			continue
		}
		src, err := gatekit.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		if !strings.Contains(string(src), companyKeyLiteral) {
			continue
		}
		if filepath.ToSlash(path) == companyKeyOwner {
			owner = true
			continue
		}
		t.Errorf("%s names the company key %q. Ask database.LiveWorkspace, database.InstallationWorkspace or the handle's Workspace; storekit writes the key through RecordInstallationTx.", filepath.ToSlash(path), companyKeyLiteral)
	}
	if !owner {
		t.Errorf("%s no longer names the company key, so this gate guards a literal nobody owns", companyKeyOwner)
	}
}
