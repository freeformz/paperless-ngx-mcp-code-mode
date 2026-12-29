# testdata

## schema.json

This is the OpenAPI schema of paperless-ngx **3.6.3** at API **version 10** (`info.version` is `"6.0.0 (10)"`): OpenAPI 3.0.3, with 100 paths, 174 operations and 235 component schemas. Unit and golden tests load it; behaviour a mock would have to guess is tested against the real image instead (see below).

It is generated from the release image named by the `Image` constant in `internal/paperlesstest/paperlesstest.go` (the Makefile reads it from there), so anyone can reproduce it without a paperless instance or a token:

```sh
make schema-fixture                   # Docker if installed, otherwise Apple's container CLI
make schema-fixture CONTAINER=podman  # any runtime with a docker-compatible "run"
make schema-fixture API_VERSION=11    # when the pinned API version changes
```

The target runs `manage.py spectacular --format openapi-json --api-version $(API_VERSION)` inside the image, drops spectacular's trailing newline, checks that the output is OpenAPI at that API version, and only then replaces the file. It needs a throwaway `PAPERLESS_SECRET_KEY` (paperless refuses to start without one) and no database: paperless falls back to SQLite. Generation is deterministic, and the result is byte-identical to what a running container of the same image serves at `/api/schema/?format=json`. `TestInstance` in `internal/paperlesstest` checks that.

To move to a new paperless-ngx release, change `paperlesstest.Image`, run `make schema-fixture`, update the version above and [the source notice](NOTICE.md), and regenerate the golden files. Review the differences and bump `spec.ProcessorVersion` and its golden hashes when the model or declarations change.

### How it differs from a live instance

A live instance's schema differs from this file in two ways, both from instance configuration:

- **Integer ranges depend on the database engine.** drf-spectacular takes integer bounds from Django's database backend. Under SQLite, every integer field gets the 64-bit range and `"format": "int64"`; under PostgreSQL the bounds are the column types' real limits. For example, comparing SQLite and PostgreSQL schemas from 3.5.1 showed 81 `maximum`/`minimum` differences (`barcode_dpi` had a maximum of 9223372036854775807 on SQLite and 32767 on PostgreSQL) and 34 extra `"format": "int64"` entries on SQLite. Nothing else differed.
- **Paths carry `FORCE_SCRIPT_NAME`.** paperless sets drf-spectacular's `SCHEMA_PATH_PREFIX_INSERT` to `FORCE_SCRIPT_NAME`, so an instance served under a sub-path (`PAPERLESS_FORCE_SCRIPT_NAME`) prefixes every path with it. This file has no prefix.

Code must not depend on either detail: the server fetches each instance's own schema at startup and caches it under that schema's hash.

### Does the schema depend on the user?

No. On a 3.5.1 instance the schema was fetched three ways: with an admin token, with the token of a freshly created user that had no permissions, groups, staff or superuser flags, and with no authentication. All three were byte-identical. This matches upstream: `src/paperless/settings/__init__.py` leaves drf-spectacular's `SERVE_PUBLIC` at its default (true), so the schema isn't filtered by the requesting user, and `SERVE_PERMISSIONS` defaults to `AllowAny`.

## schema-3.5.1.json

This is a small excerpt of the previous fixture, not a second golden baseline. It keeps the inputs for the mail rule, trash, `fields` and docstring fixes and a string path parameter for URL escaping. `TestSchemaFixes` checks both versions. Keep the excerpt when regenerating `schema.json`.

## Tests against a real paperless-ngx

`internal/paperlesstest` starts `paperlesstest.Image` with testcontainers-go, with Redis beside it and the default SQLite database. `paperlesstest.Start(t)` returns the base URL and a superuser token, and removes the containers when the test ends. Startup takes about 10 seconds once the image (about 2 GB) is pulled.

These tests need a Docker-compatible API that testcontainers-go can reach. Without one, and under `go test -short`, they skip. CI runs them on every change.

- **Docker, Colima or Podman** (with its Docker socket) work as they are.
- **Apple's container** works through [socktainer](https://github.com/socktainer/socktainer), which serves the Docker API on top of it. Each socktainer release pins one Apple container release exactly (socktainer 1.6.1 needs container 1.6.1), and refuses to start on a mismatch. Install it with `brew install socktainer`, run it (by hand or as a LaunchAgent), and point testcontainers at its socket:

  ```sh
  DOCKER_HOST=unix://$HOME/.socktainer/container.sock make test
  ```

  Or set it once in `~/.testcontainers.properties`, so a plain `make test` uses it:

  ```properties
  docker.host=unix:///Users/you/.socktainer/container.sock
  ryuk.disabled=true
  ```

  Disable Ryuk, testcontainers' reaper for containers left behind by crashed test runs. testcontainers reaches it through a mapped port, and when two test packages start containers at once, reusing the shared reaper times out. `Start` removes its own containers when each test ends, so tests don't depend on Ryuk. CI keeps it.

  Apple container's published ports accept connections but forward nothing (seen on 1.5.0 and 1.6.1, even with Local Network permission for `container-runtime-linux`; see [apple/container#919](https://github.com/apple/container/issues/919)). `Start` therefore tries the container's own IPs before the mapped port, and Apple container's IPs are reachable from the host.
