# A matrix is a loop. Here: every supported Python against two databases, with
# the combinations that make no sense left out by an ordinary `if`.
#
# Each Python is a pinned, standalone build: a tool of its own, so the matrix
# has no images to pull.

# CPython 3.11.18, a standalone build. Linux only.
python311 = tool(
    "python311",
    url = "https://github.com/astral-sh/python-build-standalone/releases/download/20261026/cpython-3.11.18%2B20261026-{arch}-unknown-linux-gnu-install_only.tar.gz",
    sha256 = {
        "amd64": "a87ee63646c8f8438b7af3954b2135ed2af91d033c631f12a8f20af903046d06",
        "arm64": "a344c887b04a309f292cac1ef7c7a85e39e11932ec301d635258c569d830861b",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["python/bin"],
)

# CPython 3.12.16, a standalone build. Linux only.
python312 = tool(
    "python312",
    url = "https://github.com/astral-sh/python-build-standalone/releases/download/20261026/cpython-3.12.16%2B20261026-{arch}-unknown-linux-gnu-install_only.tar.gz",
    sha256 = {
        "amd64": "6a79e922e50006b601f29e688407659da1c2b86ebcd4e9c7254cf234be8b89de",
        "arm64": "a945427411dc6851a1393533b74a4a1ac434321ae397f2ec69897a9b4fde032b",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["python/bin"],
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

PYTHONS = {"3.11": python311, "3.12": python312, "3.13": python313}
DATABASES = ["sqlite", "postgres"]

def ci(ctx):
    steps = []
    for python in sorted(PYTHONS):
        for db in DATABASES:
            # Postgres support was added for 3.12; nothing to test before it.
            if db == "postgres" and python == "3.11":
                continue
            steps.append(step(
                "py{} {}".format(python, db),
                tools = [PYTHONS[python]],
                run = "python -m venv .venv && . .venv/bin/activate && pip install -e '.[test]' && pytest -q",
                env = {"TEST_DATABASE": db},
                inputs = ["src", "tests", "pyproject.toml"],
            ))
    return steps
