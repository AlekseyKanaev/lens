<img src="assets/icon.svg" align="right" width="72" height="72" alt="">

# Lens

[![CI on main](https://github.com/AlekseyKanaev/lens/actions/workflows/test.yml/badge.svg?branch=main&event=push)](https://github.com/AlekseyKanaev/lens/actions/workflows/test.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/AlekseyKanaev/lens.svg)](https://pkg.go.dev/github.com/AlekseyKanaev/lens)
[![Latest release](https://img.shields.io/github/v/release/AlekseyKanaev/lens)](https://github.com/AlekseyKanaev/lens/releases/latest)
[![Apache 2.0 license](https://img.shields.io/badge/license-Apache_2.0-blue.svg)](LICENSE)

**One Go struct, different views for logs, audits and debugging.** Lens turns struct tags into typed Go views for JSON, `log/slog` and Zap. Choose which fields to show, mask or omit for each destination. Fields without a matching rule stay out by default.

[Quick start](#quick-start) · [Field rules](#choose-a-field-rule) · [Examples](examples/README.md) · [Configuration](#configure-generation) · [FAQ](#faq)

## Try Lens in one command

Run the [example](examples/projections/main.go) from any directory with Go 1.24 or newer. The release includes generated code, so you can skip cloning the repo and installing the generator.

```sh
go run github.com/AlekseyKanaev/lens/examples/projections@v0.1.0
```

The example prints three JSON lines for the same event. Its account is `AC-12345678`, and its token stays out of every view.

| View | JSON output |
|---|---|
| `event.Lens()` | `{"id":7,"account":"***78"}` |
| `event.LensAudit()` | `{"id":7,"account":"***5678"}` |
| `event.LensDebug()` | `{"id":7,"trace_id":"trace-42"}` |

## Quick start

### Install in your Go module

Copy the `Event` declaration and both directives into a Go file after the package declaration and any imports.

```go
//go:generate go tool lensgen -views audit,debug -strict

//lens:generate
type Event struct {
    ID      int64  `json:"id" lens-all:"show"`
    Account string `json:"account" lens-all:"mask=0,2" lens-audit:"mask=0,4" lens-debug:"-"`
    TraceID string `json:"trace_id" lens:"-" lens-audit:"-" lens-debug:"show"`
    Token   string `lens-all:"-"`
}
```

`lens-all` sets a shared rule. The default view keeps the last two account digits, audit keeps four and debug omits the account. `lens-all:"-"` excludes the token everywhere. This example opts into `-strict` to require a decision for every field in every view.

Run these commands in the package containing `Event`.

```sh
go get -tool github.com/AlekseyKanaev/lens/cmd/lensgen@v0.1.0
go generate .
go mod tidy
go tool lensgen -views audit,debug -strict -check
go test ./...
```

The [Go tool dependency](https://go.dev/doc/go1.24#tools) records the generator version in `go.mod`. Commit `go.mod`, `go.sum` and [`zz_lens.gen.go`](examples/projections/zz_lens.gen.go). After editing a tag, run `go generate .` again. Use the same `-check` command in CI to catch stale output.

### Use the generated views

Import `log/slog` and put these lines inside a function to log the default view under the key `event`.

```go
event := Event{ID: 7, Account: "AC-12345678", TraceID: "trace-42", Token: "private-token"}
slog.Info("received", event.Lens().Slog())
```

**Always pass a view.** Logging or serializing the original `event` bypasses Lens and can expose the token. Send each view only to destinations allowed to receive its fields.

### Standalone generator

If you prefer a standalone executable, put the Go binary directory on your `PATH` and replace the `//go:generate` line with `//go:generate lensgen -views audit,debug -strict`. Build the generator with the same Go toolchain you use for the target package. Reinstall it after a Go upgrade. A generator built with an older Go version can reject a newer module.

```sh
go install github.com/AlekseyKanaev/lens/cmd/lensgen@v0.1.0
go get github.com/AlekseyKanaev/lens@v0.1.0
go generate .
go mod tidy
lensgen -views audit,debug -strict -check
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

## One view, multiple outputs

Lens generates JSON and `log/slog` adapters by default. Reuse the same view to avoid applying field rules twice.

```go
view := event.Lens()
slog.Info("received", view.Slog()) // key "event"
data, err := view.JSON()
```

You can also use `json.Marshal(view)` and `slog.Info("received", "event", view)`. To enable [Zap](examples/zap/main.go), add `go.uber.org/zap` to your Go module and set the following in `lens.json` before regenerating.

```json
{"consumers": ["json", "slog", "zap"]}
```

```go
logger.Info("received", view.Zap())
slog.Info("forwarded", view.Slog("original"))
logger.Info("forwarded", view.Zap("original"))
```

The log key defaults to the source type in lower camel case. An explicit key changes only the outer name.

## Choose a field rule

Fields without a matching rule stay out by default. Named views are independent of the default view. A view-specific rule replaces the **entire** shared rule, including output names and options. A shared exclusion is absolute.

| Tag | Effect |
|---|---|
| `lens:"show"` | Include a scalar value as is in the default view. |
| `lens-all:"-"` | Exclude the field in every view. |
| `lens:"mask"` | Replace the whole value with `***`. |
| `lens:"mask=email"` | Turn `alice@example.com` into `a***@example.com`. |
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

## FAQ

### When should I use Lens?

For a single log representation, a hand-written `slog.LogValuer` can be enough. For a small JSON response, a dedicated output struct works well. Lens helps when several outputs need different rules for the same fields. You can review the rules on the source struct and the [generated methods](examples/projections/zz_lens.gen.go) alongside them.

### What happens when I add a field?

By default, Lens omits a field with no matching rule. The quick start enables `-strict`, so generation fails until every view has a decision. For a new secret, use `lens-all:"-"`. For a debug-only field, follow the `TraceID` example above.

### Does Lens use reflection?

The generator resolves tags and checks formatter arguments ahead of time. For statically known types, the generated code projects fields without reflection. Encoders may still use reflection. The [benchmarks](benchmarks/README.md#current-generated-code) measure building a view and serializing it separately.

## Development

[Contributing](CONTRIBUTING.md) covers local checks and where to make changes. See the [changelog](CHANGELOG.md) for release notes and upgrade guidance.

## License

[Apache License 2.0](LICENSE)
