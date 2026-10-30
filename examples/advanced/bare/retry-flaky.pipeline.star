# Run everything, then give whatever failed two more tries, and only that.
#
# A basic plan can only rerun a whole step by rerunning the whole plan. Here
# the script sees which steps failed and decides what to do about each.
#
# Node is a pinned tool, so the steps name no image.

node = tool(
    "node",
    url = "https://nodejs.org/dist/v22.23.4/node-v22.23.4-{os}-{arch}.tar.gz",
    sha256 = {
        "amd64": "b8492284c76a54baf58d61668dd0e41ee0fc98adabf9503d30f05d08f55b4406",
        "arm64": "f7a1e486dbc8b286847815b477d4fb5e9fb963ed4489c3e1588853d685f589f9",
        "darwin/amd64": "efcc2b0db6f94bf53eddb038fe2b370277a042bd29e4f19b8f8e23598795b819",
        "darwin/arm64": "c9e1dbc748b33ed2d14f42445191ecaf14c56259c7a9a26d0042c49ec2b66428",
    },
    arch_names = {"amd64": "x64"},
    bin = ["node-v22.23.4-{os}-{arch}/bin"],
)

SUITES = ["unit", "api", "browser", "migrations"]
ATTEMPTS = 3

def suite(name):
    # cache = False: a test known to be flaky has no trustworthy stored result.
    return step("test " + name, tools = [node], run = "npm ci && npm run test:" + name, cache = False)

def pipeline(ctx):
    waiting = SUITES
    flaky = []
    for attempt in range(ATTEMPTS):
        results = parallel([suite(name) for name in waiting], allow_failure = True)
        failed = [r.name.removeprefix("test ") for r in results if not r.ok]
        if attempt > 0:
            # Passed on a retry: it works, but it is not reliable. Say so.
            flaky += [name for name in waiting if name not in failed]
        waiting = failed
        if not waiting:
            break

    if waiting:
        fail("still failing after {} attempts: {}".format(ATTEMPTS, ", ".join(waiting)))
    if flaky:
        run(step("note flaky", run = "echo 'passed only on retry: " + ", ".join(flaky) + "'", cache = False))
