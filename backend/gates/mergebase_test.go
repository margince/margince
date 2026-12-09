// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// checkBaseRef is the branch a pull request merges into, which CI passes as
// CHECK_BASE_REF; origin/main when it is unset.
func checkBaseRef() string {
	if ref := os.Getenv("CHECK_BASE_REF"); ref != "" {
		return ref
	}
	return "origin/main"
}

// mergeBaseOrSkip answers the commit this branch left its base at, for a gate
// that judges what the branch changed. A checkout with no base skips the gate.
// CI sets GATES_REQUIRE_BASE=1, because there a missing base is a broken
// checkout and a skip would disarm the gate.
func mergeBaseOrSkip(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "-C", "..", "merge-base", "HEAD", checkBaseRef()).Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	if os.Getenv("GATES_REQUIRE_BASE") == "1" {
		t.Fatalf("no %s to diff against, and GATES_REQUIRE_BASE=1. Fetch the base ref "+
			"(checkout fetch-depth) rather than letting this gate skip", checkBaseRef())
	}
	t.Skipf("no %s to diff against; this gate judges what a branch changed", checkBaseRef())
	return ""
}
