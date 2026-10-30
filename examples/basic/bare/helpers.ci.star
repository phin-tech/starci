# Scripts are programs: repeated shapes become functions, and a "template" is
# a function that returns steps.
#
# The toolchains are pinned tools, so no step names an image.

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

def lint_test_build(name, tools, directory, lint, test, build):
    """The usual three steps for one component, chained."""
    common = dict(tools = tools, inputs = [directory])
    in_dir = "cd {} && ".format(directory)
    lint_step = step(name + " lint", run = in_dir + lint, **common)
    test_step = step(name + " test", run = in_dir + test, **common)
    build_step = step(name + " build", run = in_dir + build, needs = [lint_step, test_step], **common)
    return [lint_step, test_step, build_step]

# Python's tool directory is shared and read-only, so a project installs into a
# virtual environment in its own workspace.
VENV = "python -m venv .venv && . .venv/bin/activate && "

def ci(ctx):
    components = {
        "ui": lint_test_build("ui", [node], "ui", "npm ci && npm run lint", "npm ci && npm test", "npm ci && npm run build"),
        "api": lint_test_build("api", [python313], "api", VENV + "pip install ruff && ruff check .", VENV + "pip install -e . && pytest -q", VENV + "pip install build && python -m build"),
    }

    # Keep the components this commit touched; all of them if it is not known.
    wanted = [name for name in components if name in ctx.changed_dirs] or list(components)
    steps = []
    for name in wanted:
        steps += components[name]
    return steps
