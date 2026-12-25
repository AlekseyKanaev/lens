# Resolver fixtures and handwritten previews

These models test how tags and local functions resolve together. The handwritten tests illustrate earlier design decisions. For generated code and executable output tests, start with the [runnable examples](../../examples/README.md). The [chaining benchmark](../../benchmarks/chaining/README.md) uses the same Contact model.

## Length, presence and omission

The [submission example](metadata.go) uses `len` to expose a count and `present` to expose a boolean. Run the preview from the Lens project root.

```sh
go test -v -count=1 -run '^TestMetadataPreview$' ./internal/fixtures
```

The title `"café"` has four Unicode code points. The same text in a byte slice has five bytes. An initialized empty slice and a pointer to `false` are both present. A nil note with `present,omitempty` is omitted.

Lens [checks the source first](../../DESIGN.md#omission-before-transformation). An empty token skips masking. The nonzero latency of 500 µs becomes zero whole milliseconds and remains in the output.

```json
{"title_length":4,"payload_bytes":5,"tags_set":true,"consent_set":true,"latency_ms":0}
```

The Go fields remain `v.Title` and `v.Latency`. Only the output keys change to `title_length` and `latency_ms`. On the generated view, [`v.HasLatency()`](../../DESIGN.md#presence-accessors) returns `true` for this 500 µs input and `false` for a zero duration.

Lens chose **option C** from the [optional field comparison](../../benchmarks/optional/README.md). Optional scalar fields keep their ordinary Go types. The projector [accumulates presence bits locally](../../DESIGN.md#presence-bitsets) and stores each word once. JSON and `slog` use those bits to distinguish an omitted latency from a present zero. The [handwritten preview](metadata_test.go) uses pointers to illustrate that output behavior. The [presence benchmark](../../benchmarks/presence/README.md) compares the chosen layout with individual booleans and direct bitset updates.

## Nested views

The [order example](nested.go) uses the [same actions at every depth](../../DESIGN.md#nested-views). The Go field remains `Shipping` in both views that select it. Its JSON key is `ship_to`.

```go
Shipping *Address `lens-all:"show,name=ship_to,omitempty" lens-debug:"-"`
Items    []Item   `lens:"len,name=item_count" lens-audit:"show,name=items"`
```

**Default.** Show only the country and item count. Counting the items never visits their fields.

```json
{"id":42,"ship_to":{"country":"DE"},"item_count":2}
```

**Audit.** Add the city and project each item. Its unit cost stays private.

```json
{"id":42,"ship_to":{"country":"DE","city":"Berlin"},"items":[{"sku":"A1"},{"sku":"B2"}]}
```

**Debug.** The parent excludes the shipping branch. Even the shared country rule is unreachable.

```json
{"id":42}
```

When `Shipping` is nil, `omitempty` removes the entire `ship_to` key before traversing the address.

### Embedded fields, dynamic types and recursion

The other [nested examples](nested.go) illustrate three cases.

- `Shipment` embeds `Address`. The [default nested layout](../../DESIGN.md#embedded-fields) produces `{"id":42,"Address":{"country":"DE"}}`. The inline setting produces `{"id":42,"country":"DE"}`.
- `DeliveryBatch.Destination` can hold an `Address` through `any`. Apply the selected address rules just as for a statically typed field. The map uses `len` to count recipients without reading their addresses.
- `Employee.Manager` uses `present` to report whether a manager is assigned. Changing the tag to `show` would create the [rejected recursive path](../../DESIGN.md#rejecting-recursive-projections) `Employee.Manager → Employee`.

### Dynamic types

Both configurations select [`DeliveryBatch`, `Address` and `PickupPoint`](nested.go). The field `Destination any` uses `lens-all:"show,name=destination"`. Compare the [dynamic type rules](../../DESIGN.md#dynamic-types) for this field in the audit view.

- [Normal mode](dynamic.normal.json) discovers the local projections automatically. Both addresses and pickup points are eligible.
- [Strict mode](dynamic.strict.json) explicitly allows only `"DeliveryBatch.Destination": ["Address", "*Address"]`. The key uses the Go field name. A separate `PickupPoint` projection still exists, but this field cannot expose it.

Use the normal configuration to try automatic discovery. Applying `-strict=false` to the strict configuration fails because its explicit list would become inactive.

| Runtime input | Normal `destination` | Strict `destination` |
|---|---|---|
| `Address` or `*Address` in Berlin | `{"country":"DE","city":"Berlin"}` | `{"country":"DE","city":"Berlin"}` |
| `PickupPoint` or `*PickupPoint` | `{"code":"P42"}` | `"[REDACTED]"` |
| The enclosing `DeliveryBatch` or a pointer to it | `"[REDACTED]"` | `"[REDACTED]"` |
| `nil` or a typed nil `*Address` | `null` | `null` |
| Unknown type, including a type with its own `LensAudit` method | `"[REDACTED]"` | `"[REDACTED]"` |

Both modes redact unsupported destination types. Normal discovery skips `DeliveryBatch` because selecting it would create a [recursive projection](../../DESIGN.md#rejecting-recursive-projections). The strict example omits it from the list. Explicitly listing it would fail generation. The street and pickup access code stay private in both modes. The [handwritten preview](dynamic_test.go) exercises both switches without running a generator.

```sh
go test -count=1 -v -run '^TestDynamicPreview$' ./internal/fixtures
```

## Slices and arrays

The [recipient batch](slices.go) uses an [explicit `[]` prefix](../../DESIGN.md#slices-and-arrays) for each level of element transformations. Each `[]` applies the rest of the rule to every element, including the entire chain. A fixed array keeps its original size. The following examples show the projected field values.

| Input | Tag | Expected value |
|---|---|---|
| `[]string{"alice@example.com", "bob@example.com"}` | `lens:"[]mask=email"` | `["a***@example.com","b***@example.com"]` |
| `[2]string{" AC-123456 ", " AC-654321 "}` | `lens:"[]@trim\|mask=0,4"` | `["***3456","***4321"]` |
| A nil pointer and a pointer to `false` in `[]*bool` | `lens:"[]present"` | `[false,true]` |
| `{"sales":["alice@example.com"]}` | `lens:"map[show][]mask=email,omitempty"` | `{"sales":["a***@example.com"]}` |
| `[{"Authorization":"secret"}]` | `lens:"[]map[show]mask"` | `[{"Authorization":"***"}]` |

For `Groups` containing `[["café","Go"],["Ada"]]`, the three views differ only in how deep they count.

| View | Rule | Expected output |
|---|---|---|
| Default | `len` | `{"group_count":2}` |
| Audit | `[]len` | `{"group_sizes":[2,1]}` |
| Debug | `[][]len` | `{"label_lengths":[[4,2],[3]]}` |

The `omitempty` check runs once on the source field. For example, `[]len,omitempty` on `[]string{"", "Go"}` returns `[0,2]`. The zero stays in its original position.

## Byte slices

The [byte fields](bytes.go) illustrate the difference between counting bytes and masking text. For `[][]byte`, `len` counts buffers and `[]len` returns the byte count of each buffer. For a single `[]byte`, an element rule receives one byte at a time.

Use [`text`, `hex` or `base64`](../../DESIGN.md#byte-slices-and-arrays) to select a string representation before partial masking. For `text|mask=0,1`, validate the entire buffer as UTF-8 before revealing the last code point. The [handwritten preview](bytes_test.go) uses the following inputs.

| Input | Byte count | Projected text |
|---|---|---|
| `[]byte("code-7")` | 6 | `"***7"` |
| `[]byte("café")` | 5 | `"***é"` |
| `[]byte("é")` | 2 | `"***"` |
| `[]byte{0xff, '7'}` | 2 | `"[REDACTED]"` |
| `[]byte{'a', 0xc3}` | 2 | `"[REDACTED]"` |

For the binary sample `[]byte{0xde, 0xad, 0xbe, 0xef, 0x12, 0x34}`, the mask counts characters in the encoded string.

| Tag | Result |
|---|---|
| `lens:"mask"` | `"***"` |
| `lens:"text\|mask=0,1"` | `"[REDACTED]"` |
| `lens:"hex"` | `"deadbeef1234"` |
| `lens:"hex\|mask=4"` | `"dead***1234"` |
| `lens:"base64"` | `"3q2+7xI0"` |
| `lens:"base64\|mask=2"` | `"3q***I0"` |

Both encodings are reversible. Use standalone conversions only for public data. For a batch of tokens, `lens:"[]text|@trim|mask=0,4"` runs the full chain on each byte slice.

```sh
go test -count=1 -v -run '^TestByte' ./internal/fixtures
```

## Map keys and values

The [directory and contact examples](maps.go) use `map[key rule]value rule`. Explicitly shown string keys produce an object. Transformed or non-string keys produce a list of pairs. Omit keys with `map[-]mask=0,4` to return only masked values, or omit values with `map[show]-` to return only keys. See the [example outputs by view](../../examples/maps.md) and [map rules](../../DESIGN.md#map-keys).

## Compact masks

The [mask examples](masks.go) use `ABCDEFGHIJKLMNOP` as input.

| Tag | Visible characters | Expected output |
|---|---|---|
| `lens:"mask"` | None | `***` |
| `lens:"mask=3"` | Three at each end | `ABC***NOP` |
| `lens:"mask=6,4"` | First six and last four | `ABCDEF***MNOP` |
| `lens:"mask=6,0"` | First six only | `ABCDEF***` |
| `lens:"mask=0,4"` | Last four only | `***MNOP` |

If the visible ends meet or overlap, the entire value becomes `***`. For example, `mask=3` on `ABCDEF` yields `***`. See the [mask rules](../../DESIGN.md#compact-string-masks) for how counts interact with `name=`.

## Custom functions

The [export record](export.go) uses `@` to select an [application function](rules.go). The field value supplies the first argument. Extra arguments follow `=` in declaration order. The trailing `name=` option sets the output key.

| Tag | Direct Go call | Views |
|---|---|---|
| `lens-all:"@maskAccount=4"` | `maskAccount(record.Account, 4)` | Default and audit |
| `lens:"@formatSize=KiB,2,name=size"` | `formatSize(record.Bytes, "KiB", 2)` | Default |
| `lens-audit:"@formatDate=\"Jan 2, 2006\",name=date"` | `formatDate(record.CreatedAt, "Jan 2, 2006")` | Audit |

### Different arguments per projection

The [account event](projections.go) uses a shared rule and two overrides.

```go
Account string `json:"account" lens-all:"@maskAccount=2" lens-audit:"@maskAccount=4" lens-debug:"-"`
```

For `AC-12345678`, the default view shows `AC-***78` and the audit view shows `AC-***5678`. The debug view omits the field and skips the function call.

### When a rule fails

| Example | Proposed behavior |
|---|---|
| `lens:"@maskAccount"` | Stop generation. The function requires a visible digit count. |
| `lens:"@maskAccount=four"` | Stop generation. The second argument must be an integer. |
| `maskAccount("AC-1234", 4)` | The application rule returns an error because all digits would be visible. Emit `[REDACTED]` and discard the result and error text. |

## Errors and logging

The [logging preview](logging_test.go) models the generated API by hand. JSON and `slog` are enabled by default. A single projection can supply both.

```go
payment := Payment{ID: 42, Accounts: []string{"AC-12345678", "invalid", "AC-87654321"}}
view := payment.Lens()
slog.Info("payment", view.Slog("event"))
data, err := view.JSON()
```

The `[]@maskAccount=2` rule fails on the middle account. Lens redacts that element and finishes projecting the others. The projected type implements `slog.LogValuer`. Call `view.Slog()` to use the default key `payment` or `view.Slog("event")` to choose another key. Function mode returns the same view from `LensPayment(&payment)`. Set `"consumers": ["json"]` to skip the logging integration.

For a slice of nested views, `slog.TextHandler` prints the projected array as JSON text and `slog.JSONHandler` writes an array. The [generated handler tests](../generator/testdata/wire/behavior_test.go) demonstrate renamed fields, optional values and per-element redaction for slices, maps and interface values.

The JSON returned by `view.JSON()` matches the `event` object in the structured log.

```json
{"id":42,"accounts":["AC-***78","[REDACTED]","AC-***21"]}
```

The text handler renders the same fields under the `event` group.

```text
event.id=42 event.accounts="[AC-***78 [REDACTED] AC-***21]"
```

The test checks that JSON, both standard `slog` handlers and ordinary Go formatting keep original account numbers out of the output. It also simulates an error and a panic containing the input and verifies that mutating the source leaves the view unchanged.

```sh
go test -count=1 -v -run '^TestLoggingPreview$' ./internal/fixtures
```

## Expected projections

For the [export record](export.go), use reference `AB12345678`, account `AC-12345678`, size `1536` bytes and creation time `2026-12-25T01:00:00+02:00`. The date formatter converts to UTC. The token is always excluded.

### Default

```json
{"reference":"AB***678","account":"AC-***5678","size":"1.50 KiB"}
```

### Audit

```json
{"account":"AC-***5678","date":"Dec 24, 2026"}
```

### Debug

The explicit `lens-debug:"-"` on the account overrides its shared mask. The byte count remains a number.

```json
{"bytes":1536}
```
