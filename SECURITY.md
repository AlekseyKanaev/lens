# Security policy

## Report a problem privately

If a generated view exposes data you expected it to hide, please keep the report out of public issues, discussions and pull requests.

If private reporting is enabled, [report a vulnerability privately on GitHub](https://github.com/AlekseyKanaev/lens/security/advisories/new). If the form is unavailable, ask a maintainer for a private channel without sharing any details of the problem.

Include enough synthetic information to reproduce the behavior.

- Generator and runtime versions (or exact revisions for development builds), Go version, operating system and architecture
- A minimal struct with tags, relevant configuration, generation command and build settings
- The affected view and destination, such as JSON or a specific `slog` handler or a Zap encoder
- Expected and observed output using invented values, plus any known scope or workaround

Keep real data, credentials, internal URLs, customer identifiers and production logs out of the report, including attachments. If actual data has already been exposed, follow your organization's incident response process separately.

## Review a projection before deploying it

- Pass the generated view to the encoder or logger. The source struct, other log attributes and messages retain their usual behavior.
- Limit each destination to the intended view. An audit or debug view can reveal more information than the default. Review `show`, visible map keys, partial masks, lengths and presence indicators.
- Treat custom functions as application code. They can return sensitive values or cause side effects. Keep private data out of tag arguments, field names and configuration.
- Consider strict mode for explicit per-view coverage. For interface fields, supply an explicit list of concrete types in strict mode. Normal discovery can expand when new local projections are generated.
- Regenerate after changing types, tags or configuration. Check generated diffs and run `lensgen -check` with the build settings and flags used for the package. Test actual JSON and log output with synthetic data.
- Avoid logging the input when a transformation fails. If you use a custom Zap reflected encoder, verify it honors the view's `MarshalJSON` method.

See the [failure rules](DESIGN.md#runtime-failures) and [logging example](examples/logging/main.go) for exact behavior.
