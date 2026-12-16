<p align="center">
  <img src="docs/assets/brand/cagnard-banner.png" alt="Cagnard outlined orange mark connecting filesystem and object storage" />
</p>

# Cagnard

[![Validate](https://github.com/k3rnL/cagnard/actions/workflows/validate.yml/badge.svg?branch=main)](https://github.com/k3rnL/cagnard/actions/workflows/validate.yml)
[![Latest release](https://img.shields.io/github/v/release/k3rnL/cagnard)](https://github.com/k3rnL/cagnard/releases/latest)
[![License: AGPL v3 or later](https://img.shields.io/badge/license-AGPL--3.0--or--later-blue.svg)](LICENSE)

**Built in Occitania for files that live everywhere.**

Cagnard is a self-hosted storage browser that gives Unix filesystems and S3-compatible object storage one modern, capability-aware interface. Browse, open, search, upload, download, rename, delete, and stream files between providers without exposing storage credentials to the browser.

**[Try the live demo](https://k3rnl.github.io/cagnard/)** — the complete application in your browser, no install: the Go backend runs as WebAssembly inside a service worker and serves a read-only corpus straight from GitHub Pages. Sign in with `alice` / `cagnard`.

## Why Cagnard

- **One browser across providers.** Storage roots share a normalized contract while keeping provider-specific metadata and degraded-operation notices visible.
- **Cross-provider transfers.** A tab-synchronized pasteboard, recursive tasks, conflict resolution, streaming, progress, cancellation, and per-file detail make copy and move practical.
- **Useful file opening.** Text, Markdown, JSON, YAML, Parquet, Avro, Arrow, NDJSON, CSV, Iceberg tables, NetCDF, diffs, logs, media, PDF, and archives open in the application with bounded or range-based reads.
- **File-based configuration.** One HOCON file defines users, access rules, providers, accounts, roots, and appearance. No application database is required. Sessions are stateless by default, with optional [OIDC renewal](docs/guides/oidc.md#automatic-session-renewal) in backend memory.
- **Personal and shared spaces.** Users can receive one or more personal homes alongside administrator-controlled global roots.
- **Operator-controlled appearance.** Classic and Solar palettes each include light, dark, and live system modes, with optional user overrides.

<p align="center">
  <img src="docs/assets/screenshots/storage-browser.png" alt="Cagnard Solar light theme browsing JSON and Markdown files in an S3 storage root" width="960" />
</p>

## Quick Start

### Browser Demo

No installation: open [k3rnl.github.io/cagnard](https://k3rnl.github.io/cagnard/) and sign in with `alice` / `cagnard`. The demo is read-only and publishes automatically from each release tag.

### Docker Compose

Run the v0.12.1 filesystem demo with Docker and Compose:

```bash
git clone --branch v0.12.1 --depth 1 https://github.com/k3rnL/cagnard.git
cd cagnard/examples/run/local-filesystem-static
cp .env.example .env
docker compose up -d
```

Open [http://localhost:5173](http://localhost:5173) and sign in with `alice` / `cagnard`. The [Docker guide](docs/getting-started/docker.md) also covers the MinIO and combined-provider examples, version selection, source builds, and cleanup.

v0.12.0 introduces authentication schema v2. Upgrade the backend, frontend, and configuration together; legacy auth configuration must be migrated. See the [auth model map](docs/README.md#authentication-model-map), [full configuration](config/cagnard.oidc.example.conf), and [migration guide](docs/guides/migrating-auth.md).

### Helm

Use the [Helm quick start](docs/getting-started/helm.md) to install the v0.12.1 chart and open the demo through a port-forward. For a published release, keep the chart, both images, configuration, and starter values on that same release.

## Supported Today

| Area | Implemented |
| --- | --- |
| Storage providers | Unix filesystem, AWS S3 and compatible endpoints including MinIO |
| Authentication | Static login and OIDC SSO, with shared encrypted sessions; explicit local development mode |
| Storage access | Declared groups and action roles, root-scoped bindings, read-only accounts, default deny |
| Browser | Provider pagination, backend search/sort, metadata, multi-select, upload/download, rename/delete |
| Transfers | Cross-provider files and directories, streams, conflict policies, task queue, progress and cancellation |
| File experiences | Text/source editing, Markdown, JSON/YAML, read-only Parquet/Avro/Arrow/NDJSON/CSV/TSV, Iceberg, and NetCDF inspection, logs, diffs, media, PDF, archives |
| Deployment | Release images, Docker Compose examples, OCI Helm chart, GitHub release automation |

OIDC uses authorization code flow with PKCE and backend token validation. Follow the [OIDC guide](docs/guides/oidc.md) to configure your IdP and group claims. Sessions have an absolute lifetime, and logout is local to Cagnard; see [session behavior](docs/reference/identity-and-sessions.md). Active tasks are process-local and disappear when the backend restarts.

## Configuration And Extension

Providers, accounts, roots, users, access rules, and themes live in HOCON. Start from [`config/cagnard.example.conf`](config/cagnard.example.conf), then use the [configuration guide](docs/operations/configuration.md) and [field reference](docs/reference/configuration.md).

Storage implementations advertise supported, degraded, and unsupported capabilities. Maintained file openers ship in a typed first-party frontend registry and use scoped Cagnard content APIs without provider credentials. Read the [architecture overview](docs/architecture/overview.md), [storage provider contract](docs/architecture/storage-plugins.md), and [file opener architecture](docs/architecture/file-openers.md) before extending them.

## Documentation

- [Documentation portal](docs/README.md)
- [Docker quick start](docs/getting-started/docker.md)
- [Helm quick start](docs/getting-started/helm.md)
- [Users, groups, roles, and storage access](docs/guides/users-and-storage-access.md)
- [Configure OIDC SSO](docs/guides/oidc.md)
- [Browsing and transfers](docs/guides/browsing-and-transfers.md)
- [S3-compatible storage and MinIO](docs/guides/s3-and-minio.md)
- [Deployment and security](docs/operations/deployment.md)
- [Development setup](docs/getting-started/development.md)

Engineering behavior contracts and active changes live under [`openspec/`](openspec/). Reader documentation is maintained by user goal under [`docs/`](docs/README.md).

## Develop

Cagnard uses a Go backend and a Vite/React frontend. With Go, Node.js 22.13+, and pnpm 11.7.0 installed:

```bash
pnpm install
pnpm check
```

See [Development setup](docs/getting-started/development.md), [Testing and validation](docs/contributing/testing.md), and [Documentation maintenance](docs/contributing/documentation.md).

## Contributing And Security

Contributions are welcome. Read the [contribution guide](CONTRIBUTING.md) before opening an issue or pull request. Report suspected vulnerabilities through the private process in the [security policy](SECURITY.md), not through a public issue.

## License

Cagnard is free software licensed under the [GNU Affero General Public License v3.0 or later](LICENSE). If you run a modified version as a network service, you must offer its corresponding source code to the users of that service under the same license.

Copyright © 2026 Cagnard contributors.
