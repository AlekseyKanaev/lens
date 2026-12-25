# Lens benchmarks

## Current generated code

Measure [the generated User projections](../examples/config/zz_lens.gen.go) from the project root. [The benchmark](../examples/config/user_test.go) uses a populated profile and a valid email address. It measures projection and serialization separately.

```sh
go test -run '^$' -bench 'Benchmark(Projection|Serialization)' -benchmem -count=5 ./examples/config
```

Compare repeated runs on the same machine, toolchain and CPU settings. The default path masks an email and the debug path emits fewer fields. Compare `view.JSON()` with `json.Marshal(view)` on the same input. The serialization cases start with a projected value, so they exclude the cost of creating the view.

## Design experiments

These experiments preserve the original decisions and measurements. Each directory includes its own reproduction instructions and conditions.

| Experiment | Question |
|---|---|
| [Chaining](chaining/README.md) | How do direct calls with a panic guard compare with an interpreted chain? |
| [Optional fields](optional/README.md) | How do pointers, wrappers and separate presence metadata affect projection and encoding? |
| [Presence storage](presence/README.md) | How do individual flags compare with direct and locally accumulated bitsets for 16, 64 and 128 fields? |

Use the generated package above for current performance claims. The prototypes isolate implementation choices and omit parts of the current API.
