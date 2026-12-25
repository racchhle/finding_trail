# Contributing to FindingTrail

Thank you for helping improve FindingTrail. This project welcomes contributions to its authorized security assessment workflow, documentation, accessibility, tests, and maintainability.

## Getting started

1. Read the [README](README.md), [product brief](docs/product-brief.md), and relevant module documentation.
2. Check [existing issues](https://github.com/racchhle/finding_trail/issues) before proposing a change. For a larger change, discuss the idea first.
3. Fork the repository and create a short-lived branch from `main` (for example, `fix/report-validation`).
4. Follow the local development instructions. Use only fictional data, disposable accounts, and isolated fixtures.
5. Keep changes focused, update documentation and tests, and open a pull request.

## Development checks

Match the Go version in `api/go.mod` and use Node.js 22, as in the container configuration.

```sh
cd api
go test ./...
go vet ./...
```

```sh
cd web
npm ci --ignore-scripts
npm test
npm run build
```

Run commands from a clean checkout or the specified directory. Use the README's PostgreSQL integration and Keycloak smoke-test instructions for changes that affect persistence or authentication; run against disposable local test data. Format changed Go files with `gofmt`, keep existing frontend conventions, and avoid unrelated reformatting.

## Security and privacy expectations

- Preserve project-level authorization, reviewed evidence, scope restrictions, and history.
- Never scan assets without authorization. Use synthetic or explicitly authorized fixtures in tests.
- Do not commit credentials, tokens, private URLs, customer information, real findings, or unredacted screenshots.
- Do not include sensitive vulnerability details in public issues or pull requests; read [SECURITY.md](SECURITY.md).

## Pull requests

Explain what changed and why, link related issues, list checks actually run, and include sanitized screenshots for UI changes where useful. Identify changes to migrations, permissions, defaults, or third-party dependencies. Do not claim tests passed unless you ran them.

Review may ask for changes or additional coverage. By submitting a contribution intended for this project, you confirm you have the right to contribute it under the project's [MIT license](LICENSE); third-party materials must keep their applicable notices.
