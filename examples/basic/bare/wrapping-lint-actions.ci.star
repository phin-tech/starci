# Wrapping the linting actions: golangci/golangci-lint-action, astral-sh/ruff-action,
# ludeeus/action-shellcheck, rhysd/actionlint. Each is a tool and a command, so
# each wrapper is a pinned tool and the flags the action would have passed.
#
# Like the actions, each lints only what it is about: a step's inputs are the
# files of its kind, so a commit that touches none of them skips it.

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

golangci_lint_tool = tool(
    "golangci-lint",
    url = "https://github.com/golangci/golangci-lint/releases/download/v2.15.0/golangci-lint-2.15.0-{os}-{arch}.tar.gz",
    sha256 = {
        "amd64": "9b7fe6a6bf6334b98decf8d86b11415ea7889afdabdd1959fdce23af2a9ebcea",
        "arm64": "b4d8f17068b35ee6060cc2f69a16fb48740d706fbba81661c318649c114a6998",
        "darwin/amd64": "767b899a28285e88ded2823d5dcc4bc5ef681173eb2d80f029a7b17ee4ece3b8",
        "darwin/arm64": "d1e409481a8ca846c4bc97e781eb5cb1bd5c23353a0b3977a1cbda1b1b6447d5",
    },
    bin = ["golangci-lint-2.15.0-{os}-{arch}"],
)

# Linux only.
ruff_tool = tool(
    "ruff",
    url = "https://github.com/astral-sh/ruff/releases/download/0.17.3/ruff-{arch}-unknown-linux-gnu.tar.gz",
    sha256 = {
        "amd64": "2b0890f5a55900af741f133918c2656919bbf18c2ab7741b4ca8403a90e647a9",
        "arm64": "3f4639152c0e42bb5938e6c23d53d527a38f3133e000102934518f90529fa299",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["ruff-{arch}-unknown-linux-gnu"],
)

shellcheck_tool = tool(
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

actionlint_tool = tool(
    "actionlint",
    url = "https://github.com/rhysd/actionlint/releases/download/v1.7.12/actionlint_1.7.12_{os}_{arch}.tar.gz",
    sha256 = {
        "amd64": "8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8",
        "arm64": "325e971b6ba9bfa504672e29be93c24981eeb1c07576d730e9f7c8805afff0c6",
        "darwin/amd64": "5b44c3bc2255115c9b69e30efc0fecdf498fdb63c5d58e17084fd5f16324c644",
        "darwin/arm64": "aba9ced2dee8d27fecca3dc7feb1a7f9a52caefa1eb46f3271ea66b6e0e6953f",
    },
)

def golangci_lint(args = "", working_directory = "."):
    """golangci/golangci-lint-action."""
    return step(
        "golangci-lint",
        tools = [golangci_lint_tool, golang],
        run = "cd {} && golangci-lint run {}".format(working_directory, args),
        inputs = [working_directory + "/**/*.go", working_directory + "/go.mod", working_directory + "/go.sum", working_directory + "/.golangci.y*ml"],
        caches = {"golangci-lint": "GOLANGCI_LINT_CACHE", "go-build": "GOCACHE"},
    )

def ruff(args = "check", src = "."):
    """astral-sh/ruff-action."""
    return step(
        "ruff",
        tools = [ruff_tool],
        run = "ruff {} {}".format(args, src),
        inputs = ["**/*.py", "pyproject.toml", "ruff.toml"],
    )

def shellcheck(severity = "warning", ignore_paths = []):
    """ludeeus/action-shellcheck."""
    skip = " ".join(["-not -path './{}/*'".format(p) for p in ignore_paths])
    return step(
        "shellcheck",
        tools = [shellcheck_tool],
        run = "find . -name '*.sh' {} -exec shellcheck --severity={} {{}} +".format(skip, severity),
        inputs = ["**/*.sh"],
    )

def actionlint():
    """rhysd/actionlint, for the workflows this repository still has."""
    return step(
        "actionlint",
        tools = [actionlint_tool],
        run = "actionlint",
        inputs = [".github/workflows"],
    )

# What each linter is about, for deciding from the changed files which to run.
ABOUT = {
    "golangci-lint": ["**/*.go", "go.mod", "go.sum", ".golangci.y*ml"],
    "ruff": ["**/*.py", "pyproject.toml", "ruff.toml"],
    "shellcheck": ["**/*.sh"],
    "actionlint": [".github/workflows/**"],
}

def ci(ctx):
    linters = {
        "golangci-lint": golangci_lint(args = "--timeout 5m"),
        "ruff": ruff(),
        "shellcheck": shellcheck(ignore_paths = ["vendor"]),
        "actionlint": actionlint(),
    }

    # With no list of changes to go on, run them all.
    if not ctx.changed_files:
        return list(linters.values())
    hit = paths_filter(ctx.changed_files, ABOUT)
    return [linters[name] for name in linters if hit[name]]
