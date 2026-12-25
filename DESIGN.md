# Lens — public API and struct tags

Run `lensgen` to build a [projection plan](#typed-projection-plans) and emit Go code for every selected root and view. Use `lensgen -validate` for read-only validation and `lensgen -check` to verify the generated file. See the [quick start](README.md#quick-start).

## Decisions for v1

- Projections are independent. A projection-specific rule replaces the entire shared rule, including its chain, arguments and options. The sole exception is `lens-all:"-"`, which forbids inclusion in every view.
- Configuration uses an optional JSON file, `lens.json`. Strict mode is disabled by default. When enabled, it requires an explicit decision for every field in every generated view. Missing coverage is a generation error.
- [Select roots](#selecting-root-types) by combining explicit names with `//lens:generate` directives. Generate each root once. The `-type` flag replaces only the configured names.
- Run [`lensgen -check`](#discovery-and-precedence) to validate the same selection and check generated files for freshness without writing them.
- Generate [projection methods](#generated-api) on `*T` by default. Set `"api": "functions"` in `lens.json` to generate standalone functions taking `*T`. Both styles return the same detached, typed views by value.
- A [nil root](#nil-roots) returns a view with `IsNil() == true` and encodes as `null`. Reuse a spare [presence bit](#presence-bitsets) when available.
- Allow [empty root projections](#empty-root-projections). A non-nil root with no selected fields produces `{}`. A selected nested type still needs projected fields in the active view.
- [Redact failures per element](#runtime-failures) and continue projecting the rest. Generate [`JSON()` and `Slog()`](#output-consumers) by default. Enable `Zap()` explicitly.
- Use a [hybrid runtime](#runtime-dependencies). Generate direct Go code for simple operations and import the standard-library-only Lens runtime when a projection needs shared helpers or types.
- Check [`omitempty` on the source value](#omission-before-transformation) before running any transformation. Keep optional scalar results as ordinary Go fields. Build [private presence bitsets](#presence-bitsets) in local variables and write each word to the view once. [`Has<Field>()` accessors](#presence-accessors) and all three output consumers use the same bits.
- `present` checks pointers, slices and maps for non-nil values and plain scalars for nonzero values.
- `len` counts Unicode code points in strings.
- `name=` changes the output key only. Generated views retain the source Go field names.
- Use the same actions at every depth. `show` projects [nested structs](#nested-views) in the parent's view. Fail generation if a selected child has no projected fields in that view.
- Resolve [custom functions](#function-contract) in the annotated struct's package. Require a `string` or `(string, error)` result.
- For [dynamic types](#dynamic-types), discover local projections automatically in normal mode. Strict mode requires an explicit list of allowed concrete types for each field that projects interface values.
- Require an explicit [`[]` prefix](#slices-and-arrays) for each slice or array level at which a rule targets individual elements.
- Convert [byte slices and arrays](#byte-slices-and-arrays) explicitly with `text`, `hex` or `base64` before applying a string mask. A full `mask` can hide the entire buffer directly.
- Project maps with [`map[key rule]value rule`](#map-keys). Keep explicitly shown string keys in an object. Use key/value pairs for other keys. A `-` on either side produces a list of the other side.
- Embedded structs default to nested output. Generator configuration can switch to inline output.
- Reject [recursive projection paths](#rejecting-recursive-projections), including cycles through explicitly listed dynamic types. Skip automatic candidates that would introduce a cycle in normal mode.

## Project foundation

Lens targets Go 1.24 or newer and uses the [Apache License 2.0](LICENSE). Build the generator with the target package's Go toolchain. A standalone binary can reject a module requiring a newer language version than the compiler that built it. The module path is `github.com/AlekseyKanaev/lens` and the root package is `lens`. Generated code can import its standard-library-only runtime for shared helpers and [map entries](entry.go). Keep tooling dependencies inside the generator.

| Component | Responsibility |
|---|---|
| [`cmd/lensgen`](cmd/lensgen/main.go) | Parse CLI flags, select a command and report diagnostics. |
| [`internal/config`](internal/config/config.go) | Discover and decode JSON, apply explicit overrides and validate settings. |
| [`internal/parser`](internal/parser/rule.go) | Decode struct tags into rule trees. Keep syntax independent of the source field's Go type. |
| [`internal/loader`](internal/loader/loader.go) | Load the current build with `go/packages`, collect directives and resolve named roots in one Go type universe. |
| [`internal/analyzer`](internal/analyzer/check.go) | Validate the input and result types of each step, resolve local functions and check literal arguments using target sizes. |
| [`internal/resolver`](internal/resolver/resolve.go) | Build typed views, resolve selected children, check cycles and validate generated names and output keys. |
| [`internal/projection`](internal/projection/plan.go) | Describe the checked views, field shapes and entry points shared by resolution and generation. |
| [`internal/generator`](internal/generator/generate.go) | Emit view types, projection calls, field transformations and output methods. Format with `go/format`. |
| [`internal/output`](internal/output/output.go) | Protect existing files, check freshness and publish complete output in one filesystem operation. |
| [`lens`](mask.go) | Provide Unicode masks, email masking and typed map pairs. |

The [configured example](examples/config/zz_lens.gen.go) doubles as a golden file. Tests regenerate it in memory and compile additional fixtures for data handling, JSON, logging and presence bits. After changing generation, run `go generate ./examples/...` and `(cd examples/zap && go generate .)` from the project root. The [runnable examples](examples/README.md) test the generated output. The [resolver fixtures](internal/fixtures/README.md) preserve additional models and handwritten previews.

### Typed projection plans

The loader uses the current build's non-test files, target sizes and source positions. It reads dependency source with `packages.LoadAllSyntax` to support the project's Go 1.24 minimum and newer toolchains with different export formats. This costs more work on large dependency trees. It hides the configured Lens file while resolving the inputs, so obsolete declarations cannot conflict with their replacements. If a local type error may be caused by a missing generated API, the CLI checks the package again with fresh output in memory. Unresolved errors stop generation.

The [plan](internal/projection/plan.go) contains one view per reachable source type and projection. Public roots have method or function names. Nested objects refer to their resolved views, so siblings can share a child. Each field records its source declaration, output key, optional bit index and projected shape. A shape captures the scalar type and checked steps or the projected children of a pointer, sequence, map or dynamic switch. Failed analysis returns diagnostics without a partial plan.

The resolver owns configuration and build selection. The generator receives the plan and treats it as read-only. It can emit source without loading packages or reading configuration. A checked custom step carries its resolved Go function, input parameter type and typed arguments. This keeps variadic binding in the analyzer.

Register all roots before following selected branches. Validate explicit dynamic cases as part of the static graph. In normal mode, consider automatic cases only after the static views are known. Check projected Go identifiers separately from output names, including keys contributed by inline embedded structs.

Roots currently require a local named struct declaration. An uninstantiated generic root needs concrete type arguments and cannot be selected by name. Nested fields can use local anonymous structs, aliases and concrete generic instances. Anonymous and instantiated child view names derive from their first selected field path. Direct projection of external structs remains deferred. Built-in time conversions and application formatters can consume imported types.

### Where to make changes

| Change | Implementation and checks |
|---|---|
| Add a tag action | Define its syntax in [parser](internal/parser/parse.go), type and failure rules in [analyzer](internal/analyzer/check.go), and emitted expression in [transform.go](internal/generator/transform.go). Cover a successful transformation and any failure case in a [compiled fixture](internal/generator/testdata/runtime/behavior_test.go). |
| Change which fields or dynamic types may appear | Resolve the decision once in [resolver](internal/resolver/resolve.go) or [dynamic.go](internal/resolver/dynamic.go). Exercise both ordinary and strict configurations. |
| Change optional fields or nil roots | Keep the layout in [view.go](internal/generator/view.go). Verify zero, full and partially filled presence words with the [boundary tests](internal/generator/presence_test.go). |
| Change JSON or logging | Use the shared [field traversal](internal/generator/serialize.go) for field names and omission. Keep value conversions in [wire.go](internal/generator/wire.go). Test both standard handlers and JSON with the [wire fixture](internal/generator/testdata/wire/behavior_test.go). |
| Add an output consumer | Register it in [config](internal/config/json.go), reserve its method names in [the resolver](internal/resolver/names.go) and emit its adapter in [consumers.go](internal/generator/consumers.go). Test against the same projected values as JSON. |

Keep the runtime dependent only on the standard library. The generator and resolver share concrete Go data structures. Add a new interface when a caller needs interchangeable implementations. For a refactor that preserves behavior, run `go test ./...` and check the configured example with `lensgen -check` before regenerating anything.

## Independent projections

`lens` selects fields for the default projection. Each `lens-<name>` selects fields for a named projection. Named projections never inherit from `lens` or from one another.

For each field, resolve the rule in this order.

1. Use the tag for the requested projection if present. A value of `-` omits the field without running any steps.
2. Otherwise, use `lens-all` if present.
3. Otherwise, omit the field in normal mode. In strict mode, report the missing rule and stop generation.

**Shared rules apply to the default projection and every current and future named projection.** Reserve `all` for sharing. It has no separate method, function or view type.

Named views start with a lowercase ASCII letter and contain lowercase letters, digits and single underscores between nonempty words. Capitalize the first letter of each word and remove underscores for Go names. For example, `lens-security_audit` selects `LensSecurityAudit()`. Reject duplicate names, undeclared views and collisions after conversion, including `audit2` and `audit_2`.

**Absolute exclusion wins in both modes.** Combining `lens-all:"-"` with any inclusion rule is a generation error. A view-specific `-` excludes the field only from that view.

### How overrides and chains interact

Select one rule before evaluating any functions. Every selected chain starts with the original field value.

```go
Account string `lens-all:"@maskAccount=2" lens-audit:"@maskAccount=4" lens-debug:"-"`
```

| Projection | Selected call | Result for `AC-12345678` |
|---|---|---|
| Default | `maskAccount(value, 2)` | `AC-***78` |
| Audit | `maskAccount(value, 4)` | `AC-***5678` |
| Debug | No call | Field absent |

Concatenating the rules would pass an already masked account to the audit function. It could never recover the extra two digits. Full replacement also means that an override containing only `@uppercase` would drop a shared mask. Repeat any protection that must still apply in the override.

For example, to normalize names in both views and change only the mask, spell out both chains.

```go
Name string `lens-all:"@trim|@uppercase|mask=2" lens-audit:"@trim|@uppercase|mask=3"`
```

## Generated API

The `api` setting selects one public API for the package. Omit it or set `"api": "methods"` for methods on each selected root type. Set `"api": "functions"` for standalone functions in the same package. Reject any other value during generation.

**Decision for v1.** Generate projection methods with pointer receivers, such as `func (u *User) Lens() UserView`. In function mode, generate `func LensUser(u *User) UserView`. Use the same pointer input for named projections. This avoids copying the entire source struct. Return a detached view by value. Its JSON and logging methods must work when the caller passes that value directly.

The examples below use an addressable variable `user` of type `User`. Go takes its address for a method call. Pass `&user` explicitly in function mode. With an existing `*User`, pass the pointer directly in either mode.

| Projection tag | Methods (default) | Functions | Result type |
|---|---|---|---|
| `lens` | `user.Lens()` | `LensUser(&user)` | `UserView` |
| `lens-audit` | `user.LensAudit()` | `LensUserAudit(&user)` | `UserAuditView` |
| `lens-debug` | `user.LensDebug()` | `LensUserDebug(&user)` | `UserDebugView` |

For example, the following `lens.json` selects `User` and generates the three functions above.

```json
{
  "types": ["User"],
  "views": ["audit", "debug"],
  "api": "functions"
}
```

In method mode, Lens adds methods to the existing Go type through a generated file in its package. Function mode leaves the type's method set unchanged. From another package, the function call looks like `accounts.LensUserAudit(&user)`. Both modes leave the source files untouched and use the same fields, transformations, output names and strict checks.

Only [selected roots](#selecting-root-types) get public projection methods or functions. A nested type reached solely through a parent can use a private helper. Report name conflicts during generation, including an existing `User.Lens` field or method in method mode or a package-level `LensUser` in function mode. Switching `api` requires regeneration and updating callers.

### Empty root projections

**Decision for v1.** Generate every requested view of a selected root, even when no fields are selected for that projection. For example, with just the default and audit views enabled, this root has an empty default view and an audit view containing `ID`.

```go
//lens:generate
type Event struct {
    ID int64 `json:"id" lens:"-" lens-audit:"show"`
}
```

For `event := Event{ID: 42}`, `event.Lens()` returns an `EventView` that encodes as `{}`. The audit result encodes as `{"id":42}`. Preserve the empty object as an attribute in `slog.JSONHandler`. For example, return `slog.AnyValue(struct{}{})` for an empty root because the handler drops empty groups.

Apply [strict coverage](#strict-mode) before allowing an empty result. Missing decisions still fail strict generation. Selecting no roots still triggers the [root selection error](#discovery-and-precedence). A [nested traversal](#nested-views) into a type with no projected fields still fails, even when that type is also a root.

### Nil roots

**Decision for v1.** A nil `*T` is a valid input. Return the usual typed view by value with a private [nil marker](#presence-bitsets) set. Check the pointer before reading fields or invoking any rule, including masks, formatters and nested projectors. All field presence bits stay clear. Apply this policy to the default and named projections in both API modes.

Generate `IsNil() bool` on each root view. It reads only the marker. Every `Has<Field>()` returns `false` for a nil root. The zero value of a view has a clear marker, so `UserView{}.IsNil()` is false. Reject a conflicting generated view member named `IsNil` at generation time.

```go
var event *Event
v := event.Lens() // EventView, with v.IsNil() == true
data, err := v.JSON() // "null" on success
slog.Info("received", v.Slog()) // JSON handler includes "event":null
```

Check the marker before emitting any fields. `MarshalJSON` returns the JSON literal `null`. When enabled, `LogValue` returns `slog.AnyValue(nil)`. The marker itself never appears in the output. For the [Event example](#empty-root-projections), the following cases remain distinct.

| Root and projection | `IsNil()` | JSON and JSON log attribute |
|---|---|---|
| Nil `*Event` in either projection | `true` | `null` |
| Non-nil `&Event{}` in the empty default projection | `false` | `{}` |
| Non-nil `&Event{}` in the audit projection | `false` | `{"id":0}` |

The existing [nested pointer rules](#type-coverage) still apply when a root type also occurs as a child. A nil child pointer emits `null` or is omitted by `omitempty`. A projected non-nil child has a clear nil marker.

### Output consumers

A projection decides what can be disclosed. A consumer decides how to send that view to a destination. Both API styles return one detached view. Each formatter runs during projection, so reusing the view for several outputs never reruns a rule.

```go
view := user.Lens()
data, err := view.JSON()
if err != nil {
    return err
}
slog.Info("request", view.Slog())
logger.Info("request", view.Zap()) // with the Zap consumer enabled
```

| Consumer | Generated method | Result | Default |
|---|---|---|---|
| `json` | `view.JSON()` | `([]byte, error)` | On |
| `slog` | `view.Slog()` or `view.Slog("sender")` | `slog.Attr` | On |
| `zap` | `view.Zap()` or `view.Zap("sender")` | `zap.Field` | Off |

The default log key comes from the source type. Lowercase the initial capital or initialism, as in `User` → `user` and `HTTPResponse` → `httpResponse`. All projections of the same type share the key. An anonymous child uses its generated name without the final `View`. Supply a key when logging two views of the same type together. The first supplied key wins. This changes only the outer log key. Field names still follow the tag rules.

```go
slog.Info("transfer", sender.Lens().Slog("from"), recipient.Lens().Slog("to"))
```

Every view implements `json.Marshaler` so standard JSON encoders also respect nested names, omissions, redactions and nil roots. `JSON()` calls the generated `MarshalJSON()` directly. Its error describes an encoding failure. A [failed transformation](#runtime-failures) has already been redacted by the time encoding begins.

The [`consumers` setting](#settings-and-flags) replaces the default list. Use `["json"]` for JSON alone, `["json", "slog", "zap"]` for all three or `[]` for a typed view with only the intrinsic JSON encoding. Disabling `json` removes the `JSON()` shortcut. Disabling `slog` removes both `Slog()` and `LogValue()`. Reject unknown or duplicate consumers and collisions between selected view fields and generated methods.

### Structured logging

By default, generate `LogValue() slog.Value` on detached view types in both API modes. Handle [nil roots](#nil-roots) and [empty root projections](#empty-root-projections) before building a group. Expose projected attributes as a group, following the same output names, omission decisions and embedded layout as JSON. Keep numbers and booleans typed. `Slog()` wraps the view with `slog.Any` so the handler can resolve `LogValue()` only when needed. Never attach logging or serialization hooks to the source type.

Direct child views remain structured groups. For collections of views, dynamic elements, complex values and lists of map entries, the generated wrapper implements both `MarshalText` and `MarshalJSON`. The standard text handler prints the projected JSON as text. The JSON handler keeps arrays and objects structured. Both preserve nested omissions and names without exposing Go field dumps, private presence bits or pointer addresses. [Compiled handler tests](internal/generator/testdata/wire/behavior_test.go) cover both paths.

Flat views with at least 16 optional fields size the attribute slice from the number of required fields plus the set presence bits. The nil-root check runs first. Inline fields can expand into several keys, so those views use an upper bound. JSON can use a method-free copy of a simple view when the generated struct tags describe its entire output. Views with conditional fields, flattening, special keys or value conversions use a shared field writer.

Pass the attribute directly to `slog.Info("payment", payment.Lens().Slog())`. Existing calls such as `slog.Info("payment", "event", payment.Lens())` also work. Lens never logs failures internally. See the [logging example](examples/README.md#errors-and-logging).

For Zap, add `go.uber.org/zap` to the consuming module before generating the adapter. `Zap()` uses `zap.Reflect` on the detached view. Zap's default JSON encoder honors the generated `MarshalJSON`, including for nil roots and nested values. If you replace Zap's reflected encoder, verify it honors that contract. The [Zap example](examples/zap/main.go) lives in its own Go module so the Lens generator, runtime and default examples have no Zap dependency.

## Runtime dependencies

**Decision for v1.** Both API styles use the same hybrid approach. The generator decides which imports each generated file needs. No configuration switch is required.

| Responsibility | Where it runs |
|---|---|
| Parse tags and configuration, validate types, resolve projections and custom functions | In `lensgen` during generation. Keep its tooling dependencies separate from the runtime. |
| Select fields, check `omitempty`, count elements, check presence and traverse known types | In generated Go code using direct expressions, loops and standard library calls. |
| Apply an application-defined `@function` | Call the resolved Go function directly from generated code. |
| Reuse built-in masks or `lens.Entry[K, V]` | Import the Lens runtime only in generated files that use them. The runtime depends solely on the Go standard library. |

For example, this projection needs no Lens runtime import. It has no optional fields, so it uses a private boolean for the nil marker.

```go
func (u *User) Lens() UserView {
    if u == nil {
        return UserView{nilRoot: true}
    }
    return UserView{
        ID:     u.ID,
        Avatar: len(u.Avatar),
        Tags:   u.Tags != nil,
    }
}
```

Adding `Email string` with `lens:"mask=email"` adds a call to [`lens.MaskEmail`](mask.go) and the corresponding import. A compatible fix in a shared helper reaches callers when they update the dependency and rebuild. Changes to tags or generation logic require regeneration.

Generated projections never parse tags at runtime or consult a global function registry. Projection of statically known types requires no reflection. Output libraries may use reflection for encoding. Use generated Go type switches for [dynamic types](#dynamic-types), with the same redaction rules in both API styles.

## Generator configuration

Lens uses JSON for configuration. A package can use `//lens:generate` and the built-in defaults without a configuration file. The [example configuration](examples/config/lens.json) selects `User` by name and enables strict mode for the [accounts package](examples/config/user.go). It lists the default consumers explicitly.

```json
{
  "version": 1,
  "types": ["User"],
  "views": ["audit", "debug"],
  "strict": true,
  "consumers": ["json", "slog"],
  "embedded": "nested",
  "output": "zz_lens.gen.go"
}
```

### Settings and flags

Run `lensgen` in one Go package. All modes read configuration, type-check selected rules and resolve the reachable views, including inline keys and dynamic cases. Generation never runs application formatters. The read-only modes `-validate` and `-check` are mutually exclusive.

| File key | CLI flag | Default | Meaning |
|---|---|---|---|
| `version` | File only | `1` | Configuration schema version. Reject unsupported versions. |
| `types` | `-type User,Order` | `[]` | Explicit root names in the target package. Types marked with `//lens:generate` also participate. |
| `views` | `-views audit,debug` | `[]` | Additional named views. Always generate the default view. |
| `api` | File only | `"methods"` | Select [methods or standalone functions](#generated-api) with `"methods"` or `"functions"`. |
| `strict` | `-strict`, `-strict=false` | `false` | Require complete field coverage per view. |
| `dynamic` | File only | `{}` | Map each [dynamic field](#dynamic-types) to its allowed local concrete types. A nonempty map requires strict mode. |
| `consumers` | File only | `["json", "slog"]` | Select [output methods](#output-consumers) from `json`, `slog` and `zap`. |
| `slog` | File only | `true` | Compatibility switch when `consumers` is absent. `false` selects JSON alone. Supplying both settings is an error. |
| `redaction` | File only | `"[REDACTED]"` | Set the [redaction placeholder](#redaction-placeholder) for every generated view in the package. |
| `embedded` | `-embedded inline` | `nested` | Embedded field layout, either `nested` or `inline`. |
| `output` | `-output views.gen.go` | `zz_lens.gen.go` | Generated Go file in the target package. |

Keep `-config PATH`, `-validate` and `-check` as command-line controls. They select a file, run read-only validation and check generated file freshness, respectively. Strict mode checks field coverage independently of the output consumers.

### Redaction placeholder

Set `redaction` in [`lens.json`](examples/logging/lens.json) to change the string Lens emits for an intentional `redact` rule and for [runtime failures](#runtime-failures). Omitting the key keeps `[REDACTED]`. Use a non-blank JSON string. Lens rejects empty or whitespace-only strings, `null` and other JSON types.

```json
{
  "redaction": "[HIDDEN]"
}
```

| Rule and input | Projected result |
|---|---|
| `redact` on any value | `"[HIDDEN]"` |
| `mask` on any value | `"***"` |
| `mask=email` on `"invalid"` | `"[HIDDEN]"` |
| `show` on the string `"[REDACTED]"` | `"[REDACTED]"` |

The generator embeds the placeholder as a quoted Go string literal. It applies to nested views, collection elements and both sides of a map. JSON, slog and Zap use the same placeholder for non-finite numbers. The output alone cannot distinguish a failed rule from intentional redaction or a matching input string.

Choose a public label because it appears in generated source and output. Regenerate after changing it. The standalone `lens.MaskEmail` helper still returns `"[REDACTED]", false` for invalid input. Generated code checks that boolean and supplies the configured placeholder.

### Selecting root types

Place `//lens:generate` directly above each struct that should have its own projections. In a grouped type declaration, a directive above the group selects every type and a directive on an individual type selects that type alone. One package-level `//go:generate lensgen` invocation processes all marked types.

```go
package accounts

//go:generate lensgen

//lens:generate
type User struct {
    ID int64 `lens-all:"show"`
}
```

`//lens:generate` selects the type for Lens. Running `lensgen` directly or using Go's `//go:generate` directive starts the generator. Field tags alone never select a root. Removing a type's last field tag leaves the marked type subject to strict checks.

Alternatively, list type names in `types` or run `lensgen -type User,Order`. Lens follows nested projection dependencies automatically. A child needs its own directive or explicit name only if it should also be a root.

**Decision for v1.** Combine marked types with the effective explicit list and generate each type once. An explicit `-type` replaces only the JSON list. For example, with `User` marked and `Order` in the file, `lensgen` selects both. Running `lensgen -type Invoice` selects `User` and `Invoice`. Use the same selection for generation and `-check`.

### Discovery and precedence

1. Start with the built-in defaults. One invocation targets the current package. [Go runs each generator in its package directory](https://pkg.go.dev/cmd/go#hdr-Generate_Go_files_by_processing_source).
2. If `-config` is set, load exactly that file, resolving relative paths from the working directory. Otherwise look for the closest `lens.json` from the package directory up to and including the nearest directory containing `go.mod`. Outside a module, look only in the package directory. Never merge parent and child files.
3. Override only settings whose CLI flags were explicitly supplied. `-strict=false` can turn off a configured `true`. Omitting the flag preserves the file value. List flags replace the whole list. `-views=` clears the named views, subject to the same tag validation.
4. Resolve [root types](#selecting-root-types) and validate the effective settings before changing files. Fail on an unreadable or malformed file, a missing explicit file, unknown or duplicate keys, invalid types, undeclared view names and invalid tag syntax. A missing automatically discovered file is fine. If no root is selected, report how to add `//lens:generate` or supply type names and leave existing output untouched.

For a module-wide configuration, leave `types` out of the shared file and mark package-local roots with `//lens:generate` or pass their names to `-type`. Use one invocation per output file. Relative output paths belong to the target package even if the configuration file is in a parent directory.

```sh
# With the example lens.json in the current package
lensgen
lensgen -embedded inline
lensgen -config lens.json -strict -check
```

The second command changes only the layout. The third checks freshness with strict mode enabled.

**Freshness check.** Run `lensgen -check` in CI with the same configuration and selection flags used for generation. Both generation and `-check` type-check the fresh output in memory alongside the application before accepting it. The output filename must be active in the current build. An invalid package, missing output or stale output fails the check. Neither read-only mode writes files. Generation leaves existing output untouched on validation failure. Use `-validate` to check the plan and generated identifiers without requiring an existing file. If callers need the generated API to resolve, validation also checks the fresh output with the package.

**Generated file ownership.** Default to `zz_lens.gen.go` in the target package. A configurable output must be a regular Go source filename in that directory. Reject symlinks, subdirectories, ignored names and test files. Never overwrite handwritten files or another tool's output. Before replacing an existing file, verify the exact Lens header `// Code generated by lensgen. DO NOT EDIT.`. Sort imports and declarations consistently, keep field order stable, omit timestamps and machine-specific paths, and format the result before comparing or writing it. Commit generated code alongside its source. Diagnostics must also have deterministic ordering.

### Build and name checks

Lens emits one file for the selected package. A field marked for disclosure in one build may be excluded in a different build with an identical Go type. The [loader](internal/loader/constraints.go) and [resolver](internal/resolver/constraints.go) reject projected model declarations in files with `//go:build`, legacy `// +build`, implicit OS or architecture suffixes, or cgo constraints. This applies to selected roots, projected children, their local type definitions and aliases, and configured dynamic cases. Check the input type of a transformation even when it consumes the entire value. For example, `len` on a string counts Unicode code points and `len` on a byte slice counts bytes. Unrelated declarations and fields excluded from traversal can stay in conditional files.

A local type definition such as `type Entry other.Entry` inherits field tags from `other`. Lens cannot verify that those tags agree across builds of the imported package. Reject inherited external fields on roots, nested views and dynamic cases before reading their tags. Declare a local struct with its own rules or use a formatter for an imported value.

Place the shared models in unconditional files. Run generation checks for each supported target and build-tag combination. Lens analyzes the active package on each invocation. It does not inspect every possible configuration or verify the behavior of custom formatters.

Generated package identifiers must coexist with imports in every active source file. Private helper names can acquire a suffix to avoid a collision. Public name conflicts fail validation. A package declaration that shadows a predeclared name required by the emitted code also fails validation, even if the package would compile. For example, a local `recover` would change the panic guard. An explicit `@function` may use a predeclared name if the generated code has no other use for that name. Invalid UTF-8 in JSON names is rejected before checking for duplicate output keys.

### Strict mode

Strict mode is off by default. Enable it with `"strict": true` in `lens.json` or the `-strict` flag. Normal mode omits uncovered fields. Malformed rules and conflicting absolute exclusions remain errors in both modes.

Check each field against each projection in which its declaring struct is reached. A field is covered by the matching `lens` or `lens-<name>` tag, or by `lens-all`. Explicit omission counts as a decision. A JSON tag, an empty Lens tag, or a tag for a different projection cannot satisfy a missing rule.

| Field tags with default, audit and debug enabled | Strict result |
|---|---|
| `lens-all:"show"` | Covered in all views, including future ones. |
| `lens-all:"-"` | Always excluded. |
| `lens-all:"-" lens-debug:"show"` | Error in both modes. An absolute exclusion cannot be overridden. |
| `lens-debug:"show"` | Missing default and audit decisions. |
| `lens:"-" lens-audit:"-" lens-debug:"show"` | Covered. Visible only in debug. |
| `json:"trace_id"` | Missing all three decisions. |

For example, a field tagged only with `lens-debug:"show"` would produce this diagnostic.

```text
user.go:8: User.TraceID: missing Lens rules for default (lens) and audit (lens-audit)
  To keep this field debug-only, add lens:"-" lens-audit:"-".
```

Report all missing decisions in one run, grouped by field. Adding a projection requires reviewing every field without a shared rule in each newly reached type. Strict validation runs even when a missing rule would leave the generated bytes unchanged.

**Decision for v1.** Check all declared fields of selected source structs, including embedded and private fields. Skip the blank identifier `_`. Private fields cannot be exposed. In strict mode, explicitly exclude them in each view or use `lens-all:"-"`. Check embedded fields before applying the output layout. Descend only when the effective rule traverses a child. For example, `User.Profile` in the [strict example](examples/config/user.go) excludes debug, so `Profile.Region` needs only default and audit rules. A `len`, `present` or `-` does not traverse the child. Runtime `omitempty` cannot excuse missing tags.

An interface field still needs a decision in every generated view. If a selected rule traverses an interface, strict mode also requires a [dynamic type list](#dynamic-types). A list alone never selects a field.

## What should a caller get?

Each generated method or function returns a separate Go value containing only the selected, transformed data. A caller can pass it to a logger, serialize it, or inspect its fields directly.

```go
//go:generate lensgen -views audit,debug

//lens:generate
type User struct {
    ID        int64         `json:"id" lens-all:"show"`
    Email     string        `json:"email" lens-all:"mask=email" lens-audit:"show" lens-debug:"-"`
    Password  string        `lens-all:"-"`
    Token     string        `json:"token" lens:"redact"`
    CreatedAt time.Time     `json:"created_at" lens:"format=rfc3339"`
    Latency   time.Duration `lens:"format=ms,name=latency_ms"`
    Avatar    []byte        `lens:"len,name=avatar_bytes"`
    Team      Team          `json:"team" lens-all:"show"`
    TraceID   string        `json:"trace_id" lens-debug:"show"`
    Notes     string        `json:"notes"`
}

type Team struct {
    ID         int64  `json:"id" lens-all:"show"`
    CostCenter string `json:"cost_center" lens-audit:"show"`
    Secret     string
}
```

```go
v := user.Lens() // UserView
slog.Info("user created", v.Slog())
slog.Debug("processing user", user.LensDebug().Slog())
data, err := v.JSON()
```

With `"api": "functions"`, callers in the same package use the generated functions.

```go
v := LensUser(&user) // UserView
slog.Info("user created", v.Slog())
slog.Debug("processing user", LensUserDebug(&user).Slog())
data, err := v.JSON()
```

The example above uses normal mode. Strict mode would also require decisions for fields such as `User.Notes` and `Team.Secret`, and explicit exclusions for fields that appear in only one projection.

### Default view

```json
{
  "id": 42,
  "email": "a***@example.com",
  "token": "[REDACTED]",
  "created_at": "2026-12-24T10:30:00Z",
  "latency_ms": 153,
  "avatar_bytes": 4096,
  "team": { "id": 7 }
}
```

`UserView` keeps the source Go field names. For example, `v.Avatar` holds an integer byte count and `v.Team` is a `TeamView`. The output keys above apply to JSON and structured log attributes. Ordinary Go formatting may display Go field names.

### Audit view

The audit rule explicitly allows the full email address. Default-only fields such as `Token` and `Avatar` stay out.

```json
{
  "id": 42,
  "email": "alice@example.com",
  "team": { "id": 7, "cost_center": "A12" }
}
```

### Debug view

`lens-debug:"-"` suppresses the shared email rule. Only this view includes the trace ID.

```json
{
  "id": 42,
  "team": { "id": 7 },
  "trace_id": "req-123"
}
```

## Nested views

**Decision for v1.** Use `show` for both scalar and nested fields. A parent always projects the child in the same view. A shared `lens-all:"show"` carries the caller's projection into the child. Never substitute the child's default view or raw value.

If a selected child has no projected fields in that view, fail generation and report the field path and projection, for example `Order.Shipping: Address has no audit fields`. This check applies even with `omitempty`. At runtime, check the parent's omission rule before visiting the child.

The [order example](internal/fixtures/nested.go) illustrates three ways to handle a branch.

```go
Shipping *Address `lens-all:"show,name=ship_to,omitempty" lens-debug:"-"`
Items    []Item   `lens:"len,name=item_count" lens-audit:"show,name=items"`
```

| Projection | Go field `Shipping` | Go field `Items` |
|---|---|---|
| Default | `*AddressView` under `ship_to` | `int` under `item_count` |
| Audit | `*AddressAuditView` under `ship_to` | `[]ItemAuditView` under `items` |
| Debug | Absent | Absent |

The parent controls whether a branch is visited. Each child controls its own output. A count or presence check never projects a child. The [example outputs](examples/README.md#nested-views) show how the JSON keys vary while selected Go fields keep their names.

### Type coverage

The goal is to support fields of any Go type, including concrete types reached through `any`. A rule must make sense for its input. For example, `len` applies to a slice, while applying it to an integer is a configuration error. Every field supports omission and constant redaction. The table describes `show` for each input type.

| Input | Projected representation |
|---|---|
| Strings, booleans, integers and floats | Copy the scalar into a plain output type. |
| Complex numbers | Project the components as `Real` and `Imag` fields with `real` and `imag` output keys. |
| Named, anonymous or instantiated generic struct | Apply the selected rules to the fields. The output contains only projected data. |
| Pointer | Project the pointed-to value and retain no pointer into the source. |
| Slice or array | Project each element, preserving order, length and nil elements. Use [`[]`](#slices-and-arrays) to specify an element rule. See [byte slices and arrays](#byte-slices-and-arrays) for binary data. |
| Map | Require explicit [key and value rules](#map-keys) to project entries. |
| Interface, including `any` | Match against the [generated type switch](#dynamic-types) for the active view. |
| Values with no plain representation, including functions, channels and unsafe pointers | Emit a redaction marker by default. Allow an explicit custom function for a meaningful summary. Never invoke a function value, read from a channel or print an address. |

With `show`, nil pointers, maps, slices and interfaces yield `null` unless omitted. An initialized empty slice normally yields `[]`. Go's JSON encoder represents a non-nil `[]byte` as a Base64 string. When a non-nil child's selected fields all disappear at runtime, its output is `{}`. The parent's input already passed the omission check.

**Non-finite numbers.** Keep the projected Go type numeric. When a projected float or a complex component is `NaN`, `+Inf` or `-Inf`, emit the [redaction placeholder](#redaction-placeholder) for that number in JSON and structured logs. Preserve its neighbors.

### Dynamic types

**Decision for v1.** Resolve the field rule for the active projection first. When `show` reaches an interface, including `any`, generate a Go type switch for that field and view. Both API styles use the same selection rules.

| Mode | Types eligible for the switch |
|---|---|
| Normal (default) | Automatically discover local types with a generated projection for the active view. Include value and pointer forms that implement the declared interface. Skip candidates that would introduce a [cycle](#rejecting-recursive-projections). |
| Strict | Use only the concrete types listed for that field in `lens.json`. Check each type against the declared interface and the active projection at generation time. Reject cycles. |

Lens checks the effective configuration after applying CLI flags. Keeping a nonempty `dynamic` map while passing `-strict=false` is an error. Remove the lists to opt into automatic discovery.

Use the declaring Go type and field name as the configuration key, independent of JSON names and `name=`. The [strict example](internal/fixtures/dynamic.strict.json) permits two forms of `Address` for one field.

```json
{
  "version": 1,
  "types": ["DeliveryBatch", "Address", "PickupPoint"],
  "views": ["audit", "debug"],
  "strict": true,
  "dynamic": {
    "DeliveryBatch.Destination": ["Address", "*Address"]
  }
}
```

In strict mode, list value and pointer forms separately. The same list applies to every view that traverses the field, and each concrete type uses that view's own rules. A missing or empty required list, an unknown field or an incompatible type is a generation error. Exclusion, constant redaction and counting a collection skip its contents and require no type list. An interface reached through a collection uses the declaring field's list.

The [resolver](internal/resolver/dynamic.go) checks the Go method set of each form independently. For example, if only `*Address` implements the field's interface, listing `Address` fails validation. A configured case can introduce a child view without making it a public root. An interface projected in strict mode needs a named declaring struct so its configuration key is unambiguous.

Adding a local projection can expand the normal switch after regeneration. Strict mode keeps the field's list fixed until explicitly edited. In the [side-by-side examples](internal/fixtures/README.md#dynamic-types), both configurations generate a `PickupPoint` view. Only normal mode accepts it as a `DeliveryBatch.Destination`.

- A matching value produces a detached projection for the active view. Never fall back to another view.
- A nil interface or a typed nil pointer accepted by the switch yields `null` when included.
- An unmatched value yields the [redaction placeholder](#redaction-placeholder). Continue processing the other elements.
- Never infer eligibility from a method name or invoke an unknown value's `Lens`, `LogValue`, `MarshalJSON`, `String` or `Error` method.

### Slices and arrays

**Decision for v1.** Use one `[]` per level to apply a rule to individual elements. The same prefix works for slices and fixed-size arrays. Without a prefix, the rule receives the whole collection. For example, `lens:"mask=email"` on `[]string` is a generation error. Write `lens:"[]mask=email"` to mask each string.

| Input type | Tag | Result | Meaning |
|---|---|---|---|
| `[][]string` | `lens:"len"` | `int` | Count the rows. |
| `[][]string` | `lens:"[]len"` | `[]int` | Count the strings in each row. |
| `[][]string` | `lens:"[][]len"` | `[][]int` | Count the Unicode code points in each string. |
| `[2]string` | `lens:"[]@trim\|mask=0,4"` | `[2]string` | Trim each string and mask it separately. |
| `[]*bool` | `lens:"[]present"` | `[]bool` | Report whether each pointer is non-nil. |
| `map[string][]string` | `lens:"map[show][]mask=email"` | `map[string][]string` | Keep each public key and mask the emails under it. |
| `[]map[string]string` | `lens:"[]map[show]mask"` | `[]map[string]string` | Mask the values in every map. |

Each prefix applies the complete following rule or chain to every element. For example, `@summarize` on `[]string` receives the slice once, while `[]@summarize` requires a function that accepts one string. Type-check at the selected depth. Reject a missing element rule, excess prefixes, incompatible actions and `[]-`. Use `-` to omit the field.

An unprefixed `show` keeps its recursive meaning. For example, `show` and `[]show` on `[]Order` both project the orders in the active view. Preserve positions, slice length and fixed array dimensions. A nil slice projects to `null` and an initialized empty slice to `[]` for element projections.

Write `name=` and `omitempty` once at the end. They apply to the outer field. Check the original collection before visiting elements. For example, `[]len,omitempty` on `[]string{"", "Go"}` returns `[0,2]`. See the [examples by projection](internal/fixtures/README.md#slices-and-arrays).

### Byte slices and arrays

**Decision for v1.** Treat a `[]byte` or `[N]byte` as a whole buffer until an explicit `[]` selects individual elements. The same rules apply to `[]uint8` and `[N]uint8`. Use the short built-ins below on their own or as the first step of a chain. All three return a string.

| Action | Behavior | Example |
|---|---|---|
| `text` | Validate the entire input as UTF-8. On invalid input, stop immediately and return the [redaction placeholder](#redaction-placeholder). | `lens:"text\|mask=0,1"` on `[]byte("café")` yields `"***é"`. |
| `hex` | Encode two lowercase hexadecimal digits per byte. | `lens:"hex\|mask=0,4"` keeps four encoded digits. |
| `base64` | Use standard Base64 with padding when required. | `lens:"base64\|mask=2"` keeps two encoded characters at each end. |

Masks count Unicode code points in the resulting string. A following custom step also receives that string, as in `text|@trim|mask=0,4`. Reject direct partial or named masks on raw buffers, such as `mask=0,4` or `mask=email`. Choose a conversion explicitly. The short built-ins take no arguments. Reject `format=text`, `format=hex` and `format=base64`.

- `len` returns the byte count and `present` checks a slice for non-nil. A full `mask` emits `***` and `redact` emits the configured placeholder without decoding any bytes.
- `show` preserves the full contents in a detached copy. Standalone `text`, `hex` and `base64` also disclose the full contents on success. Encoding alone offers no protection.
- On `[]byte{1, 2, 3}`, `show` encodes as `"AQID"` and `[]show` encodes as `[1,2,3]`. For an initialized empty slice the results are `""` and `[]`. A nil slice gives `null` in both cases. On `[][]byte`, use `[]show` for a list of buffers or `[][]show` for a list of numeric arrays.
- Check `omitempty` on the source first. A nonempty invalid UTF-8 sequence still yields the redaction marker under `text,omitempty`.
- On `[][]byte`, `[]len` counts bytes per buffer, `[]mask` fully masks each buffer and `[]text|mask=0,4` masks each decoded string. On `[]byte`, reject `[]mask` because each element is an individual integer.

See the [byte examples and runnable preview](examples/README.md#byte-slices).

### Map keys

Write `map[key rule]value rule`, mirroring Go's `map[K]V`. Apply each rule to its own input from the same entry. A key can contain an email or token even when the value is safe to show.

| Tag | Key rule | Value rule |
|---|---|---|
| `lens:"map[mask=email]mask=0,4"` | Keep the email initial and domain. | Keep the last four characters. |
| `lens:"map[show]mask"` | Show a public label. | Fully mask the string. |
| `lens:"map[mask=2,0]show"` | Keep the first two characters. | Project each value in the active view. |
| `lens:"map[@trim\|@maskAccount=2]@trim\|mask=0,4,omitempty"` | Trim and mask the account. | Trim and keep the last four characters. |
| `lens:"map[show]len"` | Show a public label. | Count each collection separately. |
| `lens:"map[-]show"` | Skip the key. | Project the value in the active view. |
| `lens:"map[-]mask=0,4"` | Skip the key. | Keep the last four characters. |
| `lens:"map[show]-"` | Show a public label. | Skip the value. |
| `lens:"map[mask=email]-"` | Mask the email. | Skip the value. |

Use the ordinary action and chain rules on each side. The closing bracket outside quoted arguments separates the two rules. A nested map can repeat the syntax, as in `map[show]map[mask=email]present`. Write `name=` and `omitempty` once at the end for the whole field. Check omission on the source map before visiting any entries. A view-specific tag replaces both rules and all options together.

**Omitting one side.** A standalone `-` inside the brackets skips the key. A standalone `-` after the brackets skips the value. Run no functions and traverse no children on the skipped side, including during strict coverage checks. Reject `map[-]-` at generation time. Use `lens:"-"` to omit the whole field, `lens:"len"` to count entries, or `lens:"present"` for a non-nil check.

Only `lens-all:"-"` is an absolute exclusion. A shared `lens-all:"map[-]show"` is a complete map rule that a named view can replace, for example with `lens-audit:"map[mask=email]-"`.

#### Map output

Choose the output type from the source type and the effective rule at generation time. In the table, `K` and `V` are the **projected** types.

| Effective rule | Go representation | JSON and structured logs |
|---|---|---|
| Key omitted, as in `map[-]show` | `[]V` | List of projected values. |
| Value omitted, as in `map[show]-` | `[]K` | List of projected keys, even for string keys. |
| Both included, with `show` on a statically known string key | `map[string]V` | Object with the original valid UTF-8 keys. |
| Both included, with a transformed key or any other key type | `[]lens.Entry[K, V]` | List of objects with `key` and `value` fields. |

`lens.Entry[K, V]` denotes a pair of projected values. For example, `map[show]len` on `map[int][]Address` produces pairs of integers. The same rule on `map[string][]Address` produces a string-keyed object of counts. See the [map examples](examples/maps.md).

List order is unspecified. A skipped side contributes no placeholder. A list of `uint8` keys or values remains a JSON array of numbers, even though its Go type is also used for byte buffers. For entry projections, a nil map yields `null` and an initialized empty map yields `{}` for objects or `[]` for any list. With `omitempty`, omit both before applying the entry rules.

**Invalid UTF-8 in object keys.** JSON encoders can turn distinct malformed strings into the same key. During projection, keep every valid key and projected value. Sort malformed keys by their original bytes and replace each with the configured [redaction placeholder](#redaction-placeholder) followed by `#1`, `#2` and so on, skipping names already in use. The original map stays unchanged. All consumers receive the same detached map. [Example](examples/maps.md#invalid-utf-8-in-object-keys).

**Validation.** Require an explicit rule in each position. A `-` counts as a rule. For a known map, reject bare `show` in either mode and suggest `map[show]show` if disclosure of both sides is intended. Type-check each included side independently. Follow the active projection for struct keys and values. If an interface reveals a map at runtime without an explicit entry policy, redact that branch. Never pass an unreviewed key through a source formatting method.

### Embedded fields

The default layout is `nested`. The generator setting is `{"embedded":"nested"}` or `{"embedded":"inline"}`. It affects embedded structs only. A named field such as `Shipping *Address` retains its own output key in both modes. Keep the Go field on the projected type and apply the layout when producing JSON or structured log attributes.

For the [embedded address example](internal/fixtures/nested.go), the same selected fields yield two possible outputs.

| Setting | JSON |
|---|---|
| `nested` (default) | `{"id":42,"Address":{"country":"DE"}}` |
| `inline` | `{"id":42,"country":"DE"}` |

Both layouts require a matching rule on the embedded field. In inline mode, a nil embedded pointer contributes no keys. Reject duplicate output keys after applying projection overrides, names and layout. Report both field paths so the author can rename one of them.

### Rejecting recursive projections

**v1 rejects recursion along a selected traversal path.** For each projection, follow only the fields selected for recursive display, including through pointers and collections. Reaching the same type and projection twice on the current path creates a cycle. A type reused on separate sibling paths is fine.

Cycles through statically selected fields stop generation in both modes. Strict mode also rejects cycles through explicitly listed dynamic types. In normal mode, validate the static paths first, then consider automatically discovered candidates in a stable order by field path and concrete type. Skip any candidate that would introduce a cycle. For example, an `any` field skips its enclosing type and a pointer to that type. A skipped value follows the [unmatched value rule](#dynamic-types) at runtime.

```go
type Employee struct {
    Manager *Employee `lens:"show,omitempty"`
}
```

For this declaration the diagnostic includes `Employee.Manager: recursive projection to EmployeeView in default`. The generator cannot assume a pointer will eventually be nil. This restriction also covers finite trees represented by recursive types. To stop traversal, use `lens:"-"`, `lens:"present,name=has_manager"`, or `len` on an appropriate collection. See [Employee](internal/fixtures/nested.go).

Some cycles are visible only at runtime. For example, an interface can hold a map that contains itself. Detect a repeated reference on the active path and replace that branch with the redaction placeholder. Never serialize the raw value or keep descending. Release the path entry when returning so two references to the same acyclic value remain valid.

## Tag language

Use one action or a chain separated by `|`, followed by field options such as `name=` and `omitempty`. The same syntax applies to `lens`, `lens-all` and `lens-<name>` at every depth. A bare word always names an action, so a typo such as `lens:"emial"` cannot turn into permission to publish the field.

The [parser](internal/parser/parse.go) takes a decoded rule value. The [struct tag reader](internal/parser/tags.go) handles Go string escaping, duplicate Lens keys, undeclared views and absolute exclusions before the loader selects a view. Rule diagnostics use one-based byte positions in the decoded value. Collection nesting is limited to 256 levels to bound parser recursion.

```text
rule       = "-" | expression { "," option }
expression = chain | "[]" expression | "map[" side "]" side
side       = "-" | expression
chain      = step { "|" step }
step       = builtin | "@" identifier [ "=" argument { "," argument } ]
option     = "omitempty" | "name=" outputKey
```

Apply the [chain restrictions](#chaining-transformations) and reject `map[-]-`. Field options belong to the outermost field. A comma before `name=` or `omitempty` starts the options. A second decimal mask count belongs to its mask. Use double-quoted arguments for literal separators, brackets and reserved option words. Output keys must be nonempty and contain no whitespace, control characters, backslashes or rule delimiters.

| Tag | Behavior |
|---|---|
| No matching or shared tag | Omit in normal mode. Report a generation error in [strict mode](#strict-mode). |
| `lens:"-"` | Omit the field from the default projection. |
| `lens:"show"` | Copy a plain scalar or recursively project a composite value subject to the [map rules](#map-keys). |
| `lens:"[]mask=email"` | Apply an email mask to each string in a [slice or array](#slices-and-arrays). |
| `lens:"map[mask=email]mask=0,4"` | Apply an independent rule to each key and each value. |
| `lens:"map[-]show"` | Return only the projected values. |
| `lens:"map[show]-"` | Return only the projected keys. |
| `lens:"redact"` | Emit the [redaction placeholder](#redaction-placeholder). |
| `lens:"mask"` | Fully mask a string or byte buffer as `***`. |
| `lens:"text"` | Decode a [byte buffer](#byte-slices-and-arrays) as validated UTF-8. |
| `lens:"hex"` | Encode a byte buffer as lowercase hexadecimal. |
| `lens:"base64"` | Encode a byte buffer as standard Base64. |
| `lens:"mask=3"` | Show three characters at each end. |
| `lens:"mask=6,4"` | Show the first six and last four characters. |
| `lens:"mask=0,4"` | Show only the last four characters. |
| `lens:"mask=email"` | Reveal the domain and at most one character of the local part. |
| `lens:"format=rfc3339"` | Render a timestamp as a UTC string. |
| `lens:"format=ms"` | Convert a duration to whole milliseconds as an integer. |
| `lens:"len"` | Return an integer length. Count Unicode code points in strings, elements in slices and arrays, and entries in maps. |
| `lens:"present"` | Return a boolean indicating whether the field is set. |
| `lens:"present,omitempty"` | Omit empty inputs before computing the boolean. |
| `lens:"@maskAccount=4"` | Call the application's `maskAccount` function with the field value and `4`. |

### Output names

Resolve output keys in order of precedence from `name=`, an explicit JSON field name, then the Go field name. Only borrow the JSON name. A JSON tag never selects a field. For a field with `json:"-"`, require an explicit `name=` to include it in a view.

```go
type Request struct {
    Payload []byte `json:"payload" lens:"len,name=payload_size"`
}

// Illustrative generated view
type RequestView struct {
    Payload int `json:"payload_size"`
}
```

In Go, the caller reads `v.Payload`. JSON and structured logs use `payload_size`. The original struct and its serialization remain unchanged. Output names can differ across projections while the Go selector remains the same.

## Length and presence

**Decision for v1.** On strings, `len` returns the number of Unicode code points, consistent with the numeric masks. The precomposed string `"café"` gives `4`. Its UTF-8 bytes in a `[]byte` give `5`. Combining marks count separately. No normalization is implied.

The generated view stores an `int` for `len` and a `bool` for `present`. Neither rule copies the field contents. Counting a map reveals only its entry count. Use these rules only when disclosing the length or presence is acceptable.

### What counts as present?

The [metadata example](internal/fixtures/metadata.go) illustrates the v1 rules for `present`. Without `omitempty`, always emit the selected field, including an explicit `false` or `0`.

| Source | `present` | `len` |
|---|---|---|
| Empty string | `false` | `0` |
| `"café"` | `true` | `4` |
| Nil slice or map | `false` | `0` |
| Initialized empty slice or map | `true` | `0` |
| Nil pointer | `false` | Unsupported |
| Pointer to `false`, `0` or `""` | `true` | Unsupported |
| Plain `false` or numeric zero | `false` | Unsupported |

Use a non-nil check for pointers, slices and maps and a nonzero check for plain scalars. A plain Go scalar does not retain whether someone explicitly assigned its zero value. Use a pointer when this distinction matters. In particular, `Consent *bool` with `present` reports whether a choice was recorded. It never indicates which choice was made. Reject unspecified input types at generation time.

### Omission before transformation

Resolve the projection rule first. If it contains `omitempty`, check the original field before executing the first step or visiting any children. When the input is empty, omit the key and skip all work for that field. Otherwise, preserve the result even when it is `0`, `false` or `""`. Omission is never applied a second time to the result.

| Rule and source | Output |
|---|---|
| `mask,omitempty` on `""` | Key absent. The mask never runs. |
| `format=ms,omitempty` on 500 µs | `0` |
| `present,omitempty` on a nil pointer | Key absent |
| `present,omitempty` on a pointer to `false` | `true` |
| `present` on an initialized empty slice | `true` |
| `present,omitempty` on the same slice | Key absent |
| `len,omitempty` on an empty slice | Key absent |

For supported source types, follow the empty-value rules of [Go's JSON encoder](https://pkg.go.dev/encoding/json#Marshal). Empty means false, numeric zero, a nil pointer, or a zero-length string, slice, array or map. A value struct always passes this check. A non-nil pointer passes even when it points to a zero value. Opt into omission explicitly with a Lens tag. Full replacement includes this option.

**Decision for v1.** Use option C from the [optional field comparison](benchmarks/optional/README.md). Optional scalars keep their ordinary Go types. The generated view records the source omission decision in private metadata. Its generated `MarshalJSON` and, when enabled, `LogValue` methods consult that same metadata. Neither method rechecks the projected scalar for emptiness.

For example, a source latency of zero and a latency of 500 µs both give `v.Latency == 0` under `format=ms,omitempty`. The first omits the key. The second emits `"latency_ms":0` in JSON and includes the same integer in structured logs. Reading the scalar alone cannot distinguish the two cases. The pointers in the [handwritten preview](internal/fixtures/metadata_test.go) illustrate the output behavior only.

### Presence accessors

**Decision for v1.** Generate a public `Has<Field>() bool` method on the projected view for each selected field with `omitempty`. This applies to root and nested views in both API modes. Use the Go field name, even if `name=` or a JSON tag changes the output key. Required and excluded fields get no accessor.

```go
// Source field: Latency time.Duration `lens:"format=ms,name=latency_ms,omitempty"`
v := request.Lens()
if v.HasLatency() {
    // A source duration of 500 µs reaches this branch with v.Latency == 0.
    fmt.Println(v.Latency)
}
```

The accessor reads the same [presence bit](#presence-bitsets) as the serializers. It reports whether the source passed the omission check, including when a transformation produces zero or fails and emits a redaction marker. It never reruns a rule. The `present` tag separately projects a boolean value.

Reject identifier collisions during generation. For example, a selected Go field named `HasLatency` conflicts with the accessor for an optional `Latency` on the same view. An output rename cannot resolve a Go identifier conflict.

### Presence bitsets

**Decision for v1.** Use a private, fixed-size bitset with local accumulation. After resolving the rules for a view, assign one bit to each selected field with `omitempty`, in declaration order. Each nested view tracks its own fields. Required fields and excluded fields consume no bits.

Choose the layout separately for each projection. For `n` optional fields, use `(n + 63) / 64` words with integer division. Omit the bitset when `n == 0`, use one `uint64` for a single word, and use a fixed array for multiple words.

For a [root view](#nil-roots), use the first spare bit in the last word as the nil marker. If `n % 64 != 0`, its word index is `n / 64` and its mask is `uint64(1) << (n % 64)`. Otherwise there is no spare bit. Use a private `nilRoot bool` in that case, including when there are no optional fields. Keep the field bitset the same size. Views used only as nested types need no nil marker or `IsNil` method.

| Optional fields | Field presence storage | Root nil marker (zero-based) |
|---:|---|---|
| 0 | None | Separate `bool` |
| 1 | `uint64` | Bit 1 of word 0 |
| 63 | `uint64` | Bit 63 of word 0 |
| 64 | `uint64` | Separate `bool` |
| 65 | `[2]uint64` | Bit 1 of word 1 |
| 127 | `[2]uint64` | Bit 63 of word 1 |
| 128 | `[2]uint64` | Separate `bool` |

For zero-based optional field index `i`, compute the word `i / 64` and mask `uint64(1) << (i % 64)` at generation time. The 64th optional field uses bit 63 of word 0. The 65th uses bit 0 of word 1.

Generate one zero-initialized local variable per word. When the source passes the omission check, set its bit in the local word and apply the rule. A zero result or a [redacted failure](#runtime-failures) keeps the bit set. After projecting the fields, assign each word to the view once. This example assumes a single word with latency as the first optional field.

```go
var bits0 uint64
if src.Latency != 0 {
    bits0 |= 1 << 0
    v.Latency = src.Latency.Milliseconds()
}
// Accumulate the remaining optional fields before storing the word.
v.presence = bits0
```

The generated `HasLatency`, `MarshalJSON` and optional `LogValue` methods test `v.presence & (1 << 0) != 0` for this field. Only the nil input path sets the nil marker. The bit positions are private to the generated view and may change on regeneration. The [presence benchmark](benchmarks/presence/README.md#writing-each-packed-word-once) compares local accumulation with individual booleans and direct bitset updates.

## Compact string masks

The [mask examples](internal/fixtures/masks.go) use zero, one or two counts. Each count measures visible Unicode code points. A single count applies to both ends, so `mask=3` means `mask=3,3`. With two counts, the prefix comes first and the suffix second. A zero hides that end. Use `mask` for full masking.

The hidden portion always becomes `***`. If the visible ends would meet or overlap, return only `***`. For example, `mask=3` applied to `ABCDEF` must hide the entire value. The marker has a fixed length regardless of input length.

Counts are nonnegative decimal integers. After the first count, a second integer belongs to the mask and a keyed option belongs to the field. Both `lens:"mask=3,name=id"` and `lens:"mask=6,4,name=id"` are valid. Reject empty, negative, overflowing or extra counts during generation. Named rules such as `mask=email` remain available.

For `mask=email`, hide at least one Unicode code point of the local part. Emit `a***@example.com` for `alice@example.com` and `***@example.com` for `a@example.com`. Invalid addresses yield the [redaction placeholder](#redaction-placeholder).

The [email helper](mask.go) accepts a conservative subset of bare addresses up to 254 bytes. The local part is 1–64 bytes. Each dot-separated segment begins with a Unicode letter or decimal digit and may continue with those characters or `+`, `-` and `_`. The domain needs at least two ASCII labels of 1–63 bytes, with letters, digits and internal hyphens. The suffix contains at least two letters and no other characters. Whitespace, display names, quoted local parts and other unsupported forms cause redaction. The domain stays visible on success. Use a full mask if it is sensitive.

## Parameterized rules and custom functions

**Decision for v1.** Prefix a custom function with `@`. Masks and formatters use the same syntax. Bare actions such as `mask` and `len` remain reserved for built-ins. An unknown action or function stops generation.

| Tag | Go call |
|---|---|
| `lens:"@normalize"` | `normalize(value)` |
| `lens-all:"@maskAccount=4"` | `maskAccount(value, 4)` |
| `lens:"@formatSize=KiB,2,name=size"` | `formatSize(value, "KiB", 2)` |
| `lens-audit:"@formatDate=\"Jan 2, 2006\",name=date"` | `formatDate(value, "Jan 2, 2006")` |

Lens supplies the field value first. Additional arguments follow `=` in Go declaration order. The optional trailing `name=` changes the output key only. For example, `@normalize,name=label` still passes just the field value.

The same function can take different arguments in each projection. See [AccountEvent](internal/fixtures/projections.go) for a shared two-digit mask, a four-digit audit override and a debug exclusion.

### Function contract

**Decision for v1.** Lens resolves `@function` in the same Go package as the annotated struct, including unexported functions. Each function must return `string` or `(string, error)`. Lens emits a direct call with no registration step. An application can wrap a third-party function in its own package. The [example rules](internal/fixtures/rules.go) have these signatures.

```go
func maskAccount(value string, last int) (string, error)
func formatSize(bytes int64, unit string, precision int) (string, error)
func formatDate(value time.Time, layout string) string
```

The [function checker](internal/analyzer/custom.go) accepts package functions with a concrete signature, including variadic functions. It checks Go assignability for the field or preceding result, then binds each extra literal to its declared parameter type. It checks variadic arguments individually and uses the target architecture's integer widths. Methods, function variables and generic functions are unsupported. A package function with a concrete signature can wrap a generic helper.

Arguments are literal strings, integers or booleans. Use a Go identifier or a signed decimal integer for a bare argument. Quote other strings. Keep the token spelling and whether it was quoted until type analysis resolves the function signature. For example, `KiB` supplies a string and `2` supplies an integer to `formatSize`. Quote strings containing whitespace, commas, pipes or equals signs with escaped double quotes in the Go tag. An argument such as `\"name=value\"` is a literal string. Reject executable expressions and nested calls.

## Chaining transformations

The [runnable prototype](benchmarks/chaining/README.md) evaluates steps from left to right.

```go
Name string `lens:"@trim|@uppercase|mask=2"`
```

| Step | Input | Result |
|---|---|---|
| `@trim` | `"  Ada Lovelace  "` | `"Ada Lovelace"` |
| `@uppercase` | `"Ada Lovelace"` | `"ADA LOVELACE"` |
| `mask=2` | `"ADA LOVELACE"` | `"AD***CE"` |

Only the final result enters the view. Intermediate strings stay local to the field transformation.

- A pipe outside quotes starts the next step. Each step receives the preceding result as its first argument. Its own parameters follow `=`.
- A [byte conversion](#byte-slices-and-arrays) may start a chain. Custom functions can be chained when each returns a string accepted by the next step. A built-in mask, if present, must come last. Keep `show`, `-`, `redact`, `len`, `present` and built-in `format` rules standalone for now.
- Write field options once after the last step. For example, `lens:"@trim|mask=2,name=label,omitempty"` sets the output key and enables omission. Options apply to the entire field. Quote a literal argument named `"omitempty"` to distinguish it from the option.
- Reject empty steps, unknown functions, incompatible types and steps after a built-in mask. For example, `@trim||mask=2` and `mask=2|@uppercase` are invalid.
- On the first error or recoverable panic, stop immediately and return the redaction placeholder. Never pass a failure marker to the next function or fall back to another projection.

The [parser](internal/parser/parse.go) validates the order of steps. The [analyzer](internal/analyzer/custom.go) checks the signatures and binds literal arguments. The [generator](internal/generator/transform.go) emits direct typed calls and guards custom chains at the level where they run, including individual elements inside a loop. The [compiled fixture](internal/generator/testdata/runtime/behavior_test.go) checks that failures stop the chain. The [test interpreter](benchmarks/chaining/chain_prototype_test.go) remains a separate benchmark of the original prototype.

### Validation and failure behavior

At generation time, resolve the function, check its input and result types, and validate argument counts, types and integer bounds. Reject malformed literals, unknown or duplicate options and positional arguments after any field option. Identify the type, field, projection and rule in diagnostics. A custom function checks its own domain constraints, such as a maximum of four visible digits.

Requiring a string result keeps the output type stable when Lens substitutes the redaction placeholder after a failure. Built-ins such as `len` and `format=ms` still produce integers.

Custom functions are trusted application code. Lens can check a signature but cannot prove that a mask hides enough information. A formatter can disclose its entire input. Keep custom functions free of logging and mutation, and test them with malformed and short values.

### Runtime failures

**Decision for v1.** On a transformation error or recoverable panic, discard the result, stop that chain and emit the [redaction placeholder](#redaction-placeholder) for the failed value. A failed override never retries the shared rule. Continue projecting independent values.

| Where the rule runs | Scope of redaction |
|---|---|
| Scalar field, nested field or whole-collection formatter | Only that rule's result. |
| Slice or array element | Only that position. Keep the length, order and successful neighbors. |
| Map key or value | Only the failed side of that entry. Continue projecting the other side and other entries. |

With the default placeholder, if the second call in `[]@maskAccount=2` fails, the result can be `["AC-***78","[REDACTED]","AC-***21"]`. Never emit the original error text, panic payload or failed input. Validation errors such as a missing function still stop generation.

## Safety rules

- Adding a new untagged field to a projected struct leaves the normal projection unchanged and fails strict generation.
- The view holds no references to the original object. Never fall back to printing or marshaling a source object when a rule fails.
- Validate each projection independently. Reject empty tags, invalid chains, unknown rules or options, incompatible types, duplicate output keys within a view, and unsupported recursive shapes during generation. An invalid rule must never fall back to a shared rule.
- The `-views` flag declares the named projections in addition to the default. Reject undeclared names such as `lens-aduit` and collisions between generated Go identifiers.
- For an invalid email, return the configured redaction placeholder. For a string too short for the requested numeric mask, return `***`. Partial masking intentionally discloses some information.
- Keep the original type's logging and JSON behavior unchanged. Calling code must pass the view to receive these protections.
- Run `lensgen -check` in CI. A changed tag takes effect only after regeneration.

## Deferred topics

- How should Lens project structs from external packages, including packages with their own generated views?
- The [collections example](examples/collections/main.go) preserves both entries when two masked emails coincide. Should a future option also report these collisions?

Possible later additions include a typed `lens.Of` helper, package-qualified custom functions, numeric custom results, and a checker for direct logging of source types.
