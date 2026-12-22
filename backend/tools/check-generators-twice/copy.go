// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

// copyDir is the folder a run with -copy works in. Go keys a compiled package
// by its folder, so one path per checkout lets the next run reuse the build
// cache this run fills. The path holds no link: go compares a module's folder
// with the go.work that names it, and macOS links /var to /private/var.
func copyDir(root string) (string, error) {
	temp, err := filepath.EvalSymlinks(os.TempDir())
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(temp, "generators-twice-"+hex.EncodeToString(sum[:6])), err
}

// runInCopy runs the gate on a copy of root, so the generators write nothing
// another reader of root could see half-written. The copy is removed on exit
// and on an interrupt.
func runInCopy(root string, gate func(root string) error) (err error) {
	dir, err := copyDir(root)
	if err != nil {
		return err
	}
	unlock, err := lockCopy(dir + ".lock")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	go func() {
		<-stop
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "check-generators-twice: removing %s: %v\n", dir, err)
		}
		os.Exit(1)
	}()
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	tree := filepath.Join(dir, "tree")
	index := filepath.Join(dir, "index")
	if err := copyTree(root, tree, index); err != nil {
		return fmt.Errorf("copying the tree: %w", err)
	}
	// Every git call of the gate and of the generators reads the copy's index
	// and work tree. The real ones stay as the developer left them, and a
	// core.worktree in the shared config cannot point git back at the tree. A
	// go.work in the tree would build the generators' tests from it, so it moves.
	for name, value := range map[string]string{
		"GIT_INDEX_FILE": index, "GIT_WORK_TREE": tree, "GOWORK": movedInto(os.Getenv("GOWORK"), root, tree),
	} {
		restore, swapErr := swapEnv(name, value)
		if swapErr != nil {
			return swapErr
		}
		defer func() { err = errors.Join(err, restore()) }()
	}
	return gate(tree)
}

// lockCopy waits for the lock on path and answers the function that releases
// it. Two runs from one checkout share the copy's folder, and each removes it.
// The kernel drops the lock when the process ends, so a crash leaves none.
func lockCopy(path string) (func() error, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- a file next to the gate's own copy
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil { // #nosec G115 -- a file descriptor fits in an int
		return nil, errors.Join(err, file.Close())
	}
	return func() error {
		return errors.Join(syscall.Flock(int(file.Fd()), syscall.LOCK_UN), file.Close()) // #nosec G115 -- a file descriptor fits in an int
	}, nil
}

// movedInto answers path in the copy when it is under root, and path otherwise.
func movedInto(path, root, tree string) string {
	rel, err := filepath.Rel(root, path)
	if path == "" || err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return path
	}
	return filepath.Join(tree, rel)
}

// swapEnv sets name to value, or unsets it for an empty value, and answers
// the function that puts back what was there.
func swapEnv(name, value string) (func() error, error) {
	set := func(value string, present bool) error {
		if !present || value == "" {
			return os.Unsetenv(name)
		}
		return os.Setenv(name, value)
	}
	old, present := os.LookupEnv(name)
	return func() error { return set(old, present) }, set(value, true)
}

// copyTree copies the files a snapshot holds, tracked and untracked but not
// ignored, from root to tree. Git ignores the installed frontend packages, and
// the gen:* scripts need them, so each node_modules folder links to them.
// A .git file points the copy at root's repository, and index is a copy of the
// real index for the copy to write.
func copyTree(root, tree, index string) error {
	gitDir, err := gitOut(root, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	realIndex, err := gitOut(root, nil, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return err
	}
	files, err := gitList(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	for _, path := range files {
		if err := copyEntry(filepath.Join(root, path), filepath.Join(tree, path)); err != nil {
			return err
		}
	}
	ignored, err := gitList(root, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return err
	}
	for _, path := range ignored {
		path = strings.TrimSuffix(path, "/")
		if filepath.Base(path) != "node_modules" {
			continue
		}
		if err := linkEntries(filepath.Join(root, path), filepath.Join(tree, path)); err != nil {
			return err
		}
	}
	if err := copyFile(strings.TrimSpace(realIndex), index, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: "+strings.TrimSpace(gitDir)+"\n"), 0o600) // #nosec G703 -- a file in the gate's own copy
}

// linkEntries makes to a folder of links to the entries of from. A folder
// matches a `node_modules/` ignore rule, and a link does not. So the copy's
// snapshot leaves it out, as the tree's does.
func linkEntries(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o750); err != nil {
		return err
	}
	for _, entry := range entries {
		// A generator can replace the running dev server's React bundle through a shared cache.
		if entry.Name() == ".vite" || entry.Name() == ".vite-temp" {
			continue
		}
		if err := os.Symlink(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func gitList(root string, args ...string) ([]string, error) {
	listed, err := gitOut(root, nil, args...)
	if err != nil || listed == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00"), nil
}

// copyEntry copies one listed path. A tracked file the developer deleted is
// absent from a snapshot too, so it is left out.
func copyEntry(from, to string) error {
	info, err := os.Lstat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	case info.IsDir():
		return os.MkdirAll(to, 0o750)
	default:
		return copyFile(from, to, info.Mode().Perm())
	}
}

func copyFile(from, to string, perm fs.FileMode) (err error) {
	source, err := os.Open(from) // #nosec G304 -- a path git listed under the repository root
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm) // #nosec G304 -- a path in the gate's own copy
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, target.Close()) }()
	_, err = io.Copy(target, source)
	return err
}
