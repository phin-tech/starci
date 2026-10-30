# pi-gamebook's CI as a plan: the same things its Forgejo Actions workflow
# does, as two steps that can run at the same time on different machines.
#
# Bun is a pinned tool, so the steps name no image.

bun = tool(
    "bun",
    url = "https://github.com/oven-sh/bun/releases/download/bun-v1.3.14/bun-{os}-{arch}.zip",
    sha256 = {
        "amd64": "951ee2aee855f08595aeec6225226a298d3fea83a3dcd6465c09cbccdf7e848f",
        "arm64": "a27ffb63a8310375836e0d6f668ae17fa8d8d18b88c37c821c65331973a19a3b",
        "darwin/amd64": "4183df3374623e5bab315c547cfa0974533cd457d86b73b639f7a87974cd6633",
        "darwin/arm64": "d8b96221828ad6f97ac7ac0ab7e95872341af763001e8803e8267652c2652620",
    },
    arch_names = {"amd64": "x64", "arm64": "aarch64"},
    bin = ["bun-{os}-{arch}"],
)

# What the type-checker and the tests read. A commit that changes nothing
# under these paths (the README, the CI config) reuses the last passing result.
SOURCES = ["src", "test", "rules", "index.ts", "omp.ts", "package.json", "bun.lock", "tsconfig.json"]

def bun_step(name, command):
    return step(
        name,
        tools = [bun],
        run = "bun install --frozen-lockfile && " + command,
        inputs = SOURCES,
        caches = {"bun": "BUN_INSTALL_CACHE_DIR"},
    )

def ci(ctx):
    return [
        bun_step("check", "bun run check"),
        bun_step("test", "bun test"),
    ]
