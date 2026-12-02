//go:build kubernetes

package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8sclient "k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"

	"github.com/phin-tech/starci/internal/plan"
)

// Labels and annotations on a step's Job.
const (
	runLabel    = "starci.phin.tech/run"
	stepLabel   = "starci.phin.tech/step"
	nameNote    = "starci.phin.tech/name"
	printNote   = "starci.phin.tech/fingerprint"
	queueLabel  = "kueue.x-k8s.io/queue-name"
	jobNameKey  = "batch.kubernetes.io/job-name"
	prepareName = "prepare"
	stepName    = "step"
)

// Tuning, as for the other engines' steps.
const (
	// stepSeconds is how long a step's pod may run.
	stepSeconds = 3600
	// keepSeconds is how long a finished Job stays, after the controller
	// has read its result.
	keepSeconds = 3600
	// outputBytes is how much of what a step printed its result keeps.
	outputBytes = 1 << 20
	// tailLines of it go in a failed step's detail.
	tailLines = 20
)

func scheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = batchv1.AddToScheme(s)
	return s
}

// jobName is a step's Job: the run's name and the step's number, so that a
// controller asking again finds the Job it made instead of making another.
func jobName(runName string, number int) string {
	return fmt.Sprintf("%s-%d", runName, number)
}

// refuse says why a step cannot be run as a Job, or "".
func (p Pods) refuse(s plan.Step) string {
	switch {
	case s.Offline:
		return "sets network = False, which the Kubernetes engine cannot honour: a pod's network policy covers the whole pod, including the container that fetches its inputs"
	case len(s.Packages) > 0:
		return "lists packages: installing them needs root and the network, and the Kubernetes engine builds no images"
	case s.Bare() && p.BareImage == "":
		return "is bare, and this cluster has no image for bare steps (STARCI_BARE_IMAGE)"
	case (len(s.Keep) > 0 || len(s.Artifacts) > 0) && p.Store == "":
		return "keeps or is handed artifacts, and the cluster's steps have no shared store (STARCI_STORE) to carry them from pod to pod"
	}
	return ""
}

// nodeLabel is the node label a placement key names.
func nodeLabel(k string) string {
	switch k {
	case plan.PlaceOS:
		return "kubernetes.io/os"
	case plan.PlaceArch:
		return "kubernetes.io/arch"
	}
	return k
}

var notNameChar = regexp.MustCompile(`[^a-z0-9-]+`)

