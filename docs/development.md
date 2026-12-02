# Development

```sh
go test ./...          # the step tests run real containers
go test -short ./...   # without them
```

The engine tests run against the local engine with everything else. An engine
that needs a service to test against runs its tests when asked, with
`STARCI_TEST_<NAME>=1`.

The Temporal engine is compiled only with `-tags temporal`
([decision](adr/0004-an-engine-sdk-behind-a-build-tag.md)), so everything is
vetted and tested twice, with the tag and without:

```sh
go vet ./... && go test -short ./...
go vet -tags temporal ./... && go test -tags temporal -short ./...
```

Give gopls the tag, or it treats the engine as dead code: in its settings,
`"buildFlags": ["-tags=temporal"]`.

Without a server, the engine's workflow is tested under the SDK's test
environment, with a stand-in for running a step, and the histories in
`internal/engine/temporal/testdata` are replayed against it: a change that
would not replay them would strand runs in flight when a pool is upgraded.
Against a real server, when `STARCI_TEST_TEMPORAL_SERVER=1`, the shared
engine tests run, and so do placement between two machines, the refusal of
artifacts without a shared store, cancellation, and a machine killed partway
through a step of an advanced script, with another left to finish the run.
They connect as the SDK's environment says, with machines in the test's own
process (or the test binary run again, to be killed), each test on task
queues of its own:

```sh
STARCI_TEST_TEMPORAL_SERVER=1 TEMPORAL_ADDRESS=host:7233 \
  go test -tags temporal ./internal/engine/temporal
```

`STARCI_RECORD_HISTORY=1` as well writes the histories of the replay and
killed-machine runs to `testdata`, replacing what is there. `temporal server
start-dev` is enough of a server. On a Mac with a firewall that asks per
program, such as Little Snitch, allow connections to the server from any
program: every build of a test binary is a new one.

The Kubernetes engine is compiled only with `-tags kubernetes`. Its tests
need a kind cluster, which `dev/kind.sh` makes: three nodes, one labelled
`gpu=true`, Floci as the shared store, `/tmp/starci-kind` mounted on every
node for the repositories the tests make, and `starci:dev` loaded.
`dev/kind.sh image` rebuilds and loads the image after a change to what runs
in a pod (`starci pod`, `internal/step`). With the controller in the test's
own process:

```sh
dev/kind.sh
STARCI_TEST_KUBERNETES=1 go test -tags kubernetes ./internal/engine/kubernetes
```

They run the shared engine tests but for `network = False` and the two
services on one port, which the engine refuses or cannot put in one pod and
which have tests of their own, and placement between nodes, cancellation,
and a controller stopped partway through a run and another started. Kueue is
not in them yet.

The Temporal compile target writes a Go module. Building it against the Temporal
SDK, and running its workflow under the SDK's test environment with a stand-in
for `starci step`, needs the network to fetch the SDK, and runs when
`STARCI_TEST_TEMPORAL=1`:

```sh
STARCI_TEST_TEMPORAL=1 go test ./internal/compile -run TemporalModule
```

It does not use a Temporal server or a real step. Nothing yet kills a worker
partway through a step and checks that another resumes the run.

The Argo compile target writes YAML. Argo's own decoder and validator (a small
Go program built against Argo's module, which is downloaded) check every
example it can compile, and run when `STARCI_TEST_ARGO=1`:

```sh
STARCI_TEST_ARGO=1 go test ./internal/compile -run Argo
```

That shows the files are valid, not that a cluster runs them: nothing yet runs
one on kind or k3d, where native sidecars with Argo are still unchecked. What
each pod does is tested apart from a cluster: `run_test.go` plays a compiled
template's pods with the real `starci pod prepare` and `finish` and the main
containers' scripts, sharing nothing but a store, when `STARCI_TEST_S3` names
one (below); it is the test that artifacts and passes go from pod to pod.

The shared store's tests need an S3, and run when `STARCI_TEST_S3` names a
bucket there; the bucket is made if it is missing. [Floci](https://floci.io), a
local AWS emulator, is enough:

```sh
docker run -d --rm --name floci -p 4566:4566 floci/floci
AWS_ACCESS_KEY_ID=test AWS_SECRET_ACCESS_KEY=test \
STARCI_TEST_S3='s3://starci-test/v1?endpoint=localhost:4566&insecure=1&region=us-east-1' \
  go test ./internal/store/s3
```

They store and fetch results and blobs, and run steps on two machines that
share nothing but the bucket: one keeps an artifact, the other is handed it,
and a pass on one is reused on the other.

## This documentation

The pages in `docs/` are built with [Zensical](https://zensical.org/), which
reads `mkdocs.yml` and gives the Material for MkDocs look. `docs/examples` is a
copy of `examples/` made by the script, which also writes a page for each
example (`dev/docs-examples.py`): the script, and for a basic one what it
compiles to for GitHub Actions and for CircleCI. A new example has to be added
to the nav in `mkdocs.yml`, and the build says so if it is not. Building needs Go,
since the page of a basic example draws its plan with `starci plan`.

The release processes (`branches`, `events`, `wrapping-release-actions`,
`deploy-gate`, `canary`) are played from drawings in `docs/animations`, with
[dottie.js](https://dottie.phin.tech/dottie-js/); a page gets one by having a
drawing named for its example. See `dev/animations/README.md`.

```sh
dev/docs.sh serve   # while writing
dev/docs.sh         # the same build CI does; a broken link fails it
```

Zensical is before 1.0, so its version is pinned, in `dev/docs.sh` and in
`.github/workflows/docs.yml`.
