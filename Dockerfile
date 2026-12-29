# Packages the release binaries goreleaser built; nothing is compiled here. The build context is not the repository:
# scripts/image-context.sh assembles it, with the files' modes. See .github/workflows/images.yml.

# distroless static: CA certificates, tzdata, /tmp and the nonroot user (65532); no shell, no libc.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG TARGETARCH
COPY linux/${TARGETARCH}/paperless-ngx-mcp-code-mode /usr/local/bin/paperless-ngx-mcp-code-mode
COPY LICENSE THIRD_PARTY_NOTICES.txt /usr/share/doc/paperless-ngx-mcp-code-mode/
# An empty directory that only the image's user can use; a fresh named volume mounted here takes its owner and mode.
COPY --chown=65532:65532 --chmod=0700 cache /cache

ENV PAPERLESS_MCP_CACHE_DIR=/cache
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/paperless-ngx-mcp-code-mode"]
CMD ["mcp"]
