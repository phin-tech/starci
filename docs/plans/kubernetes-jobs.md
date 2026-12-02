# Plan: steps as Kubernetes Jobs, with and without Temporal

**Status:** B is built as a first slice and tested on kind
(`dev/kind.sh`): the StarciRun kind, its controller, a step as a Job, and
`starci run --engine kubernetes`. Not done: Kueue in the tests, resources,
tracing, live lines, and A (the Temporal engine running steps as Jobs).
Nothing has been tried on EKS or with Karpenter.

The target is EKS, with Kueue allowed. Each step runs as a Kubernetes Job.
Kueue decides when a Job may start (quotas, priority, fair sharing). Karpenter
adds nodes when admitted Jobs have nowhere to run and removes them when they
are empty, so nothing sits idle and the cluster grows with the work waiting.

Some places have Temporal and some do not, so the same Jobs can be driven two
ways:

- **A. With Temporal.** The Temporal engine as it is, except that a machine
  runs a step by creating its Job and waiting for it, rather than running the
  step itself.
- **B. Without Temporal.** A new engine, `internal/engine/kubernetes`, whose
  run is driven by a Job of its own, with the run's record kept in the store.

Both share one piece: running a step as a Job.

## The shared piece: a step as a Job

The Argo target already runs a step in a pod using the code a machine uses
(`step.PreparePod`, `step.FinishPod`, `internal/compile/argo.go`). The Job is
the same pod:

- **An init container** with the starci image runs `starci pod prepare`,
  which puts the commit's inputs, artifacts and tools in place, unless the
  step passed before, and copies starci into a shared `emptyDir`.
- **The main container** is the step's own image, running
  `/opt/starci/starci pod run` (`step.RunPod`): it runs the step's command
  as a machine would, finishes a step that passed (`step.FinishPod`), and
  writes the result as the container's termination message. Unlike the
  Argo target's shell script, it needs no shell in the image unless the
  step's command is one.
- **Services** are native sidecars (init containers with
  `restartPolicy: Always`), with `ready` as a startup probe and their names
  mapped to 127.0.0.1 with `hostAliases`, as AGENTS.md describes. Two
  services on one port cannot share a pod, so such a step is refused.
- **`network = False`** is a NetworkPolicy that lets the pod reach nothing.
  On EKS this needs the VPC CNI's network policy support turned on. Without
  it, such steps are refused rather than run with the network.
- **Bare steps** run in the bare image (`STARCI_BARE_IMAGE`), each in a pod
  that is thrown away. That makes them safe for a fork's pull request.
- **Placement.** `on` becomes a node selector (`os` and `arch` as
  `kubernetes.io/os` and `kubernetes.io/arch`), `prefer` preferred node
  affinity, and `avoid` node anti-affinity. This is the first engine that
  could claim `Preference`. Karpenter launches a node that matches when none
  does.
- **Kueue.** The Job is created suspended, with the label
  `kueue.x-k8s.io/queue-name` naming a LocalQueue (one per repository or
  team) and a priority class from the run's event. Kueue lets it go when
  there is quota.
- **Result.** The controller reads the termination message when the Job
  ends, and what the step printed from its log. A Job that ended without one
  (image pull, eviction, deadline) is a step that could not be run, with
  Kubernetes' reason.
- **Name.** The Job's name comes from the run's id and the step's number, so
  a launcher that died and is started again finds the Job it made instead of
  making another.
- **Cancellation** deletes the Job with foreground propagation, and
  `ttlSecondsAfterFinished` clears finished ones away. There is nothing left
  to sweep: the pod is the step's, and it goes.
- **Lines** a step prints can be followed from the pod's log while it runs
  (`kubectl logs -c step`). The result keeps up to 1 MiB of them.
- **Access.** Pods reach S3 through EKS Pod Identity, or a Secret given to
  starci's own containers (`StoreSecret`). Git's credentials are a Secret
  given to the init container only (`GitSecret`), so the step never sees
  them.
- **Tools** come from the shared store. A tool's download is kept there
  under its checksum by the first machine or pod to fetch it, and every
  later one takes it from there and checks it, rather than fetching from
  the vendor again (`step.install`). This holds on every engine with a
  store. The compiled workflows still download from the vendor.
- **Caches** (`caches = {...}`) are directories on the node
  (`CacheDir`, by repository and name), so a node's second pod for a step
  finds them warm, as a machine's Docker volumes are. Repositories do not
  share them. They are created owned by root, so a step image that runs
  as another user cannot write them yet.

This lives in `internal/engine/kubernetes` behind `-tags kubernetes`
(ADR 0004), using controller-runtime. It is what both A and B call.

