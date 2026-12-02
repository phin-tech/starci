//go:build kubernetes

package kubernetes

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	k8sclient "k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/phin-tech/starci/internal/plan"
)

// Control carries out the engine's runs, in its namespace, until ctx ends.
// More than one may run: each run is reconciled by one at a time, and a
// step's Job is named for its run and number, so asking twice makes it once.
func (e *Engine) Control(ctx context.Context) error {
	_, cs, err := e.clients()
	if err != nil {
		return err
	}
	opts := ctrl.Options{
		Scheme:                 scheme(),
		Metrics:                metricsserver.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
	}
	if e.Namespace != "" {
		opts.Cache = cache.Options{DefaultNamespaces: map[string]cache.Config{e.Namespace: {}}}
	}
	mgr, err := ctrl.NewManager(e.Config, opts)
	if err != nil {
		return err
	}
	rc := &reconciler{client: mgr.GetClient(), cs: cs, pods: e.Pods}
	err = ctrl.NewControllerManagedBy(mgr).
		Named("starcirun").
		For(newRunObject()).
		Owns(&batchv1.Job{}).
		// More than one controller may run in a process (a test restarting
		// one); the name is only for its metrics, which are off.
		WithOptions(controller.Options{MaxConcurrentReconciles: 4, SkipNameValidation: ptr.To(true)}).
		Complete(rc)
	if err != nil {
		return err
	}
	return mgr.Start(ctx)
}

type reconciler struct {
	client client.Client
	cs     k8sclient.Interface
	pods   Pods
}

// Reconcile is one turn of a run: gather the results of Jobs that have
// finished, ask what is next, make the Jobs for steps not yet started, and
// write the record. It keeps nothing between turns: the run's status and its
// Jobs are all it knows, so a controller started anew carries on.
func (r *reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	u := newRunObject()
	if err := r.client.Get(ctx, req.NamespacedName, u); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if u.GetDeletionTimestamp() != nil {
		return ctrl.Result{}, nil
	}
	rn, err := readRun(u)
	if err != nil {
		return ctrl.Result{}, r.finish(ctx, rn, u, plan.Decision{Done: true, Error: err.Error()})
	}
	if rn.Status.Done {
		return ctrl.Result{}, nil
	}

	have := map[int]bool{}
	for _, res := range rn.Status.Results {
		have[res.Number] = true
	}
	results := append([]plan.Result{}, rn.Status.Results...)

	var jobs batchv1.JobList
	if err := r.client.List(ctx, &jobs, client.InNamespace(u.GetNamespace()), client.MatchingLabels{runLabel: u.GetName()}); err != nil {
		return ctrl.Result{}, err
	}
	made := map[int]bool{}
	for i := range jobs.Items {
		job := &jobs.Items[i]
		n, err := strconv.Atoi(job.Labels[stepLabel])
		if err != nil {
			continue
		}
		made[n] = true
		if have[n] {
			continue
		}
		done, why := finished(job)
		if !done {
			continue
		}
		var pods corev1.PodList
		if err := r.client.List(ctx, &pods, client.InNamespace(job.Namespace), client.MatchingLabels{jobNameKey: job.Name}); err != nil {
			return ctrl.Result{}, err
		}
		res := result(ctx, r.cs, job, pods.Items, why)
		res.Number, res.Fingerprint = n, job.Annotations[printNote]
		results = append(results, res)
		have[n] = true
	}

	d, err := r.next(ctx, rn, results)
	if err != nil {
		return ctrl.Result{}, r.finish(ctx, rn, u, plan.Decision{Done: true, Error: err.Error(), Results: sorted(results)})
	}
	if d.Done {
		return ctrl.Result{}, r.finish(ctx, rn, u, d)
	}
	for _, asked := range d.Run {
		if made[asked.Number] || have[asked.Number] {
			continue
		}
		if why := r.pods.refuse(asked.Step); why != "" {
			// Refused without a Job: its result is known now.
			results = append(results, asked.Answer(plan.Result{Status: "failed", Detail: "could not be run: it " + why}))
			have[asked.Number] = true
			continue
		}
		job, err := r.pods.job(rn, asked)
		if err != nil {
			return ctrl.Result{}, err
		}
		if err := r.client.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, fmt.Errorf("making the Job for step #%d: %w", asked.Number, err)
		}
	}
	if len(results) != len(rn.Status.Results) || rn.Status.Phase != "Running" {
		rn.Status.Phase, rn.Status.Results, rn.Status.Finished = "Running", sorted(results), len(results)
		if err := r.writeStatus(ctx, u, rn.Status); err != nil {
			return ctrl.Result{}, err
		}
		// A step refused just now may let the run move on.
		return ctrl.Result{Requeue: true}, nil
	}
	// Jobs ending wake the run; this is in case one is missed.
	return ctrl.Result{RequeueAfter: time.Minute}, nil
}

func (r *reconciler) next(ctx context.Context, rn *run, results []plan.Result) (plan.Decision, error) {
	if rn.Spec.Mode == plan.Advanced {
		return plan.NextInPipeline(ctx, rn.Spec.Filename, []byte(rn.Spec.Source), rn.Spec.Context, results)
	}
	if rn.Spec.Plan == nil {
		return plan.Decision{}, fmt.Errorf("a basic run needs a plan")
	}
	return rn.Spec.Plan.Next(results)
}

// finish writes a run's end.
func (r *reconciler) finish(ctx context.Context, rn *run, u client.Object, d plan.Decision) error {
	st := runStatus{Done: true, OK: d.OK, Error: d.Error, Results: d.Results, Finished: len(d.Results), Phase: "Failed"}
	if d.OK {
		st.Phase = "Passed"
	}
	return r.writeStatus(ctx, u, st)
}

func (r *reconciler) writeStatus(ctx context.Context, obj client.Object, st runStatus) error {
	m, err := toMap(st)
	if err != nil {
		return err
	}
	u := newRunObject()
	u.SetNamespace(obj.GetNamespace())
	u.SetName(obj.GetName())
	if err := r.client.Get(ctx, client.ObjectKeyFromObject(u), u); err != nil {
		return err
	}
	u.Object["status"] = m
	return r.client.Status().Update(ctx, u)
}

func sorted(results []plan.Result) []plan.Result {
	out := append([]plan.Result{}, results...)
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}
