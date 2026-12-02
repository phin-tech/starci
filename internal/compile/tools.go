package compile

import (
	"fmt"
	"strings"

	"github.com/phin-tech/starci/internal/plan"
)

// toolFill fills in a tool's URL or bin directory for a compiled job, as a
// machine does (step.buildFor): {arch} is the name the tool gives the
// architecture, and {os} is linux, since a compiled job's tools are always the
// Linux builds, by the checksum for linux/<arch>.
func toolFill(arch string) func(string) string {
	return func(v string) string {
		return strings.ReplaceAll(strings.ReplaceAll(v, "{arch}", arch), "{os}", "linux")
	}
}

// toolInstall is the shell that puts one of a step's tools in dir, the way a
// machine does: download it, check it against the checksum the script pinned,
// and unpack it. sum is the checksum for the architecture, arch the name the
// tool's URL uses for it, and download where the file lands first. dir and
// download are shell, so they may name variables.
func toolInstall(t plan.Tool, sum, arch, download, dir string) []string {
	fill := toolFill(arch)
	return []string{
		fmt.Sprintf("mkdir -p \"%s\"", dir),
		fmt.Sprintf("curl -fsSL %s -o \"%s\"", shq(fill(t.URL)), download),
		fmt.Sprintf("echo \"%s  %s\" | sha256sum -c -", sum, download),
		unpackCommand(fill(t.URL), download, dir, t.Name),
	}
}
