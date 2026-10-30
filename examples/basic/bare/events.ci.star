# One script for every reason a run starts.
#
# ctx.event says why: "push", "tag", "pull_request", "schedule" or "manual".
# The script answers with the steps for that reason. There is no separate
# list of triggers to keep in step with it; the one thing that has to be
# declared is a schedule, because nothing causes one.
#
# Node is a pinned tool: the steps name no image, so they run on the machine
# itself, and compiled for a CI tool they run on the runner with no Docker.

schedule("nightly", cron = "0 3 * * *")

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

def npm(name, command, **kwargs):
    return step(name, tools = [node], run = "npm ci && " + command, **kwargs)

def ci(ctx):
    lint = npm("lint", "npm run lint")
    test = npm("test", "npm test")
    checks = [lint, test]

    # The slow suite, and an audit against a database that changes daily:
    # once a night rather than on every push.
    if ctx.event == "schedule" and ctx.schedule == "nightly":
        return checks + [
            npm("end to end", "npm run test:e2e", needs = checks),
            npm("audit", "npm audit --audit-level=high", cache = False),
        ]

    # A tag is a release.
    if ctx.event == "tag":
        return checks + [npm("publish", "npm publish", needs = checks, cache = False)]

    # A pull request gets a preview to look at. Not from a fork: that would
    # be running a stranger's code with this repository's credentials.
    if ctx.event == "pull_request" and not ctx.pr.fork:
        return checks + [npm("preview", "npm run deploy:preview", needs = checks, cache = False)]

    # Pushes to main deploy to staging.
    if ctx.event == "push" and ctx.ref == "main":
        return checks + [npm("deploy staging", "npm run deploy:staging", needs = checks, cache = False)]

    return checks
