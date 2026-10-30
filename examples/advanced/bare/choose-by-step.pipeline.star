# Let a step decide what the rest of the run is.
#
# The first step inspects the commit and prints one word per kind of work it
# calls for. Which heavy checks run is then a question for the repository's
# own tooling, answered at this commit, not a list kept here by hand.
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

# What each word leads to.
CHECKS = {
    "migrations": ("migration dry run", "npm run migrate:check"),
    "api": ("contract tests", "npm run test:contract"),
    "ui": ("visual regression", "npm run test:visual"),
    "deps": ("licence audit", "npm run licences"),
}

def pipeline(ctx):
    run(step("unit", tools = [node], run = "npm ci && npm test"))

    asked = run(step("classify", tools = [node], run = "node scripts/classify-change.js", cache = False))
    wanted = [w for w in asked.output.split() if w in CHECKS]

    parallel([
        step(CHECKS[w][0], tools = [node], run = "npm ci && " + CHECKS[w][1])
        for w in wanted
    ])
