// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

func shippedRoutingConfigPaths(root string) ([]string, error) {
	if err := gatekit.DeclareInputs(os.Getenv, filepath.Join(root, "config")); err != nil {
		return nil, err
	}
	// safe.directory is set on the command line because the global config is
	// ignored below, and a checkout owned by another user is refused without it.
	command := exec.Command("git", "-c", "safe.directory=*", "-C", root, "ls-files", "-z", "--", ":(glob)config/margince*.yaml")
	command.Env = pricingGitEnvironment()
	out, err := command.Output()
	if err != nil {
		if failed, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("list shipped configurations: %w: %s", err, strings.TrimSpace(string(failed.Stderr)))
		}
		return nil, fmt.Errorf("list shipped configurations: %w", err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	paths := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i, path := range paths {
		paths[i] = filepath.Join(root, filepath.FromSlash(path))
	}
	return paths, nil
}

func TestShippedRoutingConfigsIncludeNewSeedsAndExcludeOperatorFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		".gitignore":                      "config/margince.yaml\n",
		"config/margince.dev.yaml":        "seeds: {}\n",
		"config/margince.extra seed.yaml": "seeds: {}\n",
		"config/margince.yaml":            "operator: local\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"add", "--force", "--", ".gitignore", "config/margince.dev.yaml", "config/margince.extra seed.yaml"},
	} {
		command := exec.Command("git", append([]string{"-C", root}, args...)...)
		command.Env = pricingGitEnvironment()
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	got, err := shippedRoutingConfigPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(root, "config/margince.dev.yaml"), filepath.Join(root, "config/margince.extra seed.yaml")}
	if !slices.Equal(got, want) {
		t.Fatalf("shipped configurations = %v, want %v", got, want)
	}
}

func TestShippedRoutingConfigsReportARepositoryLookupFailure(t *testing.T) {
	if _, err := shippedRoutingConfigPaths(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("listing configurations in a missing repository succeeded")
	}
}

func pricingGitEnvironment() []string {
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "GIT_") })
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_TERMINAL_PROMPT=0")
}
