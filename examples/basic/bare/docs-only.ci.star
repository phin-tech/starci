# Do nothing for a commit that only touches documentation.
#
# The plan is computed from what the commit changed, so "nothing to do" is an
# empty list, and the commit is marked as passing without anything starting.
#
# Python is a pinned, standalone build, so the step names no image.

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

DOCS = (".md", ".txt", ".rst")

def is_docs(path):
    return path.endswith(DOCS) or path.startswith("docs/")

def ci(ctx):
    if ctx.changed_files and all([is_docs(f) for f in ctx.changed_files]):
        return []
    # A virtual environment in the workspace: the tool's own directory is
    # shared and read-only, so nothing is installed into it.
    return [step("test", tools = [python313], run = "python -m venv .venv && . .venv/bin/activate && pip install -e . && pytest -q")]
