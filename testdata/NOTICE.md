# Material from paperless-ngx in the test data

The project is under the MIT License (see [LICENSE](../LICENSE)). The fixtures listed below are an exception: they are, or
contain, material from [paperless-ngx](https://github.com/paperless-ngx/paperless-ngx), which is licensed under the GNU
General Public License, version 3. A copy is in [COPYING.GPL-3.0](COPYING.GPL-3.0), taken unchanged from that project's
`LICENSE` file at both tags below. That material stays the copyright of its authors, the paperless-ngx contributors and
those of the projects it grew from (paperless-ng and Paperless), and is offered here under that licence, not the MIT
License. Nothing here relicenses this project's own code.

There is no warranty for this material; see sections 15 and 16 of the licence.

## Source

- Image: `ghcr.io/paperless-ngx/paperless-ngx:3.6.3`
- Source code: tag [`v3.6.3`](https://github.com/paperless-ngx/paperless-ngx/tree/v3.6.3) (commit
  `53e5bf00b0c128b4b97abf112851c0448d22293c`)
- Earlier schema excerpt and docstrings: tag [`v3.5.1`](https://github.com/paperless-ngx/paperless-ngx/tree/v3.5.1) (commit
  `35b0439195bbdb87a6d519152e6782abe0720c3b`)

## Files

| Files | What they are |
|---|---|
| `testdata/schema.json` | The OpenAPI schema that the image generates from paperless-ngx's source code, as is except that the trailing newline is dropped. `make schema-fixture` reproduces it. |
| `testdata/schema-3.5.1.json` | A reduced copy of the 3.5.1 schema for compatibility tests, with unrelated paths, fields and metadata removed. |
| `testdata/golden/operations.json`, `api.d.ts`, `describe.txt`, `signatures.txt`, `search.txt`, `sandbox-globals.txt` | Modified forms of `schema.json`, or lists and results that use its names: this project's code transforms the schema into them. |

The golden files were first made in November 2026 and are regenerated from then on, by the tests' `-update` flags; the
Git history has the date of each change. The Go code that produces them is this project's own and stays under the MIT
License.

The schema also carries short texts that come from the libraries paperless-ngx is built on, such as Django REST
framework's descriptions of pagination parameters. Those remain under their own licences.

The four short docstrings matched in `internal/spec/fixes.go` are quoted from the 3.5.1 schema to identify descriptions that should be suppressed.

## Updating

When the pinned paperless-ngx release changes, update the image, tag and commit above, and compare
`COPYING.GPL-3.0` with the new release's `LICENSE`. A test fails if this file omits the pinned image or tag.
