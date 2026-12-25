# Changelog

## v0.1.0 — 2026-12-25

This first release of Lens generates typed Go views for JSON and structured logging. The generator and runtime require Go 1.24 or newer.

Mark a struct with `//lens:generate` or select it with `-type`. Fields without a matching rule stay out of the view. Use `-strict` to require an explicit decision for each field in each view. Shared rules, independent named views, local formatters, masking and optional fields let you choose what each destination receives.

Generated views include `JSON()` and `Slog()` by default. Add `zap` to the [consumer list](DESIGN.md#output-consumers) to generate `Zap()`. The [Zap example](examples/zap/main.go) keeps its dependencies in a separate Go module.

Set `redaction` in `lens.json` to customize the [placeholder](DESIGN.md#redaction-placeholder) for explicit redaction and runtime failures. The default remains `[REDACTED]`.

### Examples and documentation

- Run [examples](examples/README.md) for masking, custom formatters, independent views, nested data, dynamic types, maps and structured logging. Each generated package has an executable example with expected output.
- Compare generated projections and serialization with the [benchmarks](benchmarks/README.md). Historical design experiments live under `benchmarks/`.
- See [the security policy](SECURITY.md) for private reporting and [the contributor guide](CONTRIBUTING.md) for local checks.

### Upgrading from a development build

- Remove the `checked` key from `lens.json` and switch callers to the single-result projection methods or functions. A failed rule still redacts only its own value. There is no separate runtime failure report.
- `lensgen` now exits with an error if it cannot write its status to standard output. Generation may already have updated the output file.
- Regenerate views with the updated generator. Run `lensgen -check` and the package tests with each build configuration you ship.
- Move conditional model declarations and transformation input types to files that participate in every build. Replace local definitions that inherit imported struct fields with local models and explicit tags.
- Resolve any reported collisions with generated names, file imports or required predeclared identifiers. The diagnostic points to the conflicting declaration.
- Enable strict mode when using a nonempty `dynamic` configuration. Remove the list to use automatic discovery.
- Replace invalid UTF-8 in JSON field names. Two different invalid names can produce the same key during encoding.

### Generated output

- Explicit `[]show` on `[]byte` preserves individual bytes as a numeric JSON array. Bare `show` still encodes the buffer as Base64.
- String-keyed objects [redact invalid UTF-8 keys](examples/maps.md#invalid-utf-8-in-object-keys) with unique numbered names to preserve every entry.
- Generation and freshness checks type-check the fresh file with its package. Failed checks preserve existing output.
- Nested views in collections keep their projected names and omissions in both standard `slog` handlers. Text logs show their projected JSON.
- Custom transformations run in named helpers. Independent elements and map sides retain their individual failure boundaries.
- Simple views can encode their projected fields directly. Other views share a JSON field writer. Finite float slices avoid per-element boxing, and large flat views size log attributes using field presence.
- Email masking avoids extra allocations on Go 1.24.

See the [quick start](README.md#quick-start) for installation and the [design](DESIGN.md) for rule semantics.
