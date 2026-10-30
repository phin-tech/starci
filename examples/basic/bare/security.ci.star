# Checks that ask "is anything in here dangerous": leaked secrets, known
# vulnerable dependencies, and a risky Dockerfile.
#
# The dependency audit talks to a vulnerability database that changes daily,
# so its result is never reused: yesterday's pass says nothing about today.
#
# The scanners are pinned tools, so the steps name no image.

gitleaks = tool(
    "gitleaks",
    url = "https://github.com/gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_{os}_{arch}.tar.gz",
    sha256 = {
        "amd64": "551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb",
        "arm64": "e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080",
        "darwin/amd64": "dfe101a4db2255fc85120ac7f3d25e4342c3c20cf749f2c20a18081af1952709",
        "darwin/arm64": "b40ab0ae55c505963e365f271a8d3846efbc170aa17f2607f13df610a9aeb6a5",
    },
    arch_names = {"amd64": "x64"},
)

# Linux only: the macOS archives are named differently.
trivy = tool(
    "trivy",
    url = "https://github.com/aquasecurity/trivy/releases/download/v0.76.1/trivy_0.76.1_Linux-{arch}.tar.gz",
    sha256 = {
        "amd64": "c7cbe3137fb8a48a17574bede3dd6beb16742d1e9772929940fc90082c39d9c0",
        "arm64": "e174dff2a6dba5e3ae41f8d0537a6324405bd08132497340304c6b20e0f16a1f",
    },
    arch_names = {"amd64": "64bit", "arm64": "ARM64"},
)

# Linux only: this release has no macOS build.
hadolint = tool(
    "hadolint",
    url = "https://github.com/hadolint/hadolint/releases/download/v2.15.1/hadolint-linux-{arch}",
    sha256 = {
        "amd64": "c7187db94eeeeca956519a6af171adc31453941a1e777961f6e680f697c8c507",
        "arm64": "f6198ef8090f404dbb771abfee086eb8c48ac177f30da7fd3510aca35b344b5d",
    },
    arch_names = {"amd64": "x86_64"},
)

def ci(ctx):
    return [
        step(
            "secrets",
            tools = [gitleaks],
            run = "gitleaks dir . --no-banner --redact",
        ),
        step(
            "dependencies",
            tools = [trivy],
            run = "trivy fs --scanners vuln --exit-code 1 --severity HIGH,CRITICAL .",
            inputs = ["**/package-lock.json", "**/go.sum", "**/uv.lock"],
            cache = False,
        ),
        step(
            "dockerfile",
            tools = [hadolint],
            run = "hadolint Dockerfile",
            inputs = ["Dockerfile"],
        ),
    ]