### Open: resources

Kueue counts quota in CPU and memory, so every Job needs requests. Scripts
say nothing about size today. Either there is one default per queue, or
`on` gains a well-known key such as `size` that maps to requests. Decide
before building: it changes the language.

## A. With Temporal

The Temporal engine runs unchanged: the workflow, `Next`, placement by
queue, durability and the replay tests. What changes is how a machine runs a
step.

- `engine.Machine` gains a way to run a step other than `step.Run`, which
  `cmd/starci` fills with the Job launcher. The Temporal package never
  imports Kubernetes, and neither engine reaches into the other.
- The machines become a small Deployment of launchers that need no Docker
  and run no steps themselves. Their gate can be large, since waiting on a
  Job costs almost nothing. Kueue, not the launchers, decides what runs.
- Every step goes to one queue. Placement becomes the Job's node selector,
  so the label-subset queues are not needed.
- **Fairness and priority** are Kueue's: a LocalQueue per repository or team
  in one cohort, with fair sharing, and a WorkloadPriorityClass per event.
  Temporal's fairness keys stop mattering.
- **Durability.** If a launcher dies while waiting, Temporal retries the
  activity on another launcher. That one finds the Job by its name and waits
  on it, so the step is not run twice. A Job that is already finished has
  its result in the store.

**What it adds:** autoscaling without KEDA, a fresh pod for every step, live
logs, and fairness and quotas between teams, on top of everything the
Temporal engine already does.

## B. Without Temporal: a StarciRun and a controller

A new engine, `internal/engine/kubernetes`, behind `-tags kubernetes`.

- **A run is an object.** `StarciRun` (`starci.phin.tech/v1alpha1`, short
  name `srun`) holds the run in its spec (the plan or the script, the
  context, the clone URL, the Kueue queue) and its record in its status
  (every step's result by number, done, ok, error). `kubectl get srun` lists
  runs with their phase. The definition is `internal/engine/kubernetes/crd.yaml`,
  put in a cluster by `starci controller --engine kubernetes --install`.
- **A controller carries runs out.** `starci controller --engine kubernetes`
  reconciles each run: it reads the results of its Jobs that have finished,
  asks `Next`, makes Jobs for the steps not yet started, and writes the
  status. It keeps nothing between turns, so a controller started anew, or a
  second one, carries on where the last left off. A step's Job is named for
  its run and number, so asking twice makes it once.
- **Jobs belong to their run.** Deleting the run (which is how `starci run`
  cancels) takes its Jobs and their pods with it.
- **`starci run --engine kubernetes`** makes the StarciRun and waits for its
  status to say it is done.
- **What a step cannot have** is refused in its result, without a Job:
  `network = False` and packages (as in the Argo target), a bare step with no
  bare image, and artifacts with no shared store.
- **Fairness and priority** come from Kueue, as in A.

**What it adds:** the same pods and scaling as A, runs that survive the loss
of the controller or of whoever started them, and nothing to operate beyond
the controller, the cluster and a bucket.

**What it lacks next to A:** no Temporal UI or history to browse, and no
schedules yet (a `StarciSchedule` kind is the obvious next one). A run's
status holds pointers, not bytes, so it stays small, but it is in etcd: a
run of thousands of steps would want its record moved to the store, as ADR
0003's "Later" describes.

**Without a CRD,** where a cluster will not have one installed, the same loop
could run as a Job of its own with the record in the store. That is not
built.

## Which first

The shared piece first, run by the local loop on a developer's machine
against a kind cluster with Kueue installed. That is B without the driver
Job. Then the driver Job for B, or the launcher for A, whichever is wanted
at work first. Neither waits on the other.

## Tests

- **Shared:** `enginetest.Run` against kind with Kueue installed, behind
  `STARCI_TEST_KUBERNETES`. Every shared test applies, including services as
  sidecars and `network = False` (kind's CNI must enforce NetworkPolicy, or
  use Calico).
- **Placement:** two kind nodes with different labels.
- **Kueue:** a LocalQueue with quota for one Job: a second waits, then runs.
- **B, durability:** delete the driver's pod partway through a step of an
  advanced script. The run must resume, finished steps must not run again,
  and the run must pass. This is the same test as the Temporal engine's.
- **A, durability:** kill a launcher while it waits on a Job. The step must
  not be run twice.

## Open questions

- Resources: a default per queue, or a `size` key on `on`?
- One LocalQueue per repository or per team, and who creates them?
- Does work's Temporal (if any) run in the same cluster, or is it Temporal
  Cloud? For A, launchers need to reach it.
- Does the EKS cluster have the VPC CNI's network policy support turned on?
