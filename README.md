# Lens

Lens generates typed Go views for JSON and structured logs. Keep the rules for each field next to its declaration. Log a masked email in the default view, allow the full address in a restricted audit view, and leave the token out of both.

```go
//go:generate go tool lensgen -views audit

//lens:generate
type Request struct {
    ID      int64  `json:"id" lens-all:"show"`
    Email   string `json:"email" lens:"mask=email" lens-audit:"show"`
    Token   string `lens-all:"-"`
    Payload []byte `lens-all:"len,name=payload_bytes,omitempty"`
}
```

Run the generator in the package that declares `Request`. Lens emits ordinary Go types and methods. It resolves tags and checks formatter arguments during generation.

```go
req := Request{ID: 7, Email: "alice@example.com", Token: "private"}
slog.Info("received", req.Lens().Slog())
```

| Pass to `json.Marshal` | Result |
|---|---|
| `req.Lens()` | `{"id":7,"email":"a***@example.com"}` |
| `req.LensAudit()` | `{"id":7,"email":"alice@example.com"}` |

**Always pass the view.** The original struct keeps its existing logging and serialization behavior. Only send the audit view to a destination allowed to receive full addresses.

## One view, multiple outputs

Each call to `Lens()` builds a typed view. Reuse it to run the field rules once.

```go
view := req.Lens()
slog.Info("received", view.Slog()) // key "request"
data, err := view.JSON()
```

JSON and slog are enabled by default. You can still use `json.Marshal(view)` and `slog.Info("received", "request", view)`. To enable [Zap](examples/zap/main.go), add `go.uber.org/zap` to your Go module and set the following in `lens.json` before regenerating.

```json
{"consumers": ["json", "slog", "zap"]}
```

```go
logger.Info("received", view.Zap())
slog.Info("forwarded", view.Slog("original"))
logger.Info("forwarded", view.Zap("original"))
```

The log key defaults to the source type in lower camel case. An explicit key changes only the outer name. The view determines which fields can be shared with each destination.

## Quick start

