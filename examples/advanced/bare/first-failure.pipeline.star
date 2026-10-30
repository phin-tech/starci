# Cheap checks first; expensive ones only if they pass.
#
# Layers by cost, each a batch run together. A formatting mistake is reported
# in seconds, and no machine spends ten minutes on an integration suite for a
# commit that would have been sent back anyway.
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

SETUP = "python -m venv .venv && . .venv/bin/activate && pip install -q -e '.[dev]' && "

def py(name, command, **kwargs):
    return step(name, tools = [python313], run = SETUP + command, **kwargs)

def pipeline(ctx):
    # Seconds.
    parallel([
        py("format", "ruff format --check ."),
        py("lint", "ruff check ."),
    ])
    # A minute.
    parallel([
        py("types", "pyright src"),
        py("unit", "pytest -q tests/unit"),
    ])
    # Ten minutes, and wants a big machine.
    run(py("integration", "pytest -q tests/integration", prefer = {"speed": "fast"}))
