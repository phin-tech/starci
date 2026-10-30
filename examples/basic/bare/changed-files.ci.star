# What tj-actions/changed-files and dorny/paths-filter are used for, without
# an action: ask which of the changed files match some globs.
#
#   match_files(files, include = [], exclude = [])   the files that match
#   paths_filter(files, {name: [globs]})             a list of matches per name
#
# Both take a list of paths, here ctx.changed_files. Globs match the whole
# path: * stays inside a directory, ** does not, **/ may match no directory
# at all, {a,b} is either, and a pattern starting with ! takes away what it
# matches from the rest of its list.
#
# Every toolchain is a pinned tool, so no step names an image.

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

terraform = tool(
    "terraform",
    url = "https://releases.hashicorp.com/terraform/1.9.8/terraform_1.9.8_{os}_{arch}.zip",
    sha256 = {
        "amd64": "186e0145f5e5f2eb97cbd785bc78f21bae4ef15119349f6ad4fa535b83b10df8",
        "arm64": "f85868798834558239f6148834884008f2722548f84034c9b0f62934b2d73ebb",
        "darwin/amd64": "be591e8c59c49d0cfbc7664d24910a4b43840b89d0a4bbca662149bbf0397e91",
        "darwin/arm64": "873d7b925d08578fb6bb9c12c7cd92ae73e289e07c360f2fdd69f9036b7baaab",
    },
)

FILTERS = {
    "api": ["api/**", "!api/**/*.md"],
    "ui": ["ui/**/*.{ts,tsx,css}", "ui/package*.json"],
    "docs": ["docs/**", "**/*.md"],
    "infra": ["terraform/**", ".github/**"],
}

def ci(ctx):
    # With no list of changes to go on, everything counts as changed.
    changed = ctx.changed_files or ["api/", "ui/", "docs/", "terraform/"]
    hit = paths_filter(changed, FILTERS)
    steps = []

    if hit["api"]:
        steps.append(step("api tests", tools = [python313], run = "cd api && python -m venv .venv && . .venv/bin/activate && pip install -e . && pytest -q", inputs = ["api"]))
    if hit["ui"]:
        steps.append(step("ui tests", tools = [node], run = "cd ui && npm ci && npm test", inputs = ["ui"]))

    # Files, not just whether there were any: check only the Markdown that
    # changed, apart from the generated changelog. The linter is an npm
    # package, pinned by its version.
    markdown = match_files(changed, include = ["**/*.md"], exclude = ["CHANGELOG.md"])
    if markdown:
        steps.append(step(
            "markdown lint",
            tools = [node],
            run = "npx --yes markdownlint-cli2@0.24.0 " + " ".join(markdown),
            inputs = markdown,
        ))

    if hit["infra"]:
        steps.append(step("terraform fmt", tools = [terraform], run = "terraform fmt -check -recursive terraform", inputs = ["terraform"]))
    return steps
