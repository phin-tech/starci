# Build once, then decide from the binary what to test.
#
# build keeps out/; its result carries what it kept, and the script hands
# that on to every step after it. The binary is asked, by a step that is not
# given Go, which features it was built with, and only those are tested: the
# steps are chosen by what was built, which a fixed plan could not know.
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
    build = run(step("build", tools = [golang], run = "make build",
                     inputs = ["go.mod", "go.sum", "cmd", "internal", "Makefile"], keep = ["out"]))
    out = build.artifacts["out"]

    features = run(step("features", run = "./bin/app --features",
                        inputs = ["README.md"], artifacts = {"bin": out})).output.split()

    parallel([
        step("test " + f, run = "./e2e/run.sh " + f,
             inputs = ["e2e"], artifacts = {"bin": out})
        for f in features
    ])
