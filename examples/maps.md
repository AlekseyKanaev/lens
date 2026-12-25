# Map keys and values

In `map[key rule]value rule`, the brackets contain the rule for the key. The value rule follows the closing bracket. The [Go examples](../internal/fixtures/maps.go) illustrate the [four output shapes](../DESIGN.md#map-output). Each JSON example shows only the field under discussion. List order is illustrative.

## One map in three views

`AccountDirectory.Tokens` holds private tokens under public service names.

```json
{"billing":"tok-1234","search":"tok-5678"}
```

| View | Effective tag | JSON output |
|---|---|---|
| Default | `lens-all:"map[show]mask=0,4"` | `{"tokens":{"billing":"***1234","search":"***5678"}}` |
| Audit | `lens-audit:"map[-]mask=0,4,name=suffixes"` | `{"suffixes":["***1234","***5678"]}` |
| Debug | `lens-debug:"map[show]-,name=services"` | `{"services":["billing","search"]}` |

The default view keeps the public string keys in an object. Audit skips each key and masks each value. Debug skips the values entirely, so the mask never runs. The Go field stays `Tokens` in all three views.

## Invalid UTF-8 in object keys

Consider a field tagged `lens:"map[show]show"` with the following input.

```go
map[string]int{"a\xfe": 1, "a\xff": 2, "a�": 3, "[REDACTED]#1": 4}
```

Both malformed keys would decode as `a�` in JSON. Lens keeps the valid keys, skips the occupied name `[REDACTED]#1` and assigns unique names in byte order.

```json
{"[REDACTED]#1":4,"[REDACTED]#2":1,"[REDACTED]#3":2,"a�":3}
```

The prefix follows the package's `redaction` setting. A valid key is still visible in full, so use `show` only for public labels.

## Project only addresses or only emails

```go
type ContactIndex struct {
    ByEmail map[string]Address `lens-all:"map[-]show,name=addresses" lens-audit:"map[mask=email]-,name=recipients" lens-debug:"-"`
}
```

Suppose `alice@example.com` maps to an [address](../internal/fixtures/nested.go) in Berlin, Germany.

| View | JSON output | What Lens visits |
|---|---|---|
| Default | `{"addresses":[{"country":"DE"}]}` | Only the address, using its default projection. |
| Audit | `{"recipients":["a***@example.com"]}` | Only the email key. No address fields are visited. |
| Debug | `{}` | Neither side. The whole field is omitted. |

The audit rule replaces the shared rule, including `name=`. A `-` on one side skips that side for the selected rule. To omit the entire field, use `-` on its own. Lens rejects `map[-]-` during generation.

## Mask both sides

```go
ByEmail map[string]string `json:"by_email" lens-all:"map[mask=email]mask=0,4" lens-debug:"len,name=account_count"`
```

For `AccountDirectory.ByEmail`, take `alice@example.com` with account `AC-001234` and `bob@example.com` with account `AC-005678`. Transforming the key gives a list of pairs in the default and audit views.

```json
{
  "by_email": [
    {"key":"a***@example.com","value":"***1234"},
    {"key":"b***@example.com","value":"***5678"}
  ]
}
```

Debug returns `{"account_count":2}` without applying either mask.

The [collections example](collections/main.go) also shows what happens when two keys become the same masked email. Lens keeps both pairs. The example sorts the pairs by their masked values for repeatable output.

## Values that are already lists

```go
ByRegion map[string][]Address `json:"by_region" lens-all:"map[show]show"`
```

The public region `eu` has two addresses, one in Berlin and one in Paris. The default projection keeps the region as an object key and projects each address in the list.

```json
{"by_region":{"eu":[{"country":"DE"},{"country":"FR"}]}}
```

In audit, the first address becomes `{"country":"DE","city":"Berlin"}`. The street is always excluded.

## Numeric keys and per-key counts

```go
ByID map[int][]Address `json:"by_id" lens-all:"map[show]len"`
```

ID `42` has two addresses and ID `73` has none. The pairs keep both keys numeric.

```json
{"by_id":[{"key":42,"value":2},{"key":73,"value":0}]}
```

A field-level `lens:"len"` would return the single integer `2`, the total number of IDs.

## Independent chains

```go
ByAccount map[string]string `json:"by_account" lens:"map[@trim|@maskAccount=2]@trim|mask=0,4,omitempty" lens-audit:"-" lens-debug:"-"`
```

| Side | Input | After `@trim` | Final result |
|---|---|---|---|
| Key | `" AC-12345678 "` | `"AC-12345678"` | `"AC-***78"` |
| Value | `" tok-987654 "` | `"tok-987654"` | `"***7654"` |

The [application mask](../internal/fixtures/rules.go) receives only the trimmed key and the argument `2`. The suffix mask receives the trimmed value.

```json
{"by_account":[{"key":"AC-***78","value":"***7654"}]}
```

Here, `omitempty` skips both chains and omits the field for a nil or empty source map. Without that option, a nil map projects to `null`. An initialized empty map produces `{}` for an object or `[]` for pairs, keys alone or values alone.
