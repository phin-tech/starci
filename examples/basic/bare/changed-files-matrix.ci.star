# The usual use of a changed-files action: build a matrix from it. One job per
# service that changed, each with its own toolchain and command.
#
# In a workflow that takes a job to find the changes, write them to an output,
# and read that back in `strategy.matrix`. Here the list is there already, and
# a matrix is a loop. The toolchains are pinned tools, so no step names an image.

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

node = tool(
    "node",
    url = "https://nodejs.org/dist/v22.23.4/node-v22.23.4-{os}-{arch}.tar.gz",
    sha256 = {
        "amd64": "b8492284c76a54baf58d61668dd0e41ee0fc98adabf9503d30f05d08f55b4406",
        "arm64": "f7a1e486dbc8b286847815b477d4fb5e9fb963ed4489c3e1588853d685f589f9",
        "darwin/amd64": "efcc2b0db6f94bf53eddb038fe2b370277a042bd29e4f19b8f8e23598795b819",
        "darwin/arm64": "c9e1dbc748b33ed2d14f42445191ecaf14c56259c7a9a26d0042c49ec2b66428",
    },
    arch_names = {"amd64": "x64"},
    bin = ["node-v22.23.4-{os}-{arch}/bin"],
)

# CPython 3.13.18, a standalone build. Linux only.
python313 = tool(
    "python313",
    url = "https://github.com/astral-sh/python-build-standalone/releases/download/20261026/cpython-3.13.18%2B20261026-{arch}-unknown-linux-gnu-install_only.tar.gz",
    sha256 = {
        "amd64": "126343c54daff4068efc1ac269518d0cc202d57857794948103dd1454e8881be",
        "arm64": "b48451865bde9a39e2f3e71d7fdcbf1f32615f50f24d78dc50d04ede6501cf81",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["python/bin"],
)

SERVICES = {
    "billing": {"path": "services/billing", "tools": [golang], "test": "go test ./..."},
    "search": {"path": "services/search", "tools": [python313], "test": "python -m venv .venv && . .venv/bin/activate && pip install -e . && pytest -q"},
    "web": {"path": "services/web", "tools": [node], "test": "npm ci && npm test"},
}

# Changes to these affect every service.
SHARED = ["libs/**", "proto/**", ".ci.star"]

def ci(ctx):
    files = ctx.changed_files
    everything = not files or match_files(files, include = SHARED)

    # A filter for each service: its own directory, except its docs.
    hit = paths_filter(files, {name: [s["path"] + "/**", "!" + s["path"] + "/**/*.md"] for name, s in SERVICES.items()})

    steps = []
    for name in sorted(SERVICES):
        if everything or hit[name]:
            s = SERVICES[name]
            steps.append(step(
                "test " + name,
                tools = s["tools"],
                run = "cd {} && {}".format(s["path"], s["test"]),
                inputs = [s["path"]] + SHARED[:2],
            ))
    return steps
