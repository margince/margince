<!-- prose:plain -->
<!-- describes: .github/ci-image .github/actions/ci-image .github/workflows/lint-cache.yml scripts/ci-image-context.sh scripts/ci-image-digest.sh scripts/gate-tools-recipe.sh scripts/check-image-pins.sh .github/actions/go-module-cache -->
# The CI image

Both parts of `deterministic-gates` and of `backend-lint`, the jobs of the frontend lane and `uat` run
in one container image, `ghcr.io/margince/ci`. It holds Go, the gate binaries, Node with pnpm, the Chromium build
Playwright starts, and the Ubuntu packages Chromium needs. So when the image can be pulled, these jobs
install no toolchain and `uat` does not reach a package mirror. Without it they set up on the runner
as before (below). A mirror that stopped answering during a font fetch has
stopped a `uat` shard (the screen tests) before a test ran.

The rest of the merge gate is in [ci-pipeline.md](ci-pipeline.md).

## Every byte comes from a pin

[`.github/ci-image/Dockerfile`](../../.github/ci-image/Dockerfile) builds the image, and each input
has a pin in this tree:

| Input | Pin | What moves it |
|---|---|---|
| Ubuntu, Go and Node base images | tag and `@sha256` digest | Renovate, through its `dockerfile` manager. The `golang` image moves in the `go toolchain` group, with every other Go pin |
| Ubuntu packages | one time on `snapshot.ubuntu.com`, `ARG UBUNTU_SNAPSHOT`, and each package as `name=version` | the `Ubuntu` group in Renovate, once a week: the time and every package in one pull request |
| Gate binaries | the recipe `make -n tools` prints, so the versions stay in `backend/Makefile` | a change to that recipe |
| pnpm | `packageManager` in the root `package.json`, with its hash | the same change that moves pnpm for every other reader |
| Chromium | `PLAYWRIGHT_VERSION`, the browser build and its sha256, as `ARG` lines | a maintainer, when Playwright moves (below) |

The image is Ubuntu 24.04, read at one point in the history of the archive. So the same time and
pins give the same packages on every build, and `apt-get upgrade` patches the base image the same way
each time. The image replaces its own sources, which name the live archive, with the snapshot.

`snapshot.ubuntu.com` answers only over HTTPS, and the base image has no CA bundle until
`ca-certificates` is in. So `apt` starts on the bundle from the pinned Go image. It checks each index
against the Ubuntu archive key either way. A fetch tries 8 times, waiting up to 30 seconds between tries, so a
dead mirror fails the build in minutes. `apt-get update --error-on=any` fails on an index that never
came. Without it, `apt` only warns, and every pin then fails as a package it cannot find.

The snapshot limits how many files a GitHub runner may fetch, and a cold build fetched half its
packages and then got 503. So `apt` reads one source through a mirror list,
`/etc/apt/ubuntu-mirrors.list`. Its first entry is the live archive at `azure.archive.ubuntu.com`,
marked `type:deb`, so it serves package files and no index. Its second entry is the snapshot, which
serves every index and any file the live archive no longer holds.

`apt` checks each file against the SHA256 in the snapshot index, whichever host sent it. A file
with other bytes fails the build with "Hash Sum mismatch" and is not used. So the live archive
changes where bytes come from, and not which bytes the image holds.

Renovate reads two sources from Launchpad, which records what Ubuntu publishes. One is the newest
time the 24.04 archive changed, which is the snapshot time. The other is the versions of each
package published for 24.04, with their dates. The time and the versions move in one branch, because
`apt` cannot find a version newer than the time. The versions keep the wait of seven days. The time
has no date, so it never waits, and it is never older than the versions beside it.

The gate binaries are built with no C toolchain, so they do not need the newer C library of the Go
image. The Go and Node builds the image copies in are the upstream ones, which run on 24.04.

[`backend/gates/ciimagepins_test.go`](../../backend/gates/ciimagepins_test.go) holds the file to
these rules:

- every base image and every `COPY --from` image has a digest;
- `apt` reads every index from the snapshot, a live archive serves only files it checks, and every
  package has a version;
- every fetch over the network has a checksum that the build checks;
- nothing turns off the checksum database of Go or the signature check of Corepack;
- the managers in `renovate.json` find every pin.

Each rule has a case that breaks the file, and the case must fail.

Playwright gives no checksum for its browser. When the lockfile moves Playwright, the same gate fails.
It names the four `ARG` lines to set from the `browsers.json` of that release, and the sha256 of the
`chrome-headless-shell` archive.

