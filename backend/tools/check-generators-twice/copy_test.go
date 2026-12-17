// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// inCopy runs runInCopy with the copy under a temporary folder, and leaves
// the git variables as the test found them.
func inCopy(t *testing.T, root string, gate func(tree string) error) error {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	for _, name := range []string{"GIT_INDEX_FILE", "GIT_WORK_TREE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	return runInCopy(root, gate)
}

func TestACoreWorktreeInTheSharedConfigStillLetsTheCopyBeJudged(t *testing.T) {
	root := repository(t, map[string]string{"table_gen.txt": "committed\n", "count": "0"})
	if _, err := gitOut(root, nil, "config", "core.worktree", root); err != nil {
		t.Fatal(err)
	}
	counter := shell("counter", "n=$(($(cat count) + 1)); printf $n > count; printf $n > table_gen.txt")
	err := inCopy(t, root, func(tree string) error {
		return twice(tree, planFor([]string{"table_gen.txt"}, counter), log.New(io.Discard, "", 0))
	})
	if err == nil || !strings.Contains(err.Error(), "different bytes") {
		t.Fatalf("with core.worktree naming the tree, two runs in the copy that disagree gave %v, want a failure", err)
	}
}

func TestASecondRunCannotTakeTheCopyWhileTheFirstHoldsIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.lock")
	unlock, err := lockCopy(path)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := other.Close(); err != nil {
			t.Error(err)
		}
	}()
	probe := func() error { return syscall.Flock(int(other.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) }
	if err := probe(); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("a second lock while the first is held gave %v, want EWOULDBLOCK", err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	if err := probe(); err != nil {
		t.Fatalf("a second lock after the first was released gave %v", err)
	}
}

func TestTheCopyHoldsWhatASnapshotOfTheTreeHolds(t *testing.T) {
	root := repository(t, map[string]string{"table_gen.txt": "committed\n", ".gitignore": "node_modules/\nbuild/\n", "gone.txt": "x\n"})
	writeFiles(t, root, map[string]string{
		"table_gen.txt": "edited\n", "notes.txt": "mine\n",
		"frontend/node_modules/.vite/deps/react.js":  "live",
		"frontend/node_modules/.vite-temp/config.js": "live",
		"frontend/node_modules/pkg/index.js":         "module\n", "build/out.bin": "ignored\n",
	})
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	want, err := newWorktree(root, scratch)
	if err != nil {
		t.Fatal(err)
	}
	wantTree, err := want.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	err = inCopy(t, root, func(tree string) error {
		got, err := newWorktree(tree, t.TempDir())
		if err != nil {
			return err
		}
		gotTree, err := got.snapshot()
		if err != nil {
			return err
		}
		if gotTree != wantTree {
			t.Errorf("the copy snapshots as tree %s, the work tree as %s", gotTree, wantTree)
		}
		if got := readFile(t, filepath.Join(tree, "frontend/node_modules/pkg/index.js")); got != "module\n" {
			t.Errorf("the copy reads the installed package as %q, want the work tree's", got)
		}
		for _, dir := range []string{".vite", ".vite-temp"} {
			if _, err := os.Lstat(filepath.Join(tree, "frontend/node_modules", dir)); !os.IsNotExist(err) {
				t.Errorf("the generator copy shares %s with the dev server: %v", dir, err)
			}
		}
		if _, err := os.Stat(filepath.Join(tree, "build")); !os.IsNotExist(err) {
			t.Errorf("the copy holds an ignored folder that is not node_modules: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("the gate in the copy failed: %v", err)
	}
	dir, err := copyDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the copy is still there after the run: %v", err)
	}
}

func TestAGoWorkInTheTreeMovesIntoTheCopy(t *testing.T) {
	for path, want := range map[string]string{
		"/repo/go.work":         "/tmp/copy/go.work",
		"/repo/build/c/go.work": "/tmp/copy/build/c/go.work",
		"/elsewhere/go.work":    "/elsewhere/go.work",
		"/repo-other/go.work":   "/repo-other/go.work",
		"":                      "",
	} {
		if got := movedInto(path, "/repo", "/tmp/copy"); got != want {
			t.Errorf("movedInto(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestTwoRunsThatDisagreeInTheCopyFailAndTheTreeIsLeftAlone(t *testing.T) {
	root := repository(t, map[string]string{"table_gen.txt": "committed\n", "count": "0"})
	counter := shell("counter", "n=$(($(cat count) + 1)); printf $n > count; printf $n > table_gen.txt")
	err := inCopy(t, root, func(tree string) error {
		return twice(tree, planFor([]string{"table_gen.txt"}, counter), log.New(io.Discard, "", 0))
	})
	if err == nil || !strings.Contains(err.Error(), "different bytes") || !strings.Contains(err.Error(), "table_gen.txt") {
		t.Fatalf("two runs in the copy that wrote different bytes gave %v, want a failure naming table_gen.txt", err)
	}
	if got := readFile(t, filepath.Join(root, "table_gen.txt")); got != "committed\n" {
		t.Errorf("a run in the copy changed table_gen.txt in the work tree to %q", got)
	}
	if status, err := gitOut(root, nil, "status", "--porcelain"); err != nil || status != "" {
		t.Errorf("a run in the copy left the work tree with status %q (%v), want it clean", status, err)
	}
}
