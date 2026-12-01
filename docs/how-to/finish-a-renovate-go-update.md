<!-- describes: scripts/check-go-work-sum.sh renovate.json -->
# Finish a Renovate Go update

Renovate updates the Go modules in one pull request, `Update go dependencies (non-major)`, on the
branch `renovate/go-dependencies-(non-major)`. It runs `go mod tidy` in each module, so `go.mod` and
`go.sum` are right. It cannot run `make install`, so it leaves `go.work.sum` without the workspace
checksums that `make install` writes. The `go-work-sum` gate fails such a pull request, and it is right
to: a missing checksum breaks a project that pins this repository as a submodule.

So a maintainer or the nightly maintenance session finishes each Go update. No CI job pushes to a Renovate
branch.

## Steps

1. Find the open Go update. It carries the `dependencies` label and the title above.
2. Check out its branch and fill in the checksums:

   ```sh
   git fetch origin 'renovate/go-dependencies-(non-major)'
   git switch --detach FETCH_HEAD
   make install
   make go-work-sum
   ```

   `make go-work-sum` prints `OK` once `go.work.sum` holds what `make install` leaves behind. The
   checkout is detached, so the steps run again for the next update with no branch to clean up.
3. Check the changed libraries against the code that uses them. A library may change an interface
   the app implements. Fix its adapters in this pull request. Run `make -C backend gen` for the
   generated files, then `make check` for the full merge gate.
4. Commit `go.work.sum`, compatibility fixes and generated files together with the dependency update.
5. Push it to the Renovate branch:

   ```sh
   git push origin 'HEAD:renovate/go-dependencies-(non-major)'
   ```

6. Merge the pull request the same day, once its required checks are green. Use a squash merge, as for any
   other pull request.

## Why the same day

Renovate merges its own pull requests, but it stops rebasing a branch that someone else pushed to. A
finished Go update that waits falls behind `main` and gets no help from Renovate. If it falls behind
anyway, bring it level from the same detached checkout:

```sh
git fetch origin main
git merge origin/main
make install
make go-work-sum
```

The merge can bring code that uses a changed library in a new way, so repeat steps 3 to 5 before you
push. If those checks change no file, skip step 4 and push the merge. Then go back to step 6.