## How a job finds the image

The tag is the sha256 of the build context, which
[`scripts/ci-image-context.sh`](../../scripts/ci-image-context.sh) writes: the Dockerfile, the tools
recipe and the pnpm pin. So the tag changes when an input does, and on no other change. There is no
rebuild on a schedule.

A run never takes an image by its tag. Any run of this repository that may write packages can move
the tag, a pull request's included. The digest that a build produced is saved in the Actions cache,
under a key made of the same hash. A run reads only the caches of its own ref, its base branch and
the default branch. A pull request therefore cannot write the entry that `main` or `develop` reads.

The `ci-image` job runs beside `changes`.
[`scripts/ci-image-digest.sh`](../../scripts/ci-image-digest.sh) asks the registry whether that
digest can be pulled with no login. The `container:` of a job pulls with no login too, so the job asks
the same way.

- **Found.** The job hands on `ghcr.io/margince/ci@sha256:<digest>`, and each job above sets that as
  its `container:`.
- **Missing, and the run can push.** The job builds the image with no registry layer cache, pushes it,
  saves its digest and hands it on. So a Renovate pull request runs on the image it brings.
- **Missing, and the run cannot push.** A pull request from a fork gets a token that can only read.
  The job hands on an empty name, with a warning.

These runs can push: a pull request from a branch of this repository, a merge queue run, and a run
started by hand. The `ci-image` jobs of `cache-warm.yml` and `lint-cache.yml` push on `main` and `develop`.
While the package needs a login to pull, every such run builds again. A run also builds again when
the cache holds no entry for its inputs, so a build takes the whole of a cold build.

An empty name runs each job on the runner. The steps marked
`if: needs.ci-image.outputs.pinned-image == ''` then install what the image would hold: Go, the gate
binaries, pnpm and Chromium. In the image, setup-go and setup-node get no version and use the tools in
the image. setup-node only restores its cache, and setup-go caches nothing. An image that needs a login to pull gives the same empty
name. So `ci` is correct with or without the image, and only slower without it.

`scripts/check-image-pins.sh` admits that one job output as a `container:`, read as it is or behind a
condition that falls back to the empty string. A lane may take it as a `ci-image` input. That input is
declared for `workflow_call` with no default but the empty one. A caller passes the job output, as
`ci.yml` and `main-health.yml` do; given nothing, the lane runs on the runner. Each `pinned-image` output
must come from the `ci-image` action.
The action refuses to hand on a name that does not end in a digest.

The script also scans `.github/actions/`. Its `./path` allowance lets a local action through, because
the repo versions its own code. That holds for the action's own ref, but not for the outside actions
it calls, which would come in with nobody reading them.

## Its own caches

Go keys a build on the folder it read, and golangci keys its cache on the path of the checkout. In
the image both differ from a bare runner, so an entry from one misses in the other. The image sets
`MARGINCE_CI_IMAGE`, and `go-build-cache` and `golangci-cache-key` add `in-image-` to their keys when
it is set. `cache-warm.yml` warms the image's entry. Its `plain` job runs on the runner only when the image
cannot be pulled, because the gating jobs then fall back to the runner. `lint-cache.yml` lints in the image when it can, so its golangci entry is the one
`backend-lint` reads.

`.github/actions/go-module-cache` adds `in-image-` to its key the same way.

`.github/actions/frontend-cache-key` adds no `in-image-`. The type check's cache names each file by its
path from that cache, so one entry serves both places. The compiler lint's cache names each file by its
full path. So the `frontend` job of `cache-warm.yml` writes it in the image, where `fe-quality` reads it.

If `ci-image` fails, or finds no image a job can pull, that job does not run. An entry written on the
runner would be the newest, and the readers in the image would load it and miss. With no new entry,
they keep the last one made in the image.
`backend/gates/frontendcacheplace_test.go` fails when a job that writes or reads this cache runs in a
container and another does not. It also fails when a caller of the frontend lane does not pass it the image.

## Which jobs stay on the runner

- The integration shards and `live-boot` start Docker Compose, which needs the Docker of the runner.
- `craftsmanship`, `craft-residue`, `secret-scan`, `license gate` and `sonarcloud` install no
  toolchain, or only Go for one small module. A pull would cost more than they save.
- `vuln` compiles nothing and reads no build cache, so a pull would cost more than it saves. The
  integration build job stays on the runner with the rest of its lane.
- `ci` reads the verdict and the `deterministic-gates` logs for the test budget, so a pull would cost
  more than the job.