var notPathChar = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// cachePart is a repository or a cache's name as one directory's name.
func cachePart(s string) string {
	s = notPathChar.ReplaceAllString(s, "_")
	if s == "" || s == "." || s == ".." {
		return "_"
	}
	return s
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// job is a step of a run as a Job: the Argo target's pod, with the step run
// by `starci pod run`.
func (p Pods) job(rn *run, asked plan.Asked) (*batchv1.Job, error) {
	s := asked.Step
	image := s.Image
	if s.Bare() {
		image = p.BareImage
	}
	embedded := s
	embedded.Image = image
	stepJSON, err := json.Marshal(embedded)
	if err != nil {
		return nil, err
	}
	name := rn.obj.GetName()
	c := rn.Spec.Context
	queue := rn.Spec.Queue

	machine := corev1.EnvVar{Name: "STARCI_MACHINE", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "spec.nodeName"}}}
	starciEnv := func(state string) []corev1.EnvVar {
		env := []corev1.EnvVar{
			{Name: "STARCI_STEP", Value: string(stepJSON)},
			{Name: "STARCI_STATE", Value: state},
			machine,
		}
		if p.Store != "" {
			env = append(env, corev1.EnvVar{Name: "STARCI_STORE", Value: p.Store})
		}
		return append(env, p.Env...)
	}

	volumes := []corev1.Volume{
		{Name: "workspace", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		{Name: "starci", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
	}
	prepMounts := []corev1.VolumeMount{{Name: "workspace", MountPath: "/workspace"}, {Name: "starci", MountPath: "/opt/starci"}}
	for i, path := range p.HostPaths {
		vol := fmt.Sprintf("host-%d", i)
		volumes = append(volumes, corev1.Volume{Name: vol, VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: path}}})
		prepMounts = append(prepMounts, corev1.VolumeMount{Name: vol, MountPath: path, ReadOnly: true})
	}
	stepMounts := []corev1.VolumeMount{{Name: "workspace", MountPath: "/workspace"}, {Name: "starci", MountPath: "/opt/starci", ReadOnly: true}}
	for _, cache := range sortedKeys(s.Caches) {
		vol := "cache-" + notNameChar.ReplaceAllString(strings.ToLower(cache), "-")
		source := corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}
		if p.CacheDir != "" {
			source = corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{
				Path: path.Join(p.CacheDir, cachePart(c.Repo), cachePart(cache)),
				Type: ptr.To(corev1.HostPathDirectoryOrCreate),
			}}
		}
		volumes = append(volumes, corev1.Volume{Name: vol, VolumeSource: source})
		stepMounts = append(stepMounts, corev1.VolumeMount{Name: vol, MountPath: s.Caches[cache]})
	}

	prepEnv := append([]corev1.EnvVar{
		{Name: "STARCI_CLONE_URL", Value: rn.Spec.CloneURL},
		{Name: "STARCI_SHA", Value: c.SHA},
		{Name: "STARCI_POD_STARCI", Value: "1"},
	}, starciEnv("/opt/starci/state")...)
	prepare := corev1.Container{
		Name:            prepareName,
		Image:           p.Image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Command:         []string{"starci", "pod", "prepare"},
		Env:             prepEnv,
		VolumeMounts:    prepMounts,
	}
	secret := func(name string) corev1.EnvFromSource {
		return corev1.EnvFromSource{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: name}}}
	}
	if p.GitSecret != "" {
		prepare.EnvFrom = append(prepare.EnvFrom, secret(p.GitSecret))
	}
	if p.StoreSecret != "" {
		prepare.EnvFrom = append(prepare.EnvFrom, secret(p.StoreSecret))
	}
	inits := []corev1.Container{prepare}

	// Services: native sidecars, started before the step and ended with
	// it, answering to their names on 127.0.0.1.
	var aliases []string
	for _, sv := range s.Services {
		aliases = append(aliases, sv.Name)
		sc := corev1.Container{
			Name:          "service-" + notNameChar.ReplaceAllString(strings.ToLower(sv.Name), "-"),
			Image:         sv.Image,
			RestartPolicy: ptr.To(corev1.ContainerRestartPolicyAlways),
			Args:          sv.Args,
		}
		for _, k := range sortedKeys(sv.Env) {
			sc.Env = append(sc.Env, corev1.EnvVar{Name: k, Value: sv.Env[k]})
		}
		if sv.Ready != "" {
			within := 120
			if sv.ReadyWithin > 0 {
				within = sv.ReadyWithin
			}
			sc.StartupProbe = &corev1.Probe{
				ProbeHandler:     corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"sh", "-c", sv.Ready}}},
				PeriodSeconds:    1,
				TimeoutSeconds:   10,
				FailureThreshold: int32(within),
			}
		}
		inits = append(inits, sc)
	}

	var env []corev1.EnvVar
	for _, k := range sortedKeys(s.Env) {
		env = append(env, corev1.EnvVar{Name: k, Value: s.Env[k]})
	}
	main := corev1.Container{
		Name:            stepName,
		Image:           image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Command:         []string{"/opt/starci/starci", "pod", "run"},
		WorkingDir:      "/workspace",
		Env:             append(env, starciEnv("/tmp/starci-state")...),
		VolumeMounts:    stepMounts,
	}
	if len(p.Requests) > 0 {
		main.Resources.Requests = p.Requests
	}
	// The step's own container finishes it with starci, which needs the
	// store; so the step can read these, unlike git's.
	if p.StoreSecret != "" {
		main.EnvFrom = append(main.EnvFrom, secret(p.StoreSecret))
	}

	spec := corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever,
		// A step's environment is what it asks for, not the namespace's
		// services as variables.
		EnableServiceLinks: ptr.To(false),
		ServiceAccountName: p.ServiceAccount,
		InitContainers:     inits,
		Containers:         []corev1.Container{main},
		Volumes:            volumes,
	}
	if p.PullSecret != "" {
		spec.ImagePullSecrets = []corev1.LocalObjectReference{{Name: p.PullSecret}}
	}
	if len(aliases) > 0 {
		spec.HostAliases = []corev1.HostAlias{{IP: "127.0.0.1", Hostnames: aliases}}
	}
	if len(s.On) > 0 {
		spec.NodeSelector = map[string]string{}
		for k, v := range s.On {
			spec.NodeSelector[nodeLabel(k)] = v
		}
	}
	spec.Affinity = affinity(s)

	labels := map[string]string{runLabel: name, stepLabel: strconv.Itoa(asked.Number)}
	if queue != "" {
		labels[queueLabel] = queue
	}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:        jobName(name, asked.Number),
			Namespace:   rn.obj.GetNamespace(),
			Labels:      labels,
			Annotations: map[string]string{nameNote: s.Name, printNote: asked.Fingerprint()},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: runGVK.GroupVersion().String(), Kind: runGVK.Kind,
				Name: name, UID: rn.obj.GetUID(),
				Controller: ptr.To(true), BlockOwnerDeletion: ptr.To(true),
			}},
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr.To[int32](0),
			ActiveDeadlineSeconds:   ptr.To[int64](stepSeconds),
			TTLSecondsAfterFinished: ptr.To[int32](keepSeconds),
			// Kueue lets a suspended Job go when there is quota for it.
			Suspend: ptr.To(queue != ""),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{runLabel: name, stepLabel: strconv.Itoa(asked.Number)}},
				Spec:       spec,
			},
		},
	}
	return job, nil
}

