package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPlanEventsSaysWhatEachEventRunsAndNothingForTheRest(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".ci.star")
	if err := os.WriteFile(file, []byte(`
def ci(ctx):
    if ctx.event == "tag":
        return []
    return [step("test", image = "alpine:3", run = "true"), step("lint", image = "alpine:3", run = "true")]
`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := planEvents(file, "trunk", "text", &out); err != nil {
		t.Fatal(err)
	}
	want := `a push to trunk             test, lint
a push to another branch    test, lint
a tag                       nothing
a pull request              test, lint
a pull request from a fork  test, lint
a manual run                test, lint
`
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}

	out.Reset()
	if err := planEvents(file, "main", "markdown", &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte("| a tag | *nothing* |\n")) || !bytes.Contains(out.Bytes(), []byte("| a manual run | `test`, `lint` |\n")) {
		t.Errorf("markdown:\n%s", out.String())
	}
	if err := planEvents(file, "main", "yaml", &out); err == nil {
		t.Error("an unknown format was accepted")
	}
}
