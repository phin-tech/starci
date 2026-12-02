# How it fits together

| Package | |
|---|---|
| `internal/plan` | The language: evaluating scripts in both modes, and deciding what a run does next. Knows no engine; an engine asks it what is next, given the results so far, and runs what it says. |
| `internal/step` | Running one step on one machine: fetch, sandbox, container, result cache, the artifacts it keeps and is handed. Knows no engine either. |
| `internal/engine` | What starci asks of whatever carries a run out: the `Engine` interface. |
| `internal/engine/local` | The engine that is this machine: it asks `plan` what is next and runs each step with `step`, several at once. |
| `internal/engine/kubernetes` | The engine where a run is a StarciRun object, carried out by a controller, with each step a Job. Compiled in only with `-tags kubernetes`. |
| `internal/engine/temporal` | The engine whose steps run on a pool of machines through a Temporal server. Compiled in only with `-tags temporal`. |
| `internal/engine/enginetest` | What an engine has to get right, as tests every engine is put through. |
| `internal/compile` | Writing a basic plan out for GitHub Actions, CircleCI, Argo or Temporal, or as an executable. |
| `internal/ciinfo` | Reading why a run started from the CI tool starci is running inside. |
| `internal/store/s3` | The shared store, in a bucket: results, and the blobs artifacts are kept as. |
| `internal/tracing` | A run as an OpenTelemetry trace, whatever the engine. |

## Engines

starci decides what a run is: which steps, in what order, each given which
files. Getting those steps onto machines, waiting for them, and surviving a
machine going away is an engine's job.

The two meet at one question: what is next? An engine hands `plan` the
results so far and is told the steps to run now, each with its number, or that
the run is over. It runs them, records their results, and asks again. Nothing
is kept between questions, so whatever keeps the results is the run's record,
and asking again after a machine is lost picks the run up where it was (see
the [decision](adr/0003-starci-says-what-is-next.md)). The same question is on
the command line as `starci next`, with `starci step` to run one step, for an
engine that is not written in Go ([Carrying a run out from another
tool](driving.md)).

An engine in Go has to do one thing:

```go
type Engine interface {
    Name() string
    Can() Capabilities
    Execute(ctx context.Context, r Run) (Result, error)
}
```

`Can` says which of the things a run may ask for the engine honours: surviving
an interruption, and placing steps by label. What a run asks for that its
engine cannot do is said before the run starts, not dropped: `starci run` on a
script with `on` rules prints which steps lost them.

The local engine has neither: there is nowhere else to place a step and no
record to resume from. The Temporal engine runs a run as a workflow that asks
what is next as an activity, and each step as an activity on whichever of its
pool's machines takes it (`starci machine --engine temporal`). It is
durable, and places steps by `on` though not by `prefer` or `avoid` (see
[the plan](plans/temporal-engine.md)). It is compiled
in only when asked for (see the
[decision](adr/0004-an-engine-sdk-behind-a-build-tag.md)). The
Kubernetes engine keeps a run's record in a StarciRun object's status, so
it is durable too, and places steps by all of `on`, `prefer` and `avoid`
(see [its plan](plans/kubernetes-jobs.md)). Hatchet was an engine until it
was taken out (see the
[decision](adr/0001-starci-names-no-tool.md)). A new
engine is a package that implements `Engine` and passes the shared tests,
which put real containers through basic and advanced runs and hold the engine
to what `Can` claims:

```go
func TestEngine(t *testing.T) { enginetest.Run(t, myEngine) }
```

An engine with abilities beyond running a run adds a small interface for
each, asked for with a type assertion. There are two: `engine.Pool`, an engine
whose steps run on machines that join it, which `starci machine` asks for;
and `engine.Controller`, an engine carried out by a service starci itself
is, which `starci controller` asks for.

## The store

Each machine keeps what it needs to remember in its state directory
(`STARCI_STATE`, by default `~/.cache/starci`): passing results, by a hash of
everything that decides a step's outcome, and blobs, by the hash of their
content, which is how the [artifacts](scripts.md#handing-files-on) steps keep
are held. A result carries a pointer to each artifact, never the bytes.
`STARCI_STORE` adds a bucket shared with other machines, asked for what a
machine does not have itself (see the [decision](adr/0002-a-store-of-pointers.md)).

## Traces

A run is one OpenTelemetry trace: a span for the run, and under it, for each
step, a `queued` span for how long it waited for a machine and a `step` span
with its parts inside (fetching the commit, identifying its inputs, finding
the image, looking for an earlier pass, running the command). Step spans say
whether the step was reused, where it ran and how it ended.

Set the standard variables and the spans are sent there from `starci run`:

```sh
OTEL_EXPORTER_OTLP_ENDPOINT=https://otlp.example.com   # HTTP; or
OTEL_EXPORTER_OTLP_PROTOCOL=grpc                       # for gRPC
OTEL_EXPORTER_OTLP_HEADERS=authorization=...
```

The trace is starci's own and needs nothing of the engine but to carry two
values with each step (`internal/tracing`). A run's trace id is made from the
run's id, not drawn at random, so an advanced script picked up again after its
machine was lost continues the same trace; the run's own span is recorded once,
when the run ends.

An engine may add tracing of its own on top, inside its package.
