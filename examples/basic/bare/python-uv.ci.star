# A Python project with uv and Python brought as tools. Lint, types and tests
# are separate steps so they run at the same time and are reused separately.
#
# The image form installs a system library (libpq5) with apt. A bare step has
# no image to install it into, so it comes from the machine: put it there
# (`apt-get install libpq5`) before the run.

uv = tool(
    "uv",
    url = "https://github.com/astral-sh/uv/releases/download/0.12.1/uv-{arch}-unknown-linux-gnu.tar.gz",
    sha256 = {
        "amd64": "90b2f223fb69d19db49e117da601f64978593417988530aa733d456141b4bcbb",
        "arm64": "769d373e146692c639b5fbaae33b331c297a32e03d30448772051902df52bbf4",
    },
    arch_names = {"amd64": "x86_64", "arm64": "aarch64"},
    bin = ["uv-{arch}-unknown-linux-gnu"],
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

PROJECT = ["pyproject.toml", "uv.lock"]

def py(name, command, inputs):
    return step(
        name,
        tools = [uv, python313],
        run = "uv sync --frozen && uv run --no-sync " + command,
        inputs = PROJECT + inputs,
        # Use the pinned Python; do not fetch another.
        env = {"UV_PYTHON_DOWNLOADS": "never"},
        caches = {"uv": "UV_CACHE_DIR"},
    )

def ci(ctx):
    return [
        py("format", "ruff format --check src tests", ["src/**/*.py", "tests/**/*.py"]),
        py("lint", "ruff check src tests", ["src/**/*.py", "tests/**/*.py"]),
        py("types", "pyright src", ["src/**/*.py"]),
        py("test", "pytest -q", ["src", "tests"]),
    ]
