# Examples

Every script here is evaluated by the tests (`internal/plan/examples_test.go`),
which also check that each does what its comments say. Try one against any
checkout:

```sh
starci plan --file examples/basic/monorepo.ci.star --changed packages/api/src/main.ts
starci run ~/src/some-repo --file examples/basic/hello.ci.star
```

Most refer to scripts and files a real repository would have (`npm test`,
`./scripts/deploy.sh`), so they plan anywhere but only run where those exist.
The three `pi-gamebook` ones run as they are against that repository.

## Basic: `ci(ctx)` returns the steps

| | |
|---|---|
| [hello](basic/hello.ci.star) | The smallest script. |
| [diamond](basic/diamond.ci.star) | Steps that depend on each other, running Node as a pinned tool with no image. |
| [docs-only](basic/docs-only.ci.star) | Do nothing for a documentation commit. |
| [events](basic/events.ci.star) | One script for pushes, tags, pull requests, a nightly schedule and manual runs. |
| [branches](basic/branches.ci.star) | Publish from main only; `cache = False` for steps with effects. |
| [build-once](basic/build-once.ci.star) | Build a binary once and hand it to the steps that use it. |
| [matrix](basic/matrix.ci.star) | A matrix is a loop, with exclusions as an `if`. |
| [monorepo](basic/monorepo.ci.star) | Test only the packages a commit touched. |
| [polyglot](basic/polyglot.ci.star) | Per-language checks, chosen by which files changed. |
| [helpers](basic/helpers.ci.star) | Functions that return groups of steps. |
| [changed-files](basic/changed-files.ci.star) | `match_files` and `paths_filter`: what changed-files and paths-filter actions are for. |
| [wrapping-actions](basic/wrapping-actions.ci.star) | setup-node, trivy, hadolint and docker build as functions that return steps. |
| [wrapping-lint-actions](basic/wrapping-lint-actions.ci.star) | golangci-lint, ruff, shellcheck and actionlint, each run only when its kind of file changed. |
| [wrapping-release-actions](basic/wrapping-release-actions.ci.star) | Image push and goreleaser, for a tag only and never reused. |
| [changed-files-matrix](basic/changed-files-matrix.ci.star) | A job per service that changed, the usual use of a changed-files action. |
| [python-uv](basic/python-uv.ci.star) | A tool (uv), apt packages, and input patterns. |
| [services](basic/services.ci.star) | A database beside each test step, its own and ready before the step starts. |
| [go](basic/go.ci.star) | The Go toolchain as a pinned tool, with no image; builds for several platforms. |
| [rust](basic/rust.ci.star) | Cargo, with its caches kept between runs. |
| [terraform](basic/terraform.ci.star) | Validate each stack that changed. |
| [shell-scripts](basic/shell-scripts.ci.star) | Two small tools, one an archive and one a single binary. |
| [security](basic/security.ci.star) | Secrets, vulnerable dependencies, Dockerfile lint. |
| [gpu](basic/gpu.ci.star) | Shared base inputs plus per-step test files; a step that needs a GPU machine. |
| [placement](basic/placement.ci.star) | `on`, `prefer` and `avoid`. |
| [pi-gamebook](basic/pi-gamebook.ci.star) | A real repository's CI. |
| [pi-gamebook-tools](basic/pi-gamebook-tools.ci.star) | The same, on plain Debian with Bun as a tool. |

### Bare versions

`basic/bare/<name>.ci.star` and `advanced/bare/<name>.pipeline.star` are the same
examples with their toolchains brought as tools (see docs/tools.md), pinned by
checksum, and no image: the steps run on the machine itself, and compiled for a
CI tool they run on the runner with no Docker. The script above is the image
form; each page has a bare tab. Compiled bare versions are under
`basic/compiled/<target>/bare/`.

What each pins: Node, Go, Bun, Terraform, standalone Python builds (3.11 to
3.13), uv, shellcheck, hadolint, trivy, gitleaks, actionlint, ruff,
golangci-lint, goreleaser, jq. Each is pinned for Linux on amd64 and arm64, and
for macOS too where the publisher's file names allow it; a tool that is Linux
only says so above it. A Python project installs into a virtual environment in
its workspace, since a tool's own directory is shared and read-only.

No bare version: `hello` and `placement` (the smallest image steps), `services`
(Postgres is a container), `wrapping-actions` (it wraps actions that are
images), and `rust` (the Rust toolchain installs rather than unpacks).

### Compiled

Every basic script is also written out for GitHub Actions (which Forgejo and
Gitea read too), CircleCI, Argo and Temporal, to see what `starci compile`
makes of it. A script one of them cannot carry over (files handed from step to
step, packages, a service's files) has no file for it:

- `basic/compiled/github/<name>.yml`, from `starci compile`
- `basic/compiled/circleci/<name>.yml`, from `starci compile --target circleci`
- `basic/compiled/argo/<name>.yml`, from `starci compile --target argo` (the images it names are placeholders)
- `basic/compiled/temporal/<name>/`, a Go module from `starci compile --target temporal`

[events](basic/compiled/github/events.yml) is the one to read first for GitHub:
its jobs carry conditions and the workflow's `on:` is worked out from the
script. [services](basic/compiled/github/services.yml) shows a database
started and stopped by the job itself. Each file's header says what did not
carry over. [build-once](basic/compiled/github/build-once.yml) hands a binary
from job to job, and still does when the job that built it is skipped.
Advanced scripts cannot be compiled, so there are none for them.

`basic/compile.sh` writes them all again; `basic/compile.sh --check` fails if
any is not what its script compiles to now.

## Advanced: `pipeline(ctx)` runs steps and reacts

| | |
|---|---|
| [fanout](advanced/fanout.pipeline.star) | One step per test file, found by a step. |
| [shards](advanced/shards.pipeline.star) | Count the tests, then choose how many shards to run. |
| [affected](advanced/affected.pipeline.star) | Ask the build tool what a commit affects; test that. |
| [build-once](advanced/build-once.pipeline.star) | Build once, ask the binary what it was built with, test that. |
| [choose-by-step](advanced/choose-by-step.pipeline.star) | A step decides which heavy checks the commit needs. |
| [first-failure](advanced/first-failure.pipeline.star) | Cheap checks first, expensive ones only if they pass. |
| [retry-flaky](advanced/retry-flaky.pipeline.star) | Retry only what failed, and report what passed only on retry. |
| [tolerated](advanced/tolerated.pipeline.star) | Advisory checks that are reported but never block. |
| [coverage-gate](advanced/coverage-gate.pipeline.star) | Read numbers out of steps and hold the commit to a rule. |
| [deploy-gate](advanced/deploy-gate.pipeline.star) | Deploy from main, smoke test, roll back on failure. |
| [canary](advanced/canary.pipeline.star) | Widen a release stage by stage, withdrawing at the first bad sign. |
| [wait-until-ready](advanced/wait-until-ready.pipeline.star) | Poll until something is up, test it, always clean up. |
| [pi-gamebook](advanced/pi-gamebook.pipeline.star) | A real repository: fan out over its test files, retry failures. |
