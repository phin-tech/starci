package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/phin-tech/starci/internal/compile"
)

// planEvents is `starci plan --events`: the script asked about every kind of
// event a compiled workflow can start on, as compiling asks it, so that which
// events run what can be seen before compiling, or compared between two
// versions of a script.
func planEvents(file, defaultBranch, format string, w io.Writer) error {
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	e, err := compile.PlanEvents(file, src, defaultBranch)
	if err != nil {
		return err
	}
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(e)
	case "markdown":
		writeEventsMarkdown(w, e)
	case "text", "":
		writeEventsText(w, e)
	default:
		return fmt.Errorf("unknown --format %q: text, json or markdown", format)
	}
	return nil
}

// stepsSaid is an event's steps as a person reads them: "nothing" when there
// are none, since then a compiled workflow does not run at all.
func stepsSaid(steps []string) string {
	if len(steps) == 0 {
		return "nothing"
	}
	return strings.Join(steps, ", ")
}

func writeEventsText(w io.Writer, e *compile.Events) {
	width := 0
	for _, ev := range e.Events {
		width = max(width, len(ev.Event))
	}
	for _, ev := range e.Events {
		fmt.Fprintf(w, "%-*s  %s\n", width, ev.Event, stepsSaid(ev.Steps))
	}
	for _, n := range e.Notes {
		fmt.Fprintf(w, "\nnote: %s\n", n)
	}
	for _, p := range e.Problems {
		fmt.Fprintf(w, "\nproblem: %s\n", p)
	}
}

func writeEventsMarkdown(w io.Writer, e *compile.Events) {
	fmt.Fprintln(w, "| Event | Steps |")
	fmt.Fprintln(w, "|---|---|")
	for _, ev := range e.Events {
		steps := "*nothing*"
		if len(ev.Steps) > 0 {
			steps = "`" + strings.Join(ev.Steps, "`, `") + "`"
		}
		fmt.Fprintf(w, "| %s | %s |\n", markdownCell(ev.Event), steps)
	}
	if len(e.Notes) > 0 {
		fmt.Fprintln(w)
		for _, n := range e.Notes {
			fmt.Fprintf(w, "- %s\n", n)
		}
	}
	if len(e.Problems) > 0 {
		fmt.Fprintln(w)
		for _, p := range e.Problems {
			fmt.Fprintf(w, "> **Problem:** %s\n", p)
		}
	}
}

// markdownCell keeps a schedule's name from breaking the table.
func markdownCell(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ").Replace(s)
}
