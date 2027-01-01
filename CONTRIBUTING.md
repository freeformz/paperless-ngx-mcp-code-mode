# Contributing

Bug reports, fixes and ideas are welcome. The project is exploratory and pre-1.0: no decision is final, and a change may be declined if it doesn't fit the direction in [docs/PRD.md](docs/PRD.md). For anything larger than a small fix, open an issue first.

Follow the [code of conduct](CODE_OF_CONDUCT.md). **Report security problems privately**, as [SECURITY.md](SECURITY.md) describes, not in an issue or pull request.

**Never include a real token, instance URL, document or personal data** in an issue, a log, a test or a commit. Use made-up data.

## Setup

[mise](https://mise.jdx.dev) installs the tool versions pinned in `.mise.toml`:

```sh
mise install
make build   # CGO_ENABLED=0 build
make test    # go test -race ./...
make lint    # vet, staticcheck and tests
```

The integration tests run paperless-ngx in containers, so they need a Docker-compatible runtime; without one, or under `go test -short`, they skip. CI runs them and fails on a skip. See [testdata/README.md](testdata/README.md).

On Windows, use `go test -short ./cmd/... ./internal/...` for the portable tests. The eval harness tests need a Unix shell.

## Changes

- The binary is pure Go: a dependency that needs cgo breaks the build.
- After adding, removing or updating a dependency, or changing the Go version, run `make notices` and commit the updated `THIRD_PARTY_NOTICES.txt`. This applies to Dependabot PRs too.
- If behaviour, configuration or a tool's contract changes, update [docs/PRD.md](docs/PRD.md) and [README.md](README.md) in the same change, and [docs/migration.md](docs/migration.md) if it affects people coming from paperless-ngx-mcp. A new or changed setting may also need `manifest.json`'s `user_config`.
- Don't mock how paperless-ngx behaves; test against the real image.
- Golden files live in `testdata/golden`. Regenerate them with the commands in [AGENTS.md](AGENTS.md), and review the diff.
- Some test data comes from paperless-ngx and has its own license: see [testdata/NOTICE.md](testdata/NOTICE.md).
- When the paperless-ngx schema disagrees with the API, report it upstream; [PRD §5.7](docs/PRD.md) says how.
- Keep tool descriptions and server instructions small. The budgets are in PRD §6.

The eval suite (`make eval`) uses real models and costs money. You don't need to run it for a pull request; see [eval/README.md](eval/README.md).

## Pull requests

Keep them focused. The title and description should say what the change does in its final state. Contributions are accepted under the [MIT License](LICENSE).

CI cancels superseded runs of the same PR. Only pushes to `main` save Go module and build caches. PRs restore matching caches by platform, job, Go version and module inputs, but always run the tests. Linux pulls the integration images while vet and staticcheck run.

Only changes confined to Markdown under `docs/`, `CONTRIBUTING.md` and `AGENTS.md` can skip snapshot packaging and image smoke tests. `README.md` ships in the archives, so it gets the full build. Run `scripts/ci-docs-only-test.sh` to check the rules locally. Releases always run in full.

## Releasing (maintainers)

Push a tag on a commit that is on `main`: `vX.Y.Z`, or `vX.Y.Z-rc.N` for a release candidate. `.github/workflows/release.yml` then:

1. runs the tests, builds six archives and six MCPB bundles, writes `checksums.txt` over them, and verifies them;
2. pushes the multi-arch image to `ghcr.io/freeformz/paperless-ngx-mcp-code-mode` under the version tag, after smoke-testing it;
3. publishes the GitHub release (a release candidate is marked as a prerelease);
4. for the highest final version only, points the image's `X.Y` and `latest` tags at it.

The first time the GHCR package is published, set its visibility to public separately and verify an anonymous pull of the candidate on both architectures before tagging a stable release. If publishing fails after pushing an image, rerun only the failed jobs: the workflow refuses to replace a version tag. Inspect any partial draft before retrying.

The release notes are `docs/releases/<tag>.md` if that file exists, and a short overview otherwise. A published release is never replaced; fix a bad one with a new version.

`scripts/package.sh` builds and verifies a snapshot locally without publishing. In addition to the tools from `mise install`, it needs `jq`, `unzip`, `shasum` and [bmcpb](https://github.com/freeformz/bloody-mcpb). Put `bmcpb` on `PATH` or set `MCPB` to its absolute path. CI and release builds use the pinned `freeformz/bloody-mcpb` action to download a prebuilt executable from GitHub Releases, verify its pinned SHA-256 and set `MCPB`. The scripts pack and validate the bundles without signing them.
