# Split a test suite into shards sized by what a step measures.
#
# The first step counts the tests. The script then decides how many shards
# are worth starting: one for a small suite, more as it grows, never more than
# the machines can usefully run at once.
#
# Python is a pinned, standalone build.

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

VENV = "python -m venv .venv && . .venv/bin/activate && "
PER_SHARD = 200
MOST = 8

def pipeline(ctx):
    counted = run(step(
        "count tests",
        tools = [python313],
        run = VENV + "pip install -q -e . && pytest --collect-only -q | grep -c '::'",
        inputs = ["src", "tests", "pyproject.toml"],
    ))
    total = int(counted.output.strip().splitlines()[-1])
    shards = max(1, min(MOST, (total + PER_SHARD - 1) // PER_SHARD))

    parallel([
        step(
            "tests {}/{}".format(i + 1, shards),
            tools = [python313],
            run = VENV + "pip install -q -e . pytest-split && pytest -q --splits {} --group {}".format(shards, i + 1),
            inputs = ["src", "tests", "pyproject.toml"],
        )
        for i in range(shards)
    ])