// affinity is prefer as a preference and avoid as a requirement.
func affinity(s plan.Step) *corev1.Affinity {
	var node corev1.NodeAffinity
	for _, k := range sortedKeys(s.Prefer) {
		node.PreferredDuringSchedulingIgnoredDuringExecution = append(node.PreferredDuringSchedulingIgnoredDuringExecution, corev1.PreferredSchedulingTerm{
			Weight:     1,
			Preference: corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{{Key: nodeLabel(k), Operator: corev1.NodeSelectorOpIn, Values: []string{s.Prefer[k]}}}},
		})
	}
	if len(s.Avoid) > 0 {
		var exprs []corev1.NodeSelectorRequirement
		for _, k := range sortedKeys(s.Avoid) {
			exprs = append(exprs, corev1.NodeSelectorRequirement{Key: nodeLabel(k), Operator: corev1.NodeSelectorOpNotIn, Values: []string{s.Avoid[k]}})
		}
		node.RequiredDuringSchedulingIgnoredDuringExecution = &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: exprs}}}
	}
	if node.PreferredDuringSchedulingIgnoredDuringExecution == nil && node.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return nil
	}
	return &corev1.Affinity{NodeAffinity: &node}
}

// finished reports whether a Job has ended, and if it failed, why Kubernetes
// says so.
func finished(job *batchv1.Job) (done bool, why string) {
	for _, c := range job.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		switch c.Type {
		case batchv1.JobComplete:
			return true, ""
		case batchv1.JobFailed:
			return true, strings.TrimSpace(c.Reason + ": " + c.Message)
		}
	}
	return false, ""
}

// result reads a finished Job's step: its result from the termination
// message `starci pod run` left, and what it printed from its log.
func result(ctx context.Context, cs k8sclient.Interface, job *batchv1.Job, pods []corev1.Pod, why string) plan.Result {
	r := plan.Result{Name: job.Annotations[nameNote], Status: "failed"}
	if len(pods) == 0 {
		r.Detail = "could not be run: " + orDefault(why, "its pod never started")
		return r
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].CreationTimestamp.Before(&pods[j].CreationTimestamp) })
	pod := pods[len(pods)-1]
	r.Machine = pod.Spec.NodeName
	logs := func(container string) string {
		data, err := cs.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, &corev1.PodLogOptions{Container: container, LimitBytes: ptr.To[int64](outputBytes)}).DoRaw(ctx)
		if err != nil {
			return ""
		}
		return string(data)
	}
	for _, st := range pod.Status.InitContainerStatuses {
		if st.Name == prepareName && st.State.Terminated != nil && st.State.Terminated.ExitCode != 0 {
			r.Detail = "could not be prepared: " + tail(logs(prepareName))
			return r
		}
	}
	for _, st := range pod.Status.ContainerStatuses {
		if st.Name != stepName || st.State.Terminated == nil {
			continue
		}
		t := st.State.Terminated
		var got plan.Result
		if json.Unmarshal([]byte(t.Message), &got) != nil || got.Status == "" {
			r.Detail = fmt.Sprintf("ended with exit code %d without a result (%s)", t.ExitCode, orDefault(t.Reason, "no reason given"))
			r.Output = logs(stepName)
			return r
		}
		got.Name = r.Name
		if got.Machine == "" {
			got.Machine = r.Machine
		}
		got.Output = logs(stepName)
		if got.Status != "passed" && strings.HasPrefix(got.Detail, "exit code") {
			got.Detail += "\n" + tail(got.Output)
		}
		return got
	}
	r.Detail = "could not be run: " + orDefault(why, "its pod ended before the step did")
	return r
}

func tail(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	return strings.Join(lines, "\n")
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
