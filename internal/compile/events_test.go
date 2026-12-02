package compile

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func compileEvents(t *testing.T, src string) string {
	t.Helper()
	out, err := GitHubEvents("ci.star", []byte(src), Options{Source: "ci.star"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// jobLine returns the `if:` of a job, or "" if it has none.
func jobCondition(t *testing.T, out, id string) string {
	t.Helper()
	i := strings.Index(out, "\n  "+id+":\n")
	if i < 0 {
		t.Fatalf("no job %q in:\n%s", id, out)
	}
	rest := out[i+1:]
	if j := strings.Index(rest, "    steps:\n"); j >= 0 {
		rest = rest[:j]
	}
	m := regexp.MustCompile(`(?m)^    if: \$\{\{ (.*) \}\}$`).FindStringSubmatch(rest)
	if m == nil {
		return ""
	}
	return m[1]
}

func TestAScriptThatIgnoresEventsRunsOnAllOfThem(t *testing.T) {
	out := compileEvents(t, `
def ci(ctx):
    return [step("test", image = "alpine:3", run = "true")]
`)
	wants(t, out, "on:\n  push:\n    branches: ['**']\n    tags: ['**']\n  pull_request:\n  workflow_dispatch:\n")
	if cond := jobCondition(t, out, "test"); cond != "" {
		t.Errorf("a step that always runs was given the condition %q", cond)
	}
	if strings.Contains(out, "schedule:") {
		t.Error("a script with no schedule got a schedule trigger")
	}
}

func TestStepsForSomeEventsBecomeConditionalJobs(t *testing.T) {
	out := compileEvents(t, `
schedule("nightly", cron = "0 3 * * *")
schedule("weekly", cron = "0 4 * * 1")

def ci(ctx):
    test = step("test", image = "alpine:3", run = "true")
    steps = [test]
    if ctx.event == "tag":
        steps.append(step("publish", image = "alpine:3", run = "true", needs = [test]))
    if ctx.event == "push" and ctx.ref == "main":
        steps.append(step("deploy", image = "alpine:3", run = "true", needs = [test]))
    if ctx.event == "push":
        steps.append(step("on any push", image = "alpine:3", run = "true"))
    if ctx.event == "pull_request" and not ctx.pr.fork:
        steps.append(step("preview", image = "alpine:3", run = "true"))
    if ctx.event == "pull_request":
        steps.append(step("label", image = "alpine:3", run = "true"))
    if ctx.schedule == "nightly":
        steps.append(step("soak", image = "alpine:3", run = "true"))
    if ctx.event in ("schedule", "manual"):
        steps.append(step("audit", image = "alpine:3", run = "true"))
    return steps
`)
	wants(t, out, "  schedule:\n    - cron: \"0 3 * * *\"\n    - cron: \"0 4 * * 1\"\n  workflow_dispatch:\n")
	for id, want := range map[string]string{
		"test":        "",
		"publish":     "(github.event_name == 'push' && github.ref_type == 'tag')",
		"deploy":      "(github.event_name == 'push' && github.ref == 'refs/heads/main')",
		"on-any-push": "(github.event_name == 'push' && github.ref_type == 'branch')",
		// A script that refuses a stranger's pull request still refuses.
		"preview": "(github.event_name == 'pull_request' && github.event.pull_request.head.repo.full_name == github.repository)",
		"label":   "github.event_name == 'pull_request'",
		"soak":    "(github.event_name == 'schedule' && github.event.schedule == '0 3 * * *')",
		"audit":   "(github.event_name == 'schedule' && github.event.schedule == '0 3 * * *') || (github.event_name == 'schedule' && github.event.schedule == '0 4 * * 1') || github.event_name == 'workflow_dispatch'",
	} {
		if got := jobCondition(t, out, id); got != want {
			t.Errorf("job %s runs when\n  %s\nwant\n  %s", id, got, want)
		}
	}
	wants(t, notes(out),
		"The script looks at the branch. Whether it is main carries over",
		"Whether it comes from a fork carries over",
	)
}

// notes returns the header's notes as running text, undoing the wrapping.
func notes(out string) string {
	header := out[:strings.Index(out, "\nname: CI")]
	return strings.Join(strings.Fields(strings.ReplaceAll(header, "#", " ")), " ")
}

func TestAJobWaitingOnAConditionalOneStillRuns(t *testing.T) {
	out := compileEvents(t, `
def ci(ctx):
    test = step("test", image = "alpine:3", run = "true")
    if ctx.event == "tag":
        build = step("build", image = "alpine:3", run = "true")
        return [test, build, step("report", image = "alpine:3", run = "true", needs = [test, build])]
    return [test, step("report", image = "alpine:3", run = "true", needs = [test])]
`)
	// report needs build only for a tag. On a push, build is skipped, and a
	// job that needs a skipped one is skipped too unless it says otherwise.
	wants(t, out, "    needs: [test, build]\n    if: ${{ !failure() && !cancelled() }}\n")
}

func TestOnlyTheEventsThatLeadSomewhereTrigger(t *testing.T) {
	out := compileEvents(t, `
def ci(ctx):
    if ctx.event == "push" and ctx.ref == "main":
        return [step("deploy", image = "alpine:3", run = "true")]
    return []
`)
	wants(t, out, "on:\n  push:\n    branches: [\"main\"]\n\njobs:\n")
	for _, absent := range []string{"pull_request:", "tags:", "workflow_dispatch:", "schedule:"} {
		if strings.Contains(out, absent) {
			t.Errorf("the workflow triggers on %s though the script plans nothing for it", absent)
		}
	}
	if cond := jobCondition(t, out, "deploy"); cond != "" {
		t.Errorf("deploy has the condition %q, though it runs whenever the workflow does", cond)
	}
	wants(t, notes(out), "The script plans nothing for a push to another branch")
}

func TestAStepCannotBeTwoThings(t *testing.T) {
	_, err := GitHubEvents("ci.star", []byte(`
def ci(ctx):
    command = "make release" if ctx.event == "tag" else "make"
    return [step("build", image = "alpine:3", run = command)]
`), Options{})
	if err == nil || !strings.Contains(err.Error(), `step "build" is not the same for a tag as for a push to main`) {
		t.Fatalf("error = %v", err)
	}
}

func TestEveryBasicExampleCompilesForEvents(t *testing.T) {
	files := basicExamples()
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := GitHubEvents(file, src, Options{}); err != nil {
			t.Errorf("%s: %v", filepath.Base(file), err)
		}
	}
}

func planEvents(t *testing.T, src string) *Events {
	t.Helper()
	e, err := PlanEvents("ci.star", []byte(src), "main")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func stepsFor(e *Events) map[string]string {
	got := map[string]string{}
	for _, ev := range e.Events {
		got[ev.Key] = strings.Join(ev.Steps, ",")
	}
	return got
}

func TestPlanningEventsListsNothingForTheEventsACompiledWorkflowDoesNotStartOn(t *testing.T) {
	src := `
def ci(ctx):
    if ctx.event == "tag" or (ctx.event == "push" and ctx.ref != "main"):
        return []
    return [step("test", image = "alpine:3", run = "true")]
`
	got := stepsFor(planEvents(t, src))
	want := map[string]string{"push_default": "test", "push_other": "", "tag": "", "pull_request": "test", "pull_request_fork": "test", "manual": "test"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s plans %q, want %q", k, got[k], v)
		}
	}
	// Both come from asking the script the same questions, so the workflow
	// starts on exactly the events that plan something.
	wants(t, compileEvents(t, src), "on:\n  push:\n    branches: [\"main\"]\n  pull_request:\n  workflow_dispatch:\n")
}

func TestPlanningEventsNamesEachScheduleAndStepsForOnlySomeEvents(t *testing.T) {
	e := planEvents(t, `
schedule("nightly", cron = "0 3 * * *")

def ci(ctx):
    steps = [step("test", image = "alpine:3", run = "true")]
    if ctx.event == "tag":
        steps.append(step("publish", image = "alpine:3", run = "true", needs = ["test"]))
    if ctx.event == "schedule":
        steps = [step("audit", image = "alpine:3", run = "true")]
    return steps
`)
	got := stepsFor(e)
	if got["tag"] != "test,publish" || got["schedule:nightly"] != "audit" || got["push_other"] != "test" {
		t.Errorf("got %v", got)
	}
	if keys := len(e.Events); keys != 7 {
		t.Errorf("asked about %d kinds of event, want the five fixed ones, one schedule and a manual run", keys)
	}
	if len(e.Problems) != 0 || len(e.Notes) != 0 {
		t.Errorf("a script deciding only by the kind of event got notes %q and problems %q", e.Notes, e.Problems)
	}
}

func TestPlanningEventsSaysWhatCompilingWouldRefuseInsteadOfFailing(t *testing.T) {
	e := planEvents(t, `
def ci(ctx):
    if ctx.event == "tag":
        return [step("test", image = "alpine:3", run = "make release")]
    return [step("test", image = "alpine:3", run = "make")]
`)
	if len(e.Problems) != 1 || !strings.Contains(e.Problems[0], `"test" is not the same for a tag as for a push to main`) {
		t.Errorf("problems: %q", e.Problems)
	}
	if got := stepsFor(e)["tag"]; got != "test" {
		t.Errorf("the tag's plan was left out: %q", got)
	}

	e = planEvents(t, "def ci(ctx):\n    return []\n")
	if len(e.Problems) != 1 || !strings.Contains(e.Problems[0], "nothing to compile") {
		t.Errorf("a script that plans nothing at all: %q", e.Problems)
	}
	for _, ev := range e.Events {
		if ev.Steps == nil {
			t.Errorf("%s has no list of steps, which JSON would say as null", ev.Key)
		}
	}
}

func TestPlanningEventsKeepsTheNotesACompiledHeaderWouldHave(t *testing.T) {
	e := planEvents(t, `
def ci(ctx):
    if ctx.changed_files:
        return [step("test", image = "alpine:3", run = "true")]
    return [step("all", image = "alpine:3", run = "true")]
`)
	if len(e.Notes) != 1 || !strings.Contains(e.Notes[0], "which files a commit changed") {
		t.Errorf("notes: %q", e.Notes)
	}
}
