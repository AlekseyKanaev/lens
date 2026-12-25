# Contributing to Lens

Use Go 1.24 or newer. Start with the [runnable examples](README.md#run-the-examples) in your checkout. Use invented values in examples, tests, screenshots and reports. Follow [SECURITY.md](SECURITY.md) for suspected data exposure.

## Make a focused change

1. Reproduce the problem with a small test. For a change to data visibility or failure handling, include a regression test that checks both what remains visible and what must stay private.
2. Keep the change in the package that owns the behavior. The [package guide](DESIGN.md#where-to-make-changes) follows a tag from parsing to generated code.
3. Keep the implementation simple. Prefer a direct function to an abstraction used once. Share validation or rendering logic when callers enforce the same rule. Keep dependencies one-way and put interfaces next to their consumers when needed.
4. Update the [design](DESIGN.md), [examples](examples/README.md) and [changelog](CHANGELOG.md) if the user-visible contract changes. Explain compatibility and disclosure implications in the pull request.

## Check the result

Run the following from the module root. The generator is built from this checkout. Only regenerate the examples after editing their source or changing generation.

```sh
go generate ./examples/...
gofmt -l .
go mod tidy -diff
go build ./...
go test ./...
go vet ./...
(cd examples/config && go run ../../cmd/lensgen -check)
(cd examples/zap && go generate . && go mod tidy -diff && go test ./... && go vet ./... && go tool lensgen -check)
```

Formatting and dependency checks should produce no diff. Review new and changed files under `examples/` and include current generated output with its source. Edit inputs or generator code directly. Regeneration overwrites edits to `zz_lens.gen.go`.

The [Zap example](examples/zap) has a separate module so the root module stays independent of Zap. Run its checks from that directory.

The [configured package](examples/config/user.go) is also a golden test. Additional [compiled fixtures](internal/generator/testdata) exercise the generated API. The [resolver models](internal/fixtures/README.md) cover combinations of types and tags. Keep runnable examples independent of those test fixtures.

## Lint and modernize

The [lint job](.github/workflows/test.yml) uses [golangci-lint](https://golangci-lint.run/docs/welcome/install/local/) v2.12.2 with Go 1.26.x. Use that toolchain on your `PATH` to reproduce the job. The module still supports Go 1.24. Update the linter and its [compatible Go toolchain](https://golangci-lint.run/docs/welcome/faq/#which-go-versions-are-supported) together.

```sh
golangci-lint config verify
golangci-lint run --timeout=7m ./...
```

The [configuration](.golangci.yml) checks errors, ineffective assignments, unused code, unnecessary conversions and modernization opportunities. It also runs Staticcheck. The test matrix runs `go vet` separately. Lint covers the generated examples too. Fix findings there in the generator and regenerate the examples.

To preview changes without editing files, use [Go 1.26 or newer](https://go.dev/blog/gofix).

```sh
go fix -diff ./...
```

For just the standalone modernize analyzers, run `go run golang.org/x/tools/go/analysis/passes/modernize/cmd/modernize ./...` from the module root. Review suggested edits for clarity and Go 1.24 compatibility. Run the tests again after applying changes.

## Additional checks

For changes to shared state or output handling, run the race detector on a supported platform with cgo enabled. For changes to grammar or masks, exercise the relevant functional tests with generated inputs.

```sh
go test -race . ./examples/... ./internal/output
go test -run '^$' -fuzz '^FuzzParse$' -fuzztime=30s ./internal/parser
go test -run '^$' -fuzz '^FuzzStructTag$' -fuzztime=30s ./internal/parser
go test -run '^$' -fuzz '^FuzzMask$' -fuzztime=30s .
go test -run '^$' -fuzz '^FuzzMaskEmail$' -fuzztime=30s .
```

For performance changes, compare [generated-code benchmarks](benchmarks/README.md) on the same machine and Go version. Include allocations, input shape and benchmark commands with the change.
