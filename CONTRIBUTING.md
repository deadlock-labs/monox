# Contributing to monox

Thanks for taking the time to contribute! This guide explains how to set up your environment, make changes, and submit pull requests.

## Table of contents
- [Code of Conduct](#code-of-conduct)
- [Development setup](#development-setup)
- [Project layout](#project-layout)
- [Running checks](#running-checks)
- [Commit style](#commit-style)
- [Pull request checklist](#pull-request-checklist)
- [Release workflow](#release-workflow)

## Code of Conduct
By participating you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md). Please report unacceptable behavior to security@monox.dev.

## Development setup

```bash
git clone https://github.com/deadlock-labs/monox.git
cd monox

# Go toolchain
gorenv install 1.24.2 # or use asdf
export GOPATH="$HOME/go"
export PATH="$GOPATH/bin:$PATH"

go mod download
```

Optional tooling:
- `golangci-lint` for Go linting
- `node` + `pnpm` for JS generators/tests
- `python` + `uv` for Python fixtures

## Project layout
```
cmd/monox/            # CLI entry
internal/             # implementation packages
pkg/api/              # public plugin API
docs/                 # user-facing docs
homebrew-tap/         # brew formula template
.vscode-extension/    # VS Code extension source
```

## Running checks

```bash
make test             # go test ./...
make lint             # golangci-lint + staticcheck
monox run test        # cross-language tests
monox run lint        # module boundary linting
```

Before each PR, run:

```bash
monox run build --affected=origin/main
monox run test --affected=origin/main
```

## Commit style
- Prefer conventional commit prefixes (e.g. `feat:`, `fix:`, `docs:`)
- Keep subject <= 72 chars
- Reference issues using `Fixes #123`
- Squash when logical but keep meaningful commits for reviews

## Pull request checklist
- [ ] Tests added/updated
- [ ] Docs updated (README, stack guides, examples)
- [ ] `monox run lint` passes
- [ ] `go test ./...` passes
- [ ] CI is green

## Release workflow
- Maintainers tag `vX.Y.Z`
- GitHub Actions runs GoReleaser
- Artifacts published to GitHub Releases, Homebrew tap, Scoop bucket, GHCR, SBOM store

Thanks for being part of the monox community!
