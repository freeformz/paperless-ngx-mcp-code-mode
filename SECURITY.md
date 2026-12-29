# Security policy

## Reporting a vulnerability

**Don't open a public issue or pull request.** Report it privately through GitHub: [Report a vulnerability](https://github.com/freeformz/paperless-ngx-mcp-code-mode/security/advisories/new) (the repository's **Security** tab).

Include the version (`paperless-ngx-mcp-code-mode --version`), your platform, the relevant settings and steps to reproduce with made-up data. Never include a real token or document.

This is a small exploratory project: reports are handled on a best-effort basis, with no guaranteed response time.

## Supported versions

Only the latest release gets fixes.

## What counts

For example:

- a script escaping the sandbox, or reaching the network, filesystem or environment;
- a call that gets past a call policy;
- the server's API token, or a token it says it redacts, reaching a script, a result, an error or a log;
- an upload reading a file outside the upload directories, or a download writing outside the download directory;
- a request, with the token, to anywhere but `PAPERLESS_URL`'s origin.

These are documented behaviour, not vulnerabilities (see [Privacy and security](README.md#privacy-and-security)):

- document contents and other sensitive data in results and errors reaching your model provider, including secrets other than the tokens listed there;
- writes that your call policies allow;
- a script using a lot of memory.

Report problems in Paperless-ngx itself to [that project](https://github.com/paperless-ngx/paperless-ngx/security).
