//go:build kubernetes

package kubernetes

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/phin-tech/starci/internal/engine"
	"github.com/phin-tech/starci/internal/engine/enginetest"
	"github.com/phin-tech/starci/internal/plan"
)

// These tests need the kind cluster dev/kind.sh makes. They run when
// STARCI_TEST_KUBERNETES=1, with the controller in this process.

const (
	context_  = "kind-starci"
	namespace = "starci-test"
	// shared is a directory of this computer that every node mounts, so
	// steps can fetch from repositories the tests make there.
	shared = "/tmp/starci-kind"
)

func TestMain(m *testing.M) {
	if os.Getenv("STARCI_TEST_KUBERNETES") != "" {
		// t.TempDir is under TMPDIR: the repositories go where the nodes
		// can see them.
		if err := os.MkdirAll(shared, 0o755); err == nil {
			os.Setenv("TMPDIR", shared)
		}
	}
	os.Exit(m.Run())
}

func clusterConfig(t *testing.T) *rest.Config {
	t.Helper()
	if os.Getenv("STARCI_TEST_KUBERNETES") == "" {
		t.Skip("set STARCI_TEST_KUBERNETES=1, with the cluster dev/kind.sh makes, to run")
	}
	if testing.Short() {
		t.Skip("runs pods; skipped with -short")
	}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{CurrentContext: context_},
	).ClientConfig()
	if err != nil {
		t.Fatalf("the %s cluster: %v", context_, err)
	}
	return cfg
}

func testPods() Pods {
	return Pods{
		Image:     "starci:dev",
		BareImage: "alpine:3",
		Store:     "s3://starci-test/v1?endpoint=floci.starci-test.svc:4566&insecure=1&region=us-east-1",
		Env: []corev1.EnvVar{
			{Name: "AWS_ACCESS_KEY_ID", Value: "test"},
			{Name: "AWS_SECRET_ACCESS_KEY", Value: "test"},
			// The repositories are this computer's user's, mounted into
			// containers that run as root.
			{Name: "GIT_CONFIG_COUNT", Value: "1"},
			{Name: "GIT_CONFIG_KEY_0", Value: "safe.directory"},
			{Name: "GIT_CONFIG_VALUE_0", Value: "*"},
		},
		HostPaths: []string{shared},
		CacheDir:  "/var/lib/starci-test/caches",
	}
}

