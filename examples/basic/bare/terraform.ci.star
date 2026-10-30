# Infrastructure code: check formatting and validate each stack that changed.
#
# A stack is a directory under stacks/. Its step is given that stack and the
# shared modules, so a stack nobody touched keeps its earlier result.
#
# Terraform is a pinned tool, so the steps name no image.

terraform = tool(
    "terraform",
    url = "https://releases.hashicorp.com/terraform/1.9.8/terraform_1.9.8_{os}_{arch}.zip",
    sha256 = {
        "amd64": "186e0145f5e5f2eb97cbd785bc78f21bae4ef15119349f6ad4fa535b83b10df8",
        "arm64": "f85868798834558239f6148834884008f2722548f84034c9b0f62934b2d73ebb",
        "darwin/amd64": "be591e8c59c49d0cfbc7664d24910a4b43840b89d0a4bbca662149bbf0397e91",
        "darwin/arm64": "873d7b925d08578fb6bb9c12c7cd92ae73e289e07c360f2fdd69f9036b7baaab",
    },
)

def ci(ctx):
    steps = [step("fmt", tools = [terraform], run = "terraform fmt -check -recursive", inputs = ["**/*.tf"])]

    stacks = []
    for f in ctx.changed_files:
        parts = f.split("/")
        if parts[0] == "stacks" and len(parts) > 2 and parts[1] not in stacks:
            stacks.append(parts[1])

    for stack in sorted(stacks):
        steps.append(step(
            "validate " + stack,
            tools = [terraform],
            run = "cd stacks/{} && terraform init -backend=false -input=false && terraform validate".format(stack),
            inputs = ["stacks/" + stack, "modules"],
            # Terraform reads the plugin cache's directory from this variable,
            # and a bare step's cache is a directory that variable is set to.
            caches = {"terraform-plugins": "TF_PLUGIN_CACHE_DIR"},
        ))
    return steps
