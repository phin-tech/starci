# One repository, several languages: run each language's checks only when
# files of that language changed.
#
# The rules are a table. Adding a language is adding a row. Every checker is a
# pinned tool, so no step names an image.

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

# Linux only.
ruff = tool(
    "ruff",
    url = "https://github.com/astral-sh/ruff/releases/download/0.17.3/ruff-{arch}-unknown-linux-gnu.tar.gz",
    sha256 = {
        "amd64": "2b0890f5a55900af741f133918c2656919bbf18c2ab7741b4ca8403a90e647a9",
        "arm64": "3f4639152c0e42bb5938e6c23d53d527a38f3133e000102934518f90529fa299",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["ruff-{arch}-unknown-linux-gnu"],
)

shellcheck = tool(
    "shellcheck",
    url = "https://github.com/koalaman/shellcheck/releases/download/v0.11.0/shellcheck-v0.11.0.{os}.{arch}.tar.gz",
    sha256 = {
        "amd64": "b7af85e41cc99489dcc21d66c6d5f3685138f06d34651e6d34b42ec6d54fe6f6",
        "arm64": "68a8133197a50beb8803f8d42f9908d1af1c5540d4bb05fdfca8c1fa47decefc",
        "darwin/amd64": "c2c15e08df0e8fbc374c335b230a7ee958c313fa5714817a59aa59f1aa594f51",
        "darwin/arm64": "339b930feb1ea764467013cc1f72d09cd6b869ebf1013296ba9055ab2ffbd26f",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["shellcheck-v0.11.0"],
)

# Linux only: this release has no macOS build.
hadolint = tool(
    "hadolint",
    url = "https://github.com/hadolint/hadolint/releases/download/v2.15.1/hadolint-linux-{arch}",
    sha256 = {
        "amd64": "c7187db94eeeeca956519a6af171adc31453941a1e777961f6e680f697c8c507",
        "arm64": "f6198ef8090f404dbb771abfee086eb8c48ac177f30da7fd3510aca35b344b5d",
    },
    arch_names = {"amd64": "x86_64"},
)

RULES = [
    # (name, file endings, tools, command)
    ("python", (".py", "pyproject.toml", "uv.lock"), [ruff], "ruff check ."),
    ("go", (".go", "go.mod", "go.sum"), [golang], "go vet ./... && go test ./..."),
    ("typescript", (".ts", ".tsx", "package.json"), [node], "npm ci && npx tsc --noEmit"),
    ("shell", (".sh",), [shellcheck], "shellcheck $(find . -name '*.sh')"),
    ("docker", ("Dockerfile",), [hadolint], "hadolint $(find . -name Dockerfile)"),
]

def ci(ctx):
    steps = []
    for name, endings, tools, command in RULES:
        # With no list of changes to go on, check everything.
        if not ctx.changed_files or any([f.endswith(endings) for f in ctx.changed_files]):
            steps.append(step(name, tools = tools, run = command))
    return steps
