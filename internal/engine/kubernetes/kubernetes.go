//go:build kubernetes

// Package kubernetes carries runs out on a Kubernetes cluster: a run is a
// StarciRun object, a controller (Control, `starci controller`) asks what is
// next and makes a Job for each step, and the run's status is its record.
//
// A step's Job is the pod the Argo target writes, run by the code a machine
// uses: an init container prepares the step (step.PreparePod), its services
// are native sidecars, and the step's own image runs it with
// `starci pod run` (step.RunPod), which leaves its result as the container's
// termination message. Where Kueue is installed, Jobs go to a LocalQueue and
// wait to be admitted, and a node autoscaler (Karpenter) adds nodes for
// them.
//
// What it adds to the local engine: steps on any node of a cluster, placed
// by on, prefer and avoid (node selectors and affinity); runs that survive
// the loss of the controller or of whoever started them, since the record is
// the object's status; and a fresh pod for every step, so bare steps run in
// a pod that is thrown away. What it does not do: a step with network =
// False or packages is refused, as in the Argo target, and so is one whose
// services cannot share a pod.
//
// It is compiled only with -tags kubernetes
// (docs/adr/0004-an-engine-sdk-behind-a-build-tag.md).
package kubernetes

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8sclient "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/phin-tech/starci/internal/engine"
	"github.com/phin-tech/starci/internal/plan"
	"github.com/phin-tech/starci/internal/tracing"
)

// runGVK is the StarciRun kind.
var runGVK = schema.GroupVersionKind{Group: "starci.phin.tech", Version: "v1alpha1", Kind: "StarciRun"}

//go:embed crd.yaml
var crdYAML []byte

// Engine starts runs on a cluster as StarciRun objects, and is the
// controller that carries them out.
type Engine struct {
	// Config reaches the cluster.
	Config *rest.Config
	// Namespace is where runs and their Jobs are.
	Namespace string
	// Pods is what goes into every step's pod.
	Pods Pods
	// Poll is how often Execute looks at a run's status. Default 1s.
	Poll time.Duration
}

// Pods is what the engine puts in a step's pod beyond the step.
type Pods struct {
	// Image holds starci and git, for the init container that prepares a
	// step. It is the image the repository's Dockerfile builds.
	Image string
	// BareImage is where a bare step runs, in a pod of its own. Without
	// it, bare steps are refused.
	BareImage string
	// Store is STARCI_STORE for starci in the pod: what a step keeps, and
	// its passes, go there. Without it, a step that keeps or is handed
	// something is refused, and nothing is reused.
	Store string
	// Env is more environment for starci's own containers: credentials for
	// the store and git, where they are not given some other way (EKS Pod
	// Identity, a service account).
	Env []corev1.EnvVar
	// GitSecret names a Secret whose keys are environment for git in the
	// container that fetches the commit, and nowhere else: credentials for
	// private repositories, as git configuration (GIT_CONFIG_COUNT,
	// GIT_CONFIG_KEY_0, GIT_CONFIG_VALUE_0, ...). The step never sees it.
	GitSecret string
	// StoreSecret names a Secret whose keys are environment for starci's
	// own work in the pod (preparing and finishing a step): credentials for
	// Store, where EKS Pod Identity or a service account does not give them.
	StoreSecret string
	// PullSecret names a Secret for pulling the images that run starci.
	PullSecret string
	// ServiceAccount the pods run as.
	ServiceAccount string
	// Queue is the Kueue LocalQueue a run's Jobs go to, unless the run says
	// otherwise. Empty: no Kueue, and Jobs start at once.
	Queue string
	// CacheDir is a directory on each node under which a step's caches
	// (`caches = {...}`) are kept between pods, by repository and name, so a
	// node's second run of a step finds them warm, as a machine's does.
	// Empty: each pod's caches start empty. Repositories do not share a
	// cache; steps of one repository on a node do, as on a machine.
	CacheDir string
	// Requests is what each step asks of a node, for Kueue's quota and the
	// scheduler. Default: none.
	Requests corev1.ResourceList
	// HostPaths are directories of the node mounted at the same path in the
	// container that fetches the commit, for clone URLs that are paths
	// there. For tests on kind.
	HostPaths []string
}

var (
	_ engine.Engine     = (*Engine)(nil)
	_ engine.Controller = (*Engine)(nil)
)

func (e *Engine) Name() string { return "kubernetes" }

// Can claims all of it: the record is the run's status, so neither the
// controller nor whoever started the run has to survive; and on, prefer and
// avoid are a node selector and node affinity.
func (e *Engine) Can() engine.Capabilities {
	return engine.Capabilities{Durable: true, Placement: true, Preference: true}
}

// runSpec and runStatus are a StarciRun's spec and status.
type runSpec struct {
	Mode     string       `json:"mode"`
	Plan     *plan.Plan   `json:"plan,omitempty"`
	Filename string       `json:"filename,omitempty"`
	Source   string       `json:"source,omitempty"`
	Context  plan.Context `json:"context"`
	CloneURL string       `json:"cloneURL"`
	Queue    string       `json:"queue,omitempty"`
}

type runStatus struct {
	Phase    string        `json:"phase,omitempty"`
	Done     bool          `json:"done,omitempty"`
	OK       bool          `json:"ok,omitempty"`
	Error    string        `json:"error,omitempty"`
	Finished int           `json:"finished,omitempty"`
	Results  []plan.Result `json:"results,omitempty"`
}

// run is a StarciRun, read.
type run struct {
	obj    *unstructured.Unstructured
	Spec   runSpec
	Status runStatus
}

func newRunObject() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(runGVK)
	return u
}

