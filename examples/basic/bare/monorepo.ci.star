# A monorepo: test only the packages a commit touched.
#
# Each package's step is given that package's directory and the shared library
# as inputs, so a result is also reused whenever those are unchanged, even if
# the commit touched something else entirely.
#
# Node is a pinned tool: the steps name no image, so they run on the machine
# itself, and compiled for a CI tool they run on the runner with no Docker.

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

PACKAGES = ["api", "web", "worker"]
SHARED = ["libs/common", "package.json", "package-lock.json"]

def test(package):
    return step(
        "test " + package,
        tools = [node],
        run = "npm ci && npm test --workspace packages/" + package,
        inputs = ["packages/" + package] + SHARED,
        # npm's cache directory, kept between runs on the machine.
        caches = {"npm": "npm_config_cache"},
    )

def ci(ctx):
    touched = [f.split("/")[1] for f in ctx.changed_files if f.startswith("packages/") and f.count("/") >= 2]

    # A change to something every package depends on means all of them.
    shared_changed = any([f.startswith("libs/") or f in SHARED for f in ctx.changed_files])
    if shared_changed or not ctx.changed_files:
        touched = PACKAGES

    return [test(p) for p in PACKAGES if p in touched]
