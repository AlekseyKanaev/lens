# Optional field prototype

Lens chose **option C** for [optional scalar results](../../DESIGN.md#omission-before-transformation). Callers read ordinary Go fields. Generated JSON and `slog` methods use a [private bitset built in local variables](../../DESIGN.md#presence-bitsets) to preserve zero results when the source was present. The [presence benchmark](../presence/README.md) compares that layout with the individual booleans used in this earlier prototype.

This page preserves the original comparison. The [three handwritten projectors](optional.go) take the same `Request`. They test `omitempty` on each source field, then transform the fields that passed.

| Candidate | How to tell if latency is present | Go value | Inline view size on amd64 |
|---|---|---|---:|
| A. Pointers | `v.Latency != nil` | `*v.Latency` | 40 B |
| B. Generic `Optional[T]` | `v.Latency.Set` | `v.Latency.Value` | 80 B |
| C. Private flags | `v.hasLatency` inside the generated package | `v.Latency` | 56 B |

Inline size counts the struct itself. A pointer view also needs storage for the scalars it points to. In option C, `v.hasLatency` is private to this prototype. Reading `v.Latency` alone cannot distinguish an absent field from a present zero.

## What stays the same

The request has one required ID and four optional fields. The token becomes `"***"`, the label is trimmed, latency becomes whole milliseconds and a non-nil consent pointer contributes a copy of the boolean. The [correctness tests](optional_test.go) exercise all three views with JSON and a real `slog.JSONHandler`. They also check escaping, masking and independence from a later change to the original boolean.

For example, the following input has no token. The other three optional fields all produce zero values.

```go
no := false
in := Request{ID: 42, Label: "   ", Latency: 500 * time.Microsecond, Consent: &no}
```

The JSON view and the structured log's `event` attribute both contain the following object.

```json
{"id":42,"label":"","latency_ms":0,"consent":false}
```

## How the benchmark works

| Input | Optional fields supplied |
|---|---|
| Absent | None |
| Mixed | Token and latency |
| Zero | Whitespace label, sub-millisecond latency and a pointer to false |
| Full | All four, each producing a nonzero result |

The [benchmark](optional_bench_test.go) uses the same inputs and logger configuration for each strategy. `Project` returns a typed result. `JSON` and `Slog` use a precomputed view. `ProjectJSON` and `ProjectSlog` create a new view on every iteration. The logging benchmarks send one grouped attribute to an enabled JSON handler writing to `io.Discard`. Encoding runs inside the timed loop, with no disk or network writes.

- Pointers use ordinary `encoding/json` fields with `omitempty`. Each present scalar gets its own copy.
- Generic optionals use `omitzero`, an `IsZero` method that checks presence and a field-level `MarshalJSON` for the value.
- Private flags use a view-level `MarshalJSON` that builds a temporary pointer view for the standard encoder. This measures a simple generated implementation. A specialized JSON encoder could cost less.

All three call the same `slog` attribute builder. The prototype isolates optional scalars. It excludes tag parsing, generator execution, diagnostic collection and custom-function panic guards.

## Results

Seven runs of the full matrix on Go 1.27.3, darwin/amd64, Intel Core i5-1038NG7, with `-cpu=1` and `-benchtime=200ms`. The [CSV](results.csv) includes each timing, the median and range, and median bytes and allocations per operation for all 60 combinations.

### All four optional fields present

Each cell gives median **ns/op** followed by **allocations/op**. Each column was measured independently.

| Representation | Project | JSON | Project + JSON | slog | Project + slog |
|---|---:|---:|---:|---:|---:|
| Pointers | 282.2 / 4 | 2,590 / 3 | 2,780 / 7 | 4,403 / 2 | 4,741 / 6 |
| Optional | 32.56 / 0 | 5,980 / 17 | 7,968 / 17 | 4,971 / 2 | 4,839 / 2 |
| Flags | 47 / 0 | 6,182 / 7 | 4,848 / 7 | 4,469 / 2 | 5,208 / 2 |

The timings varied substantially. For projection plus logging, the full-input ranges were 2.76–7.91 µs with pointers, 3.25–8.81 µs with optionals and 2.18–11.26 µs with flags. The ranges overlap. These measurements do not establish a logging speed winner.

### Allocation counts across all inputs

Each cell gives **projection / projection + JSON / projection + slog** allocations per operation. Counts were stable across the seven runs.

| Input | Pointers | Optional | Flags |
|---|---:|---:|---:|
| Absent | 0 / 3 / 2 | 0 / 7 / 2 | 0 / 7 / 2 |
| Mixed | 2 / 5 / 4 | 0 / 12 / 2 | 0 / 7 / 2 |
| Zero | 3 / 6 / 5 | 0 / 13 / 2 | 0 / 7 / 2 |
| Full | 4 / 7 / 6 | 0 / 17 / 2 | 0 / 7 / 2 |

Pointers add one allocation for each populated optional scalar. They use the fewest bytes for projection plus JSON across all four inputs, including 224 B/op for the full input compared with 416 for optionals and 448 for flags. Both inline layouts keep the projection itself allocation-free here. With all fields present, flags use 272 B/op for projection plus logging, compared with 288 for optionals and 304 for pointers.

Pointers give callers a simple nil check and use ordinary JSON tags. Flags retain scalar field access and keep logging allocations flat in this experiment, at the cost of generated presence handling and a custom JSON path. Generic optionals expose presence directly to callers and have the largest inline size in this experiment.

## Reproduce

Run from the Lens project root. The first command checks output and prints the inline sizes. The loop runs the entire matrix seven times.

```sh
go test -count=1 -v ./benchmarks/optional/*.go
for round in 1 2 3 4 5 6 7; do
    go test -run '^$' -bench '^BenchmarkOptional$' -benchmem -benchtime=200ms -cpu=1 -count=1 ./benchmarks/optional/*.go
done
```