// controlled starts a controller for eng in this process until the test
// ends, and returns a function that stops it early.
func controlled(t *testing.T, eng *Engine) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- eng.Control(ctx) }()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Control: %v", err)
			}
		case <-time.After(time.Minute):
			t.Error("the controller did not stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func newEngine(t *testing.T) *Engine {
	cfg := clusterConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := Install(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	return &Engine{Config: cfg, Namespace: namespace, Pods: testPods()}
}

func TestEngine(t *testing.T) {
	eng := newEngine(t)
	controlled(t, eng)
	enginetest.Run(t, eng,
		enginetest.Without("offline", "a pod's network policy covers the container that fetches its inputs, so network = False is refused (TestRefusals)"),
		enginetest.Without("services", "its two services listen on one port, and a step's services share its pod (TestServices)"))
}

func newRepo(t *testing.T) (dir, sha string) {
	t.Helper()
	dir = t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("readme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "start")
	return dir, git("rev-parse", "HEAD")
}

func runOn(t *testing.T, ctx context.Context, eng engine.Engine, src string) (engine.Result, error) {
	t.Helper()
	dir, sha := newRepo(t)
	c := plan.Context{Repo: "test/repo", SHA: sha, Ref: "main", Event: plan.EventManual}
	r := engine.Run{Context: c, CloneURL: dir}
	mode, err := plan.Mode("ci.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	r.Mode = mode
	if mode == plan.Basic {
		if r.Plan, err = plan.Eval("ci.star", []byte(src), c); err != nil {
			t.Fatal(err)
		}
	} else {
		r.Filename, r.Source = "ci.star", []byte(src)
	}
	return eng.Execute(ctx, r)
}

func mustRun(t *testing.T, eng engine.Engine, src string) engine.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	result, err := runOn(t, ctx, eng, src)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return result
}

func resultFor(r engine.Result, name string) plan.Result {
	for _, s := range r.Steps {
		if s.Name == name {
			return s
		}
	}
	return plan.Result{}
}

// A step goes to a node that has what on asks for, and avoid keeps it off
// one.
func TestPlacement(t *testing.T) {
	eng := newEngine(t)
	controlled(t, eng)
	result := mustRun(t, eng, `
def ci(ctx):
    return [
        step("gpu", image = "alpine:3", run = "true", cache = False, on = {"gpu": "true"}),
        step("no gpu", image = "alpine:3", run = "true", cache = False, avoid = {"gpu": "true"}),
    ]
`)
	if !result.OK {
		t.Fatalf("run failed: %+v", result.Steps)
	}
	if got := resultFor(result, "gpu").Machine; got != "starci-worker2" {
		t.Errorf("the step that asks for a gpu ran on %s", got)
	}
	if got := resultFor(result, "no gpu").Machine; got == "starci-worker2" {
		t.Errorf("the step that avoids a gpu ran on the gpu node")
	}
}

// Services are sidecars that answer to their names, and the step waits for
// them to be ready.
func TestServices(t *testing.T) {
	eng := newEngine(t)
	controlled(t, eng)
	result := mustRun(t, eng, `
def web(name, port, delay):
    return service(name, image = "alpine:3",
                   args = ["sh", "-c", "sleep " + delay + "; exec nc -lk -p " + port + " -e hostname"],
                   ready = "nc -w 2 127.0.0.1 " + port + " </dev/null | grep -q .")

def ci(ctx):
    return [step("ask", image = "alpine:3", run = "nc -w 2 quick 8080 </dev/null >/dev/null && nc -w 2 slow 8081 </dev/null >/dev/null && echo both",
                 cache = False, services = [web("quick", "8080", "0"), web("slow", "8081", "2")])]
`)
	if r := resultFor(result, "ask"); !result.OK || r.Output != "both\n" {
		t.Fatalf("the step and its services: %s %q %q", r.Status, r.Output, r.Detail)
	}
}

// What the engine cannot honour, it refuses in the step's result.
func TestRefusals(t *testing.T) {
	eng := newEngine(t)
	controlled(t, eng)
	result := mustRun(t, eng, `
def ci(ctx):
    return [step("offline", image = "alpine:3", run = "true", network = False, cache = False)]
`)
	if r := resultFor(result, "offline"); result.OK || !strings.Contains(r.Detail, "network = False") {
		t.Fatalf("a step with network = False: %s %q", r.Status, r.Detail)
	}
}

// Cancelling a run deletes it, its Jobs and their pods.
func TestCancel(t *testing.T) {
	eng := newEngine(t)
	controlled(t, eng)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		r   engine.Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		r, err := runOn(t, ctx, eng, `
def ci(ctx):
    return [step("forever", image = "alpine:3", run = "sleep 600", cache = False)]
`)
		done <- outcome{r, err}
	}()
	kubectl := func(args ...string) string {
		out, _ := exec.Command("kubectl", append([]string{"--context", context_, "-n", namespace}, args...)...).Output()
		return strings.TrimSpace(string(out))
	}
	// The run this test started is the one whose step is sleeping.
	var runName string
	deadline := time.Now().Add(2 * time.Minute)
	for runName == "" {
		if time.Now().After(deadline) {
			t.Fatal("the step's pod never ran")
		}
		for _, line := range strings.Fields(kubectl("get", "pods", "--field-selector=status.phase=Running",
			"-o", `jsonpath={range .items[*]}{.metadata.labels.starci\.phin\.tech/run}{"\n"}{end}`)) {
			if strings.HasPrefix(line, "starci-") && kubectl("get", "srun", line, "-o", "jsonpath={.spec.plan.steps[0].name}") == "forever" {
				runName = line
			}
		}
		time.Sleep(time.Second)
	}
	cancel()
	select {
	case o := <-done:
		if o.err != nil || o.r.Error != "cancelled" {
			t.Fatalf("a cancelled run: %+v %v", o.r, o.err)
		}
	case <-time.After(3 * time.Minute):
		t.Fatal("Execute did not return after the run was cancelled")
	}
	// Foreground deletion: the run is gone only after its Jobs and pods.
	if left := kubectl("get", "srun,jobs,pods", "-l", runLabel+"="+runName, "-o", "name"); left != "" {
		t.Errorf("left after the run was cancelled:\n%s", left)
	}
	if left := kubectl("get", "srun", runName, "-o", "name", "--ignore-not-found"); left != "" {
		t.Errorf("the cancelled run is still there: %s", left)
	}
}

// The controller stopped partway through a step of an advanced script, and
// another started: the run carries on from its status, finished steps are
// not run again, and it passes.
func TestControllerRestarted(t *testing.T) {
	eng := newEngine(t)
	stop := controlled(t, eng)
	type outcome struct {
		r   engine.Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		r, err := runOn(t, ctx, eng, `
def pipeline(ctx):
    run(step("first", image = "alpine:3", run = "true", cache = False))
    run(step("slow", image = "alpine:3", run = "sleep 15", cache = False))
    run(step("last", image = "alpine:3", run = "true", cache = False))
`)
		done <- outcome{r, err}
	}()
	running := func() bool {
		out, _ := exec.Command("kubectl", "--context", context_, "-n", namespace, "get", "pods",
			"-l", stepLabel+"=2", "--field-selector=status.phase=Running", "-o", "name").Output()
		return len(strings.TrimSpace(string(out))) > 0
	}
	deadline := time.Now().Add(3 * time.Minute)
	for !running() {
		if time.Now().After(deadline) {
			t.Fatal("the slow step never ran")
		}
		time.Sleep(500 * time.Millisecond)
	}
	stop()
	time.Sleep(20 * time.Second) // the slow step ends with no controller
	controlled(t, eng)
	o := <-done
	if o.err != nil || !o.r.OK {
		t.Fatalf("the run: %+v %v", o.r, o.err)
	}
	if got := len(o.r.Steps); got != 3 {
		t.Errorf("%d results, want 3: %+v", got, o.r.Steps)
	}
}

// A step's caches are kept on the node between pods.
func TestCaches(t *testing.T) {
	eng := newEngine(t)
	controlled(t, eng)
	marker := fmt.Sprintf("%d", time.Now().UnixNano())
	src := `
def ci(ctx):
    return [step("warm", image = "alpine:3", cache = False, on = {"gpu": "true"},
                 caches = {"things": "/cache"},
                 run = "cat /cache/` + marker + ` 2>/dev/null || echo cold; echo warm > /cache/` + marker + `")]
`
	first := resultFor(mustRun(t, eng, src), "warm")
	again := resultFor(mustRun(t, eng, src), "warm")
	if first.Output != "cold\n" || again.Output != "warm\n" {
		t.Errorf("the cache between two pods on one node: first %q, then %q; want cold, then warm", first.Output, again.Output)
	}
}
