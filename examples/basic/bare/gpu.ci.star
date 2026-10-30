# Tests that need different machines.
#
# Every test step shares a base set of inputs — the source — and adds the test
# files it actually runs. A step is then reused unless the source or its own
# tests changed, and the GPU tests ask for a machine that has one: compiled for
# GitHub, a runner with that label.
#
# uv and Python are pinned tools, and uv is told to use that Python and not to
# download another.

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

BASE = ["src/**/*.py", "pyproject.toml", "uv.lock", "tests/conftest.py"]

def pytest(name, files, on = {}, prefer = {}):
    return step(
        name,
        tools = [uv, python313],
        run = "uv sync --frozen && uv run pytest -q " + " ".join(files),
        inputs = BASE + files,
        env = {"UV_PYTHON_DOWNLOADS": "never"},
        caches = {"uv": "UV_CACHE_DIR"},
        on = on,
        prefer = prefer,
    )

def ci(ctx):
    return [
        pytest("unit", ["tests/test_runs.py", "tests/test_runs2.py"]),
        pytest("integration", ["tests/integration/**/*.py"], prefer = {"speed": "fast"}),
        # On a runner labelled gpu=true, when compiled for GitHub.
        pytest("gpu", ["tests/test_gpu.py"], on = {"gpu": "true"}),
    ]
