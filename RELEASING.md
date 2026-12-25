# Releasing Lens

## Prepare a release candidate

- Run the [local checks](CONTRIBUTING.md#check-the-result) on the minimum Go version and the current development toolchain. Check for changes to dependencies, generated files and [benchmark results](benchmarks/README.md).
- Start with a copy of the project without generated examples. Run `go generate ./examples/...` and `(cd examples/zap && go generate .)`, then compare the resulting Go files with the originals.
- Exercise the [quick start](README.md#quick-start) in a separate module. Test the default and audit output, then change a tag and confirm `-check` reports stale code without changing the file.
- Review the files intended for publication. Exclude local paths, private data, binaries and scratch files. Mark the candidate version as unreleased in [the changelog](CHANGELOG.md) until tagging.
- Before making a repository public, review commit authors, committers, trailers and file history across all branches and tags. Check pull requests and workflow links for old commits. [Rewriting a branch alone can leave old commits accessible](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository). Verify the email used for both local and GitHub-created commits.

## Check the candidate

- Review [the license](LICENSE), [contribution guide](CONTRIBUTING.md), [issue forms](.github/ISSUE_TEMPLATE) and [repository workflow](.github/workflows/test.yml). Confirm the maintainer's private reporting channel and update [SECURITY.md](SECURITY.md). Once the repository is public, [enable private vulnerability reporting](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository) and verify the reporting link before announcing the release.
- Review the changes since the last release, or the full tree for the first release. Confirm hosted checks pass on Linux, macOS and Windows. Verify the Go 1.24 and stable jobs, the [lint job](CONTRIBUTING.md#lint-and-modernize) and generated examples.
- Review [Dependabot settings](.github/dependabot.yml) when changing the minimum Go version. Check the Go requirement of the proposed `golang.org/x/tools` release and run `GOTOOLCHAIN=local go mod tidy -diff` with the minimum supported toolchain.
- Pin the [installation instructions](README.md#quick-start) to the target version. Test the Go tool dependency and standalone executable in separate empty modules. Before tagging, use the candidate revision or an isolated local module proxy. Confirm generated imports resolve without a local replacement. Review the dependency versions and applicable published advisories for the release toolchain.

## Tag and verify

- Replace the unreleased marker with the release date and confirm that [SECURITY.md](SECURITY.md) describes the reporting process. Confirm a clean release commit and passing checks. Follow the [Go module publishing guide](https://go.dev/doc/modules/publishing) when publishing the tag.
- Verify installation by the published version from a fresh module, compare the documented JSON and check that generated code is current. Confirm the public package documentation resolves.
- Publish release notes with the supported Go version, installation commands and known limits. If a published version needs correction, use a new version.
