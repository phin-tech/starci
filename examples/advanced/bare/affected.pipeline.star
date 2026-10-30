# Ask the build tool what a commit affects, and test exactly that.
#
# Working out which packages depend on a changed file is the build tool's job,
# and it knows the import graph. One step asks it; the script acts on the
# answer. Nothing here has to be kept in step with the code.
#
# Go is a pinned tool, so the steps name no image.

golang = tool(
    "go",
    url = "https://go.dev/dl/go1.26.5.{os}-{arch}.tar.gz",
    sha256 = {
        "amd64": "5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053",
        "arm64": "fe4789e92b1f33358680864bbe8704289e7bb5fc207d80623c308935bd696d49",
        "darwin/amd64": "6231d8d3b8f5552ec6cbf6d685bdd5482e1e703214b120e89b3bf0d7bf1ef725",
        "darwin/arm64": "efb87ff28af9a188d0536ef5d42e63dd52ba8263cd7344a993cc48dd11dedb6a",
    },
    bin = ["go/bin"],
)

def pipeline(ctx):
    if not ctx.changed_files:
        run(step("test everything", tools = [golang], run = "go test ./..."))
        return

    asked = run(step(
        "affected packages",
        tools = [golang],
        # Every package that imports, directly or not, a package with a changed file.
        run = "./scripts/affected.sh " + " ".join(ctx.changed_files),
        # The answer depends on which files changed, which is not an input.
        cache = False,
    ))
    packages = [p for p in asked.output.splitlines() if p]
    if not packages:
        return

    # A handful of packages per step: one step each would spend longer
    # starting than testing.
    batch = 5
    parallel([
        step("test batch {}".format(i // batch + 1), tools = [golang], run = "go test " + " ".join(packages[i:i + batch]))
        for i in range(0, len(packages), batch)
    ])