func readRun(u *unstructured.Unstructured) (*run, error) {
	r := &run{obj: u}
	if err := convert(u.Object["spec"], &r.Spec); err != nil {
		return nil, fmt.Errorf("the run's spec: %w", err)
	}
	if st, ok := u.Object["status"]; ok {
		if err := convert(st, &r.Status); err != nil {
			return nil, fmt.Errorf("the run's status: %w", err)
		}
	}
	return r, nil
}

// convert moves a value between its Go and its unstructured form.
func convert(from, to any) error {
	data, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
}

func toMap(v any) (map[string]any, error) {
	var m map[string]any
	return m, convert(v, &m)
}

// clients are what the engine talks to the cluster with.
func (e *Engine) clients() (client.Client, k8sclient.Interface, error) {
	if e.Config == nil {
		return nil, nil, errors.New("the Kubernetes engine has no cluster to talk to")
	}
	c, err := client.New(e.Config, client.Options{Scheme: scheme()})
	if err != nil {
		return nil, nil, err
	}
	cs, err := k8sclient.NewForConfig(e.Config)
	if err != nil {
		return nil, nil, err
	}
	return c, cs, nil
}

func (e *Engine) poll() time.Duration {
	if e.Poll > 0 {
		return e.Poll
	}
	return time.Second
}

// Execute makes the run a StarciRun and waits for the controller to finish
// it. Cancelling ctx deletes the run, which takes its Jobs and their pods
// with it.
func (e *Engine) Execute(ctx context.Context, r engine.Run) (engine.Result, error) {
	if r.Mode != plan.Advanced && r.Plan == nil {
		return engine.Result{}, errors.New("a basic run needs a plan")
	}
	c, _, err := e.clients()
	if err != nil {
		return engine.Result{}, err
	}
	spec, err := toMap(runSpec{Mode: r.Mode, Plan: r.Plan, Filename: r.Filename, Source: string(r.Source), Context: r.Context, CloneURL: r.CloneURL, Queue: e.Pods.Queue})
	if err != nil {
		return engine.Result{}, err
	}
	u := newRunObject()
	u.SetNamespace(e.Namespace)
	u.SetGenerateName("starci-")
	u.Object["spec"] = spec
	if err := c.Create(ctx, u); err != nil {
		return engine.Result{}, fmt.Errorf("starting the run: %w", err)
	}
	traced := tracing.Run{ID: string(u.GetUID()), Began: time.Now(), Repo: r.Context.Repo, SHA: r.Context.SHA, Mode: r.Mode}
	key := client.ObjectKeyFromObject(u)

	var last runStatus
	tick := time.NewTicker(e.poll())
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return e.cancel(c, key, last), nil
		case <-tick.C:
		}
		got := newRunObject()
		if err := c.Get(ctx, key, got); err != nil {
			if ctx.Err() != nil {
				return e.cancel(c, key, last), nil
			}
			return engine.Result{}, fmt.Errorf("the run %s: %w", key, err)
		}
		rn, err := readRun(got)
		if err != nil {
			return engine.Result{}, err
		}
		last = rn.Status
		if !last.Done {
			continue
		}
		traced.OK, traced.Error = last.OK, last.Error
		if !last.OK && last.Error == "" {
			traced.Error = "a step did not pass"
		}
		tracing.End(ctx, traced)
		return engine.Result{OK: last.OK, Steps: last.Results, Error: last.Error}, nil
	}
}

// cancel deletes a run and waits until it and its Jobs are gone.
func (e *Engine) cancel(c client.Client, key client.ObjectKey, last runStatus) engine.Result {
	ctx, done := context.WithTimeout(context.Background(), 2*time.Minute)
	defer done()
	u := newRunObject()
	u.SetNamespace(key.Namespace)
	u.SetName(key.Name)
	_ = c.Delete(ctx, u, client.PropagationPolicy("Foreground"))
	for ctx.Err() == nil {
		if err := c.Get(ctx, key, newRunObject()); apierrors.IsNotFound(err) {
			break
		}
		time.Sleep(e.poll())
	}
	return engine.Result{Error: "cancelled", Steps: last.Results}
}

// Install puts the StarciRun kind in the cluster, or brings it up to date,
// and waits until it can be used.
func Install(ctx context.Context, cfg *rest.Config) error {
	c, err := client.New(cfg, client.Options{Scheme: scheme()})
	if err != nil {
		return err
	}
	u := &unstructured.Unstructured{}
	if err := yaml.Unmarshal(crdYAML, &u.Object); err != nil {
		return err
	}
	existing := &unstructured.Unstructured{}
	existing.SetGroupVersionKind(u.GroupVersionKind())
	switch err := c.Get(ctx, client.ObjectKeyFromObject(u), existing); {
	case apierrors.IsNotFound(err):
		if err := c.Create(ctx, u); err != nil {
			return fmt.Errorf("installing StarciRun: %w", err)
		}
	case err != nil:
		return err
	default:
		u.SetResourceVersion(existing.GetResourceVersion())
		if err := c.Update(ctx, u); err != nil {
			return fmt.Errorf("updating StarciRun: %w", err)
		}
	}
	for {
		got := &unstructured.Unstructured{}
		got.SetGroupVersionKind(u.GroupVersionKind())
		if err := c.Get(ctx, client.ObjectKeyFromObject(u), got); err == nil {
			conds, _, _ := unstructured.NestedSlice(got.Object, "status", "conditions")
			for _, cond := range conds {
				m, _ := cond.(map[string]any)
				if m["type"] == "Established" && m["status"] == "True" {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for StarciRun to be usable: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Install puts the StarciRun kind in the engine's cluster (Install).
func (e *Engine) Install(ctx context.Context) error { return Install(ctx, e.Config) }

// CRD is the StarciRun definition, for applying by hand or with GitOps.
func CRD() []byte { return bytes.Clone(crdYAML) }
