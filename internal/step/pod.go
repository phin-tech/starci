package step

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/phin-tech/starci/internal/plan"
)

// A step compiled to an Argo task is run in a pod, not by Run: an init
// container, in an image that holds starci, runs PreparePod, the step's own
// image runs its command, and then FinishPod if the step keeps something or
// remembers its passes. What a machine does around a step is done here with
// the same code (the checkout, the inputs' identity, tools, artifacts), so a
// pod is given exactly what a machine would give the step.

// Pod is a step to be run in a pod.
type Pod struct {
	// Step is the step, its artifacts resolved (plan.Resolve).
	Step plan.Step
	// CloneURL and SHA are the commit.
	CloneURL, SHA string
	// Arch is the nodes' architecture, for the step's tools and its key.
	Arch string
	// Workspace is where the step's inputs and artifacts go: the directory
	// the step's own container works in.
	Workspace string
	// Shared is what the init container leaves the main one: tools, the
	// key of a pass, whether it passed before, and starci itself.
	Shared string
	// Starci puts starci in Shared whatever the step, for a main container
	// that runs the step with it (RunPod) rather than with a shell script.
	Starci bool
	// Output is what the step printed, when whoever finishes it knows: it
	// is kept with the pass, so that a reused pass hands it back, as a
	// machine's does.
	Output string
}

// Files in Pod.Shared.
const (
	// PodHit is there when the step passed before with the same inputs.
	PodHit = "hit"
	// podKeyFile holds the key its pass is stored under.
	podKeyFile = "key"
	// PodKept holds the pointers a step that passed before kept then.
	PodKept = "kept.json"
	// PodPath holds the directories of its tools, for PATH.
	PodPath = "path"
	// podEarlier holds the pass a step that passed before is answered with.
	podEarlier = "earlier.json"
	// PodStarci is starci, for FinishPod to be run from the step's image.
	PodStarci = "starci"
)

