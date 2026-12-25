# Chaining prototype

Run this from the Lens project root to preview the three projections of a [Contact](../../internal/fixtures/contact.go).

```sh
go test -v -count=1 -run '^TestChainPreview$' ./benchmarks/chaining
```

```go
Account string `json:"account" lens-all:"@maskAccount=2" lens-audit:"@maskAccount=4" lens-debug:"-"`
Name    string `json:"name" lens:"@trim|@uppercase|mask=2"`
```

For account `AC-12345678` and name `"  Ada Lovelace  "`, the [preview test](chaining_test.go) checks the following results.

| Projection | JSON output |
|---|---|
| Default | `{"account":"AC-***78","id":"u7","name":"AD***CE"}` |
| Audit | `{"account":"AC-***5678","id":"u7"}` |
| Debug | `{"id":"u7"}` |

Lens selects one rule per field. Audit runs its own four-digit mask on the original account. Debug skips the account function. Only the default projection selects the name, then trims it, uppercases it and shows two characters at each end.

The [test interpreter](chain_prototype_test.go) reads real struct tags and supports string fields, `show`, `-`, numeric masks, `@trim`, `@uppercase` and `@maskAccount`. It builds a temporary map for display. It does not generate Go types, discover arbitrary functions or handle quoted arguments, output renames and nested views. This historical benchmark stays separate from the [full tag grammar](../../DESIGN.md#tag-language).

## Benchmark

Run the [benchmark](chaining_bench_test.go) with the same settings used here.

```sh
go test -run '^$' -bench '^BenchmarkChaining$' -benchmem -count=9 -benchtime=300ms -cpu=1 ./benchmarks/chaining
```

This measures one name transformation. Tag parsing, projection selection, JSON encoding and logging are outside the timed loops. Each path uses the same masking helper and checks its output before timing.

- **Manual** calls the standard string functions and the mask directly.
- **Guarded direct** is a handwritten model of generated code. It calls each function directly with one panic guard for the field.
- **Precompiled** parses the chain once, then loops over functions with a single panic guard and checks each step for errors.

Median nanoseconds per operation across nine runs on Go 1.27.3, darwin/amd64, Intel Core i5-1038NG7. All three paths had identical allocation counts for each input.

| Input | Manual | Guarded direct | Precompiled | Allocations per operation |
|---|---:|---:|---:|---:|
| `"  Jo  "` | 79.5 | 73.1 | 79.8 | 1 (8 B) |
| `"  Ada Lovelace  "` | 174.1 | 205.6 | 201.1 | 2 (24 B) |
| `"ADA LOVELACE"` | 90.8 | 102.6 | 131.1 | 1 (8 B) |

Timing varied between runs. The consistent result was that chaining added no allocations for these inputs. The prototype supports using direct calls in the generator. These numbers do not predict end-to-end logging performance.
