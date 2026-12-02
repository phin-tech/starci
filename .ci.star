# starci's own CI, written out for GitHub with `starci compile` (see
# .github/workflows/ci.yml, which says how to write it again).
#
# The toolchain is a pinned tool and the steps are bare, as in
# examples/basic/bare/go.ci.star. Tests that need Docker or a cluster are left
# to `go test ./...` and the STARCI_TEST_* tests (docs/development.md).

golang = tool(
    "go",
    url = "https://go.dev/dl/go1.26.5.{os}-{arch}.tar.gz",
    sha256 = {
        "amd64": "5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053",
        "arm64": "fe4789e92b1f33358680864bbe8704289e7bb5fc207d80623c308935bd696d49",
        "darwin/amd64": "6231d8d3b8f5552ec6cbf6d685bdd5482e1e703214b120e89b3bf0d7bf1ef725",
        "darwin/arm64": "efb87ff28af9a188d0536ef5d42e63dd52ba8263cd7344a993cc48dd11dedb6a",
    },
    bin = ["go/bin"],
)

# What the build embeds (crd.yaml, the Argo validator) and the tests read
# (testdata, the examples) are inputs as much as the code is.
SOURCES = ["**/*.go", "**/*.txt", "**/*.yaml", "**/testdata/**", "examples/**", "go.mod", "go.sum"]

def go(name, command, inputs = SOURCES, needs = []):
    return step(
        name,
        tools = [golang],
        run = command,
        inputs = inputs,
        needs = needs,
        caches = {"go-mod": "GOMODCACHE", "go-build": "GOCACHE"},
    )

def ci(ctx):
    # A tag and a branch's pushes are left out: main and pull requests are
    # what is checked.
    if ctx.event == "tag" or (ctx.event == "push" and ctx.ref != "main"):
        return []
    vet = go("vet", 'test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }; go vet ./... && go vet -tags kubernetes ./...')
    return [
        vet,
        go("test", "go test -short ./...", needs = [vet]),
        go("test kubernetes", "go test -tags kubernetes -short ./...", needs = [vet]),
        # Every compiled file is a copy of a script, and goes stale when the
        # script is edited without it.
        go(
            "compiled",
            'go build -o "$TMPDIR/starci" ./cmd/starci && STARCI="$TMPDIR/starci" sh examples/basic/compile.sh --check && "$TMPDIR/starci" compile --offline --check .github/workflows/ci.yml',
            inputs = ["."],
            needs = [vet],
        ),
    ]
