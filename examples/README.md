# Running the Lens examples

To try Lens without a checkout, [run the one-command demo](../README.md#try-lens-in-one-command).

Run the commands below from the Lens project root with Go 1.24 or newer. Each example includes its generated Go file, so you can run it immediately. Start with [the input struct](basic/main.go), compare [the generated view](basic/zz_lens.gen.go) and check [the expected JSON](basic/main_test.go).

```sh
go run ./examples/basic
# {"id":7,"email":"a***@example.com"}
```

| Run | What to look for |
|---|---|
| `go run ./examples/basic` | [Request](basic/main.go) masks an email, drops a token and omits an empty payload. |
| `go run ./examples/projections` | [Event](projections/main.go) exposes two account digits by default, four in audit and a trace ID in debug. |
| `go run ./examples/masking` | [Masks](masking/main.go) range from a full mask to Unicode prefixes and suffixes. |
| `go run ./examples/formatting` | [Transfer](formatting/main.go) calls two local functions, binds a string and an integer, then masks the last result. |
| `go run ./examples/collections` | [Batch](collections/main.go) handles slices, arrays, bytes and a map with colliding masked keys. |
| `go run ./examples/nested` | [Order](nested/main.go) selects different address fields for the default and audit views. |
| `go run ./examples/dynamic` | [DeliveryBatch](dynamic/main.go) accepts two concrete types and redacts an unlisted type. |
| `go run ./examples/logging` | [Delivery](logging/main.go) logs a JSON record with two masked emails and one redaction using `Slog()`. |
| `(cd examples/zap && go run .)` | [Zap](zap/main.go) logs a user and an owner with a custom key. |
| `go run ./examples/demo` | The [demo](demo/main.go) imports the [configured package](config/user.go) and uses all three views. |

To change a tag, edit the source declaration, run `go generate ./examples/...` and inspect the resulting `zz_lens.gen.go` file. Run `go test ./examples/...` to compare the results with the expected output. The directives invoke the generator from this checkout. See the [quick start](../README.md#quick-start) to use it in another module.

## Using a view

Build a view once to apply its rules. The default `JSON()` and `Slog()` methods work on the same value.

```go
view := user.Lens()
data, err := view.JSON()
slog.Info("request", view.Slog())         // key "user"
slog.Info("request", view.Slog("sender")) // key "sender"
```

The [basic example](basic/main.go) checks the JSON encoding error. The [configured example](config/user_test.go) checks the result from a real `slog.JSONHandler`. Both consumers use the same field names and omission rules.

## Zap

The [Zap example](zap/main.go) uses a separate Go module. Its [configuration](zap/lens.json) lists all three consumers because an explicit list replaces the defaults.

```json
{"consumers": ["json", "slog", "zap"]}
```

```go
logger.Info("request", user.Lens().Zap(), owner.Lens().Zap("owner"))
```

```json
{"level":"info","msg":"request","user":{"id":7,"email":"a***@example.com"},"owner":{"id":8,"email":"[REDACTED]"}}
```

From the repository root, run the example and compare output across all three consumers with [its tests](zap/main_test.go).

```sh
(cd examples/zap && go run .)
(cd examples/zap && go generate . && go test ./...)
```

In your own package, run `go get go.uber.org/zap` before enabling Zap and regenerating. Only packages that select Zap need the dependency.

## Strict configuration

The [configuration](config/lens.json) selects `User` by name and enables strict coverage with the default JSON and slog consumers. The [projections example](projections/lens.json) uses the same strict coverage with a `//lens:generate` directive. A field visible only in debug needs a decision in each of the other views.

```go
TraceID string `json:"trace_id" lens:"-" lens-audit:"-" lens-debug:"show"`
```

Check the configured package without changing any files.

```sh
(cd examples/config && go run ../../cmd/lensgen -check)
```

## Nested views

In [Order](nested/main.go), `lens-all:"show,omitempty"` on `Shipping` visits the address only when the pointer is set. Both views include the country. Only audit includes the city. Both omit the street. The JSON key is `ship_to` in both views.

## Dynamic types

The [strict list](dynamic/lens.json) for `DeliveryBatch.Destination` allows `Address` and `*Address`. A separate projection exists for `PickupPoint`, but this field still redacts it. Compare [automatic and explicit selection](../internal/fixtures/README.md#dynamic-types).

## Slices and arrays

In [Batch](collections/main.go), `lens:"[]mask=email"` applies to each email and `lens:"[]mask=0,2"` preserves the shape of the codes array. Two map keys mask to `a***@example.com`. The [expected output](collections/main_test.go) retains both pairs. Go map order can vary, so the example sorts the projected pairs before printing. See [map keys and values](maps.md) for all four shapes.

## Byte slices

The batch label contains the UTF-8 bytes of `café`. The rule `lens:"text|mask=0,1"` yields `***é`. The rule `lens:"len"` counts five bytes on this buffer and four code points on a string containing the same text. Hex and base64 are reversible. See [byte conversions](../internal/fixtures/README.md#byte-slices).

## Errors and logging

[Formatting](formatting/main.go) stops at the first failed call in `lens:"@trim|@accountDigits=AC,8|mask=0,4"`. [Logging](logging/main.go) passes `delivery.Lens().Slog()` directly to the logger. The [expected record](logging/main_test.go) omits timestamps for reproducibility.

The [logging configuration](logging/lens.json) overrides the default `[REDACTED]` placeholder for this package.

```json
{
  "redaction": "[HIDDEN]"
}
```

Run `go run ./examples/logging`. Lens masks the local parts of the two valid addresses and replaces the invalid middle address with `[HIDDEN]`.

```json
{"level":"INFO","msg":"queued","delivery":{"recipients":["a***@example.com","[HIDDEN]","b***@example.org"]}}
```

Compare with `go run ./examples/demo`, which uses the default `[REDACTED]`. To try another placeholder, edit `redaction` in `examples/logging/lens.json`, run `go generate ./examples/logging` and rerun the logging example. The same setting controls explicit `lens:"redact"` fields. A full `lens:"mask"` still emits `***`.

For more detail, see the [tag reference](../DESIGN.md#tag-language), [additional resolver fixtures](../internal/fixtures/README.md) and [benchmarks](../benchmarks/README.md).
