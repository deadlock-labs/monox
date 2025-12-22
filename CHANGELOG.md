# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Initial release of monox
- Polyglot monorepo management (Go, Python, Node.js)
- Smart caching with local and remote support (S3, GCS)
- Parallel task execution with dependency awareness
- Git-based affected project detection
- Project dependency graph visualization
- Bazel-style query language (`deps()`, `rdeps()`, `allpaths()`)
- Module boundary enforcement with tag-based rules
- Watch mode for continuous development
- Distributed task execution with worker coordination
- Hermetic sandbox execution (Docker, Firecracker)
- Code generators for React, Angular, Next.js, Go, Python
- VS Code extension with full IDE integration
- Migration and dependency update checking
- Homebrew, Scoop, and Docker distribution

### Security
- Cosign artifact signing
- SBOM generation with Syft
- Trivy vulnerability scanning in CI

## [0.1.0] - 2024-12-22

### Added
- Initial public release
