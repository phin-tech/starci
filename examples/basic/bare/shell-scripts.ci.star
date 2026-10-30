# Lint the shell scripts in a repository, with two small tools and no image.
# The step sees only the scripts.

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

# A single binary rather than an archive: it is saved under the tool's name.
jq = tool(
    "jq",
    url = "https://github.com/jqlang/jq/releases/download/jq-1.8.1/jq-linux-{arch}",
    sha256 = {
        "amd64": "020468de7539ce70ef1bceaf7cde2e8c4f2ca6c3afb84642aabc5c97d9fc2a0d",
        "arm64": "6bc62f25981328edd3cfcfe6fe51b073f2d7e7710d7ef7fcdac28d4e384fc3d4",
    },
)

def ci(ctx):
    return [
        step(
            "shellcheck",
            tools = [shellcheck],
            run = "shellcheck scripts/*.sh",
            inputs = ["scripts/*.sh"],
        ),
        step(
            "json is valid",
            tools = [jq],
            run = "for f in config/*.json; do jq empty \"$f\" || exit 1; done",
            inputs = ["config/*.json"],
        ),
    ]
