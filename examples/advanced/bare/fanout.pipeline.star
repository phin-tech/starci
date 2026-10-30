# Fan out over something a step finds out.
#
# How many test steps there are is not written here. One step lists the test
# files as they are at this commit, and the script starts a step for each.
# Add a test file and it gets its own step, with no change to this script.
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

SOURCE = ["src", "pyproject.toml"]

def pipeline(ctx):
    listing = run(step("list tests", run = "cd tests && ls test_*.py", inputs = ["tests/test_*.py"]))
    files = listing.output.splitlines()

    parallel([
        step(
            "pytest " + f,
            tools = [python313],
            run = "python -m venv .venv && . .venv/bin/activate && pip install -q -e . && pytest -q tests/" + f,
            # Each step is given the source and its one test file, so editing
            # one test file reruns one step.
            inputs = SOURCE + ["tests/" + f, "tests/conftest.py"],
        )
        for f in files
    ])