Use Go 1.24 or newer. The installation commands target Lens `v0.1.0`. You can also [run the examples](#run-the-examples) directly from a checkout.

### Install in your Go module

Copy the `Request` declaration above, including both directives, into a Go file below your package declaration. Run these commands in that package.

```sh
go get -tool github.com/AlekseyKanaev/lens/cmd/lensgen@v0.1.0
go generate .
go mod tidy
go tool lensgen -views audit -check
go test ./...
```

The [Go tool dependency](https://go.dev/doc/go1.24#tools) records the resolved version in `go.mod`. Commit `go.mod`, `go.sum` and the generated `zz_lens.gen.go` so your team can reproduce the views. Run `go generate .` again after changing a tag.

### Standalone generator

For a standalone executable, put the Go binary directory on your `PATH` and use `//go:generate lensgen -views audit` in the source file. Build the generator with the same Go toolchain you use for the target package. Reinstall it after a Go upgrade. A generator built with an older Go version can reject a newer module.

```sh
go install github.com/AlekseyKanaev/lens/cmd/lensgen@v0.1.0
go get github.com/AlekseyKanaev/lens@v0.1.0
go generate .
go mod tidy
lensgen -views audit -check
go test ./...
```

The second command adds the runtime used by this example. The runtime depends only on the standard library. Simple views using `show`, `len` or `present` can compile without importing Lens. The generator uses `golang.org/x/tools/go/packages` during generation.

### Run the examples

From the Lens repository root, try the [basic example](examples/basic/main.go), the [three views](examples/projections/main.go) and [structured logging](examples/logging/main.go).

```sh
go run ./examples/basic
go run ./examples/projections
go run ./examples/logging
(cd examples/zap && go run .)
```

The [examples](examples/README.md) include generated code and expected outputs. Edit a tag, run `go generate ./examples/...` and inspect the resulting `zz_lens.gen.go` file. Run `go test ./examples/...` to check the outputs. The [Zap example](examples/README.md#zap) has a separate module to keep the dependency optional.

## Choose a field rule

Fields without a matching rule stay out by default. Named views are independent of the default view. A view-specific rule replaces the **entire** shared rule, including output names and options. A shared exclusion is absolute.

| Tag | Effect |
|---|---|
| `lens-all:"-"` | Exclude the field in every view. |
| `lens:"mask"` | Replace the whole value with `***`. |
| `lens:"redact"` | Replace the value with the configured redaction placeholder. |
| `lens:"mask=2"` | Keep two Unicode code points at each end. If they meet or overlap, mask everything. |
| `lens-all:"mask=0,4" lens-debug:"-"` | Keep the last four code points when at least one stays hidden. Omit in debug. |
| `lens:"@trim\|@accountDigits=AC,8\|mask=0,4"` | Call two local Go functions with typed arguments, then mask the result. |
| `lens:"present"` | Report a nonzero scalar or a non-nil pointer, slice or map. |
| `lens:"len,name=size,omitempty"` | Skip empty input. Return a code point count for strings or an element count for collections under the key `size`. |
| `lens:"[]mask=email"` | Mask each email separately. |
| `lens:"map[mask=email]len"` | Emit a list of masked keys and value lengths. |
| `lens:"text\|mask=0,1"` | Validate UTF-8 bytes before revealing the last code point. |

A [custom formatter](examples/formatting/main.go) is a function in the same Go package. Its first parameter receives the field or the previous step's result. It returns `string` or `(string, error)`. Lens emits direct calls from left to right. See the [tag reference](DESIGN.md#tag-language) for the full grammar.

## Configure generation

Run `lensgen` in one package at a time. Select roots with `//lens:generate` on their declarations, `-type User,Order`, or both. The closest `lens.json` up to the module root supplies defaults. Explicit flags override individual settings.

| Command | Behavior |
|---|---|
| `go tool lensgen` | Generate `zz_lens.gen.go` or update the configured output if it changed. |
| `go tool lensgen -validate` | Check tags, types, nested views and generated names without writing a file. |
| `go tool lensgen -check` | Type-check the pending output with the package and fail if the file is missing or stale. |
| `go tool lensgen -strict` | Require a decision for each reachable field in each generated view. |
| `go tool lensgen -help` | List all command-line options. |

The default API uses pointer receivers. Set `"api": "functions"` for standalone functions. The [`consumers` list](DESIGN.md#output-consumers) replaces the defaults. For example, `"consumers": ["json"]` omits both logging adapters. See the [sample configuration](examples/config/lens.json) and [configuration reference](DESIGN.md#generator-configuration).

By default, `redact` and failed transformations produce `[REDACTED]`. To change that [placeholder](DESIGN.md#redaction-placeholder), set `"redaction": "[HIDDEN]"` in `lens.json` and regenerate. A full `mask` still produces `***`. See the [logging example](examples/README.md#errors-and-logging).

## What a view can reveal

- Review every `show`, partial mask, map key and custom function. `mask=email` keeps the domain visible. Lengths and presence flags also disclose information.
- When a transformation fails, Lens redacts that value and keeps independent elements. The [logging example](examples/logging/main.go) shows how a failed mask affects just one email.
- Normal mode discovers eligible local projections for dynamic fields. Use [strict mode with a dynamic list](examples/dynamic/lens.json) to restrict a field to specific concrete types.
- Lens rejects recursive projections and build-dependent model declarations. Direct projection of external structs is deferred. Check the [type limits](DESIGN.md#type-coverage) and [build checks](DESIGN.md#build-and-name-checks).
- Commit generated files and run `-check` with the same flags and build settings as generation. Review visibility changes before deploying. See [SECURITY.md](SECURITY.md) for private reporting.

## Development

[Contributing](CONTRIBUTING.md) covers local checks and where to make changes. The [benchmarks](benchmarks/README.md) distinguish current generated code from the original design experiments. See the [changelog](CHANGELOG.md) for release notes and upgrade guidance.

## License

[Apache License 2.0](LICENSE)
