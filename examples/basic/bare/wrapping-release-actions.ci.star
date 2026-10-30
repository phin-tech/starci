# Wrapping the release actions: docker/login-action with docker/build-push-action,
# and goreleaser/goreleaser-action. Releases are where a CI workflow has effects,
# so every wrapper here is `cache = False` (a pass says nothing about a
# publish that must happen) and the steps exist only for a tag.
#
# starci has no way yet to hand a step a secret. The empty `env` values below
# only name what each step needs; getting a real value to them is up to
# whatever runs the step, so treat this as the shape of the wrapper and not as
# something to run as it is.
#
# Go and goreleaser are pinned tools. Building and pushing an image needs
# Docker itself, so that one step uses the machine's own docker command.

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

# Linux only.
goreleaser_tool = tool(
    "goreleaser",
    url = "https://github.com/goreleaser/goreleaser/releases/download/v2.19.0/goreleaser_Linux_{arch}.tar.gz",
    sha256 = {
        "amd64": "ebc3194ad1d1b1787614405285a0039665cd4c5bd3305215a1b201600f90630b",
        "arm64": "ef33741b684c9f62d6a21e7a3c8b051f139ea7b1d301693b67cc819c46226d53",
    },
    arch_names = {"amd64": "x86_64"},
)

def docker_push(image, tags, registry = "ghcr.io", needs = []):
    """docker/login-action followed by docker/build-push-action."""
    full = ["{}/{}:{}".format(registry, image, t) for t in tags]
    return step(
        "push image",
        run = "echo \"$REGISTRY_TOKEN\" | docker login {} -u \"$REGISTRY_USER\" --password-stdin && docker build {} . && {}".format(
            registry,
            " ".join(["-t " + t for t in full]),
            " && ".join(["docker push " + t for t in full]),
        ),
        env = {"REGISTRY_USER": "", "REGISTRY_TOKEN": ""},
        cache = False,
        needs = needs,
    )

def goreleaser(version = "~> v2", args = "release --clean", needs = []):
    """goreleaser/goreleaser-action."""
    return step(
        "goreleaser",
        tools = [goreleaser_tool, golang],
        run = "goreleaser " + args,
        env = {"GITHUB_TOKEN": ""},
        cache = False,
        needs = needs,
    )

def ci(ctx):
    test = step("test", tools = [golang], run = "go test ./...", inputs = ["**/*.go", "go.mod", "go.sum"])
    steps = [test]
    if ctx.event == "tag":
        # v1.2.3 also moves the 1.2 and 1 tags a user may be following.
        version = ctx.tag.lstrip("v")
        tags = [version, ".".join(version.split(".")[:2]), version.split(".")[0], "latest"]
        steps += [
            docker_push("sam/app", tags, needs = [test]),
            goreleaser(needs = [test]),
        ]
    return steps