// PreparePod puts a step's inputs, artifacts and tools in place, unless it
// passed before, which it records in p.Shared. cfg.StateDir must be under
// p.Shared: the tools are installed there.
func PreparePod(ctx context.Context, cfg Config, p Pod) error {
	s := p.Step
	if err := os.MkdirAll(p.Shared, 0o755); err != nil {
		return err
	}
	if p.Starci {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		if err := copyExecutable(self, filepath.Join(p.Shared, PodStarci)); err != nil {
			return err
		}
	}
	moving := len(s.Keep) > 0 || len(s.Artifacts) > 0
	if moving && cfg.Shared == nil {
		return errors.New("a step that keeps or is handed artifacts is run in a pod only with a shared store (the `store` parameter): nothing else carries files from one pod to another")
	}
	gitRoot, err := os.MkdirTemp("", "starci-git-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(gitRoot)
	root, err := os.MkdirTemp("", "starci-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	co, err := fetch(p.CloneURL, p.SHA, gitRoot, root, cfg.GitEnv)
	if err != nil {
		return fmt.Errorf("fetch of %s failed: %v", p.SHA, err)
	}
	content, err := co.contentID(s.Inputs)
	if err != nil {
		return err
	}

	if s.Cache && cfg.Shared != nil {
		key := PodKey(s, p.Arch, content)
		if err := os.WriteFile(filepath.Join(p.Shared, podKeyFile), []byte(key), 0o644); err != nil {
			return err
		}
		if earlier, ok := cfg.Results().Get(ctx, key); ok {
			// Nothing more to set up: the main container sees the mark,
			// hands on what was kept then, and ends.
			if err := writePointers(filepath.Join(p.Shared, PodKept), earlier.Artifacts); err != nil {
				return err
			}
			if data, err := json.Marshal(earlier); err == nil {
				if err := os.WriteFile(filepath.Join(p.Shared, podEarlier), data, 0o644); err != nil {
					return err
				}
			}
			if err := os.WriteFile(filepath.Join(p.Shared, PodHit), nil, 0o644); err != nil {
				return err
			}
			return readable(p.Shared)
		}
	}

	if err := co.materialiseInto(p.Workspace, s.Inputs); err != nil {
		return fmt.Errorf("checkout failed: %v", err)
	}
	if len(s.Artifacts) > 0 {
		if err := give(ctx, cfg.blobs(), p.Workspace, s.Artifacts); err != nil {
			return err
		}
	}
	var dirs []string
	for _, t := range s.Tools {
		in, err := install(cfg.StateDir, t, "linux/"+p.Arch, sharedBlobs(cfg))
		if err != nil {
			return err
		}
		for _, b := range in.bins {
			dirs = append(dirs, filepath.Join(in.dir, b))
		}
	}
	if err := os.WriteFile(filepath.Join(p.Shared, PodPath), []byte(strings.Join(dirs, ":")), 0o644); err != nil {
		return err
	}
	if (moving || s.Cache) && !p.Starci {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		if err := copyExecutable(self, filepath.Join(p.Shared, PodStarci)); err != nil {
			return err
		}
	}
	// The step's image may run as any user.
	if out, err := exec.Command("chmod", "-R", "a+rwX", p.Workspace).CombinedOutput(); err != nil {
		return fmt.Errorf("chmod: %s", out)
	}
	return readable(p.Shared)
}

// FinishPod is what follows a step that passed in a pod: what it keeps is
// stored, and its pointers written to out, for the tasks after it; and the
// pass is recorded, if PreparePod keyed it. Not being able to record a pass
// is said, but the step passed.
func FinishPod(ctx context.Context, cfg Config, p Pod, out string, log func(string)) error {
	s := p.Step
	var kept map[string]plan.Pointer
	if len(s.Keep) > 0 {
		if cfg.Shared == nil {
			return errors.New("a step that keeps something is run in a pod only with a shared store (the `store` parameter)")
		}
		var err error
		if kept, err = keep(ctx, cfg.blobs(), p.Workspace, s.Keep); err != nil {
			return err
		}
	}
	if err := writePointers(out, kept); err != nil {
		return err
	}
	if key, err := os.ReadFile(filepath.Join(p.Shared, podKeyFile)); err == nil && len(key) > 0 {
		r := plan.Result{Name: s.Name, Status: "passed", Machine: cfg.Machine, Output: p.Output, Artifacts: kept}
		if err := cfg.Results().Put(ctx, string(key), r); err != nil {
			log("could not record the pass, so the step will run again next time: " + err.Error())
		}
	}
	return nil
}

func writePointers(file string, pointers map[string]plan.Pointer) error {
	if pointers == nil {
		pointers = map[string]plan.Pointer{}
	}
	data, err := json.Marshal(pointers)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

func readable(dir string) error {
	if out, err := exec.Command("chmod", "-R", "a+rX", dir).CombinedOutput(); err != nil {
		return fmt.Errorf("chmod: %s", out)
	}
	return nil
}

func copyExecutable(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// RunPod runs a prepared step in its own container, in place of the shell
// script the Argo target writes: what PreparePod left in p.Shared says
// whether it passed before and where its tools are, the command runs in
// p.Workspace with what it prints going to out, and a step that passed is
// finished (FinishPod). The result has no output: whoever reads the pod has
// that. It needs no shell in the image unless the step's command is one.
func RunPod(ctx context.Context, cfg Config, p Pod, out io.Writer) plan.Result {
	s := p.Step
	r := plan.Result{Name: s.Name, Machine: cfg.Machine}
	if _, err := os.Stat(filepath.Join(p.Shared, PodHit)); err == nil {
		// Answered with the earlier pass, as a machine answers: what it
		// printed then is printed again, for whoever reads the pod's log.
		r.Status, r.Cached = "passed", true
		if data, err := os.ReadFile(filepath.Join(p.Shared, podEarlier)); err == nil {
			var earlier plan.Result
			if json.Unmarshal(data, &earlier) == nil {
				io.WriteString(out, earlier.Output)
				if earlier.Machine != "" {
					r.Machine = earlier.Machine
				}
			}
		}
		if data, err := os.ReadFile(filepath.Join(p.Shared, PodKept)); err == nil {
			var kept map[string]plan.Pointer
			if json.Unmarshal(data, &kept) == nil && len(kept) > 0 {
				r.Artifacts = kept
			}
		}
		return r
	}
	if tools, err := os.ReadFile(filepath.Join(p.Shared, PodPath)); err == nil && len(tools) > 0 {
		os.Setenv("PATH", string(tools)+":"+os.Getenv("PATH"))
	}
	var cmd *exec.Cmd
	if len(s.Argv) > 0 {
		cmd = exec.CommandContext(ctx, s.Argv[0], s.Argv[1:]...)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", s.Run)
	}
	printed := &capped{max: 1 << 20}
	both := io.MultiWriter(out, printed)
	cmd.Dir, cmd.Stdout, cmd.Stderr = p.Workspace, both, both
	began := time.Now()
	err := cmd.Run()
	r.Seconds = time.Since(began).Seconds()
	if err != nil {
		code := -1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		}
		r.Status, r.Detail = "failed", fmt.Sprintf("exit code %d after %.1fs", code, r.Seconds)
		if code == -1 {
			r.Detail = err.Error()
		}
		return r
	}
	r.Status = "passed"
	if s.Cache || len(s.Keep) > 0 {
		pointers, err := os.CreateTemp("", "starci-kept-*.json")
		if err != nil {
			r.Status, r.Detail = "failed", err.Error()
			return r
		}
		pointers.Close()
		defer os.Remove(pointers.Name())
		p.Output = printed.String()
		if err := FinishPod(ctx, cfg, p, pointers.Name(), func(line string) { fmt.Fprintln(out, "starci: "+line) }); err != nil {
			r.Status, r.Detail = "failed", "it passed, but what it keeps could not be stored: "+err.Error()
			return r
		}
		if data, err := os.ReadFile(pointers.Name()); err == nil {
			var kept map[string]plan.Pointer
			if json.Unmarshal(data, &kept) == nil && len(kept) > 0 {
				r.Artifacts = kept
			}
		}
	}
	return r
}

// capped keeps the first max bytes written to it.
type capped struct {
	max int
	buf strings.Builder
}

func (c *capped) Write(b []byte) (int, error) {
	if room := c.max - c.buf.Len(); room > 0 {
		if len(b) > room {
			c.buf.Write(b[:room])
		} else {
			c.buf.Write(b)
		}
	}
	return len(b), nil
}

func (c *capped) String() string { return c.buf.String() }
