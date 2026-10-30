# Build once, and hand the binary to the steps that use it.
#
# A step sees its inputs and nothing else, so what build makes reaches the
# others only because the script says so: build keeps out/app, and each later
# step is handed it at a path of its own. artifact(build, "out/app") stands for
# what build will keep, and makes the step need build.
#
# The binary is kept by the hash of its content, and the steps handed it are
# keyed on that hash: change a comment, build runs again and makes the same
# binary, and the smoke tests are not run again.
#
# Go is a pinned tool. The smoke tests are bare steps too, so "a binary alone,
# without Go" is only true of them in that they are not given the tool.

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

def ci(ctx):
    build = step("build", tools = [golang], run = "CGO_ENABLED=0 go build -o out/app ./cmd/app",
                 inputs = ["go.mod", "go.sum", "cmd", "internal"], keep = ["out/app"])
    app = artifact(build, "out/app")
    return [
        build,
        # The binary alone: no tools.
        step("smoke", run = "./app --version",
             inputs = ["README.md"], artifacts = {"app": app}),
        # The binary beside the tests that drive it from outside.
        step("end to end", run = "APP=./bin/app ./e2e/run.sh",
             inputs = ["e2e"], artifacts = {"bin/app": app}),
    ]
