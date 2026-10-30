# Checks that should be seen but should not block.
#
# The required checks stop the run if they fail. The advisory ones run
# alongside, never stop anything, and are summed up in one line at the end.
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

def check(name, command):
    return step(name, tools = [node], run = "npm ci >/dev/null && " + command)

def pipeline(ctx):
    advisory = parallel([
        check("bundle size", "npm run size-limit"),
        check("unused exports", "npm run knip"),
        check("spelling", "npm run cspell"),
    ], allow_failure = True)

    parallel([
        check("types", "npm run typecheck"),
        check("tests", "npm test"),
    ])

    grumbles = [r.name for r in advisory if not r.ok]
    if grumbles:
        run(step("advisory", run = "echo 'worth a look: " + ", ".join(grumbles) + "'", cache = False))
