# Run each package's tests, read the coverage each reports, and hold the
# commit to a floor.
#
# Each test step prints its coverage as its last line. The script reads the
# numbers back, so the rule ("nothing under 70, 80 overall") lives in one
# place and can be as particular as it needs to be.
#
# Python is a pinned, standalone build; the project installs into a virtual
# environment in the step's own workspace.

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

PACKAGES = ["core", "api", "cli"]
EACH_AT_LEAST = 70
OVERALL_AT_LEAST = 80

def pipeline(ctx):
    results = parallel([
        step(
            "test " + p,
            tools = [python313],
            run = "python -m venv .venv && . .venv/bin/activate && pip install -q -e '.[test]' && pytest -q --cov=src/{0} tests/{0} && coverage report --format=total".format(p),
            inputs = ["src/" + p, "tests/" + p, "pyproject.toml"],
        )
        for p in PACKAGES
    ])

    coverage = {r.name.removeprefix("test "): int(r.output.strip().splitlines()[-1]) for r in results}
    low = ["{} at {}%".format(p, c) for p, c in coverage.items() if c < EACH_AT_LEAST]
    total = 0
    for c in coverage.values():
        total += c
    overall = total // len(coverage)

    if low:
        fail("coverage below {}%: {}".format(EACH_AT_LEAST, ", ".join(low)))
    if overall < OVERALL_AT_LEAST:
        fail("overall coverage is {}%, below {}%".format(overall, OVERALL_AT_LEAST))
