// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contractpkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestANameTwoPackagesDeclareIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"deals/api_gen.go":    "package dealsapi\n\ntype Owner struct{}\n",
		"contacts/api_gen.go": "package contactsapi\n\ntype Owner struct{}\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Read(dir); err == nil || !strings.Contains(err.Error(), "Owner") {
		t.Errorf("Read accepted Owner in two packages, so a caller could be sent to either; err = %v", err)
	}
}
