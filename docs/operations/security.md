# Security

Cagnard centralizes access to multiple storage systems. Its security boundary includes the backend process, its HOCON configuration, provider credentials, the browser session, mounted filesystem paths, and network access to provider endpoints.

## Authentication

Static login and validated backend OIDC flows issue encrypted, authenticated, HttpOnly, SameSite=Lax application cookies. See [provider setup](../reference/authentication.md) and [session lifetimes, invalidation, and local logout](../reference/identity-and-sessions.md).

For an internet-facing deployment, set the exact HTTPS `auth.publicUrl`, inject a random 32-byte base64 `auth.session.key`, keep Secure cookies enabled, remove demo credentials/development identities, and protect static verifiers and client secrets. Origin plus application-header checks cover browser mutations; there is no bearer-token API mode or permissive CORS fallback.

OIDC groups are bounded ID-token snapshots. IdP membership removal is not immediate session revocation. Local logout discards an active renewal grant. It leaves the IdP session and any copied stateless cookies intact. With [OIDC renewal](../guides/oidc.md#automatic-session-renewal), protect backend memory and crash dumps as credentials. Session-key rotation invalidates all local sessions; disabling users/providers or changing local grants takes effect after the coordinated configuration restart.

For private/self-signed IdP certificates, prefer [installing the CA in the backend trust store](../guides/oidc.md#method-1-install-a-trusted-certificate). The OIDC provider option [`trustAllCertificates`](../guides/oidc.md#method-2-skip-verification-for-one-provider) disables chain and hostname verification for that provider only and logs a startup warning. It permits server impersonation despite encrypted transport. Browser trust and storage TLS settings are independent. See [safe auth diagnostics](../guides/oidc.md#read-the-backend-diagnostics) when troubleshooting.

## Authorization

Declared [groups, roles, and bindings](../reference/authorization.md) grant explicit actions on tunnel/root pairs, with default deny. There is no implicit admin or unrestricted root. Read-only accounts remove mutation actions. Direct, transfer, task, archive, preview, range, watch, search, and Iceberg paths use the shared access layer.

Provider credentials authorize the backend, not the end user. Scope each account to the smallest bucket, prefix, filesystem path, and API policy that its roots require. Cagnard authorization must complement, not replace, provider-side least privilege.

## Filesystem Isolation

Filesystem roots are normalized; traversal and symlinks in the root and descendants are rejected. Storage keys are safe, separate identity-derived segments. Administrators must control root parents and mounts; path validation alone cannot prevent a hostile local process racing filesystem changes. Still, deploy the backend under a dedicated OS identity and mount only intended paths. Do not give the container a host root mount, Docker socket, or unrelated secret directories.

## S3 Credentials And TLS

Prefer workload/default-chain credentials when the environment supports them. For static keys, inject environment substitutions or mounted secrets and rotate them outside Cagnard. Keep TLS enabled. `trustAllCertificates` exists for controlled local compatibility testing and should not be used in production.

Path-style addressing and custom endpoints change routing, not the trust model. Verify endpoint DNS, certificate names, bucket policy, encryption, versioning, and deletion protections.

## Browser And File Openers

First-party file openers use scoped Cagnard file APIs and never receive provider credentials. Structured-data parsing and queries run in one local worker runtime per tab with isolated source IDs, connections, generations, cancellation, and cleanup. Results remain bounded. SQL is parsed and allowlisted to one read-only statement over `data`; mutation, commands, table functions, extra relations, URLs, and unknown AST nodes are rejected. DuckDB automatic extension installation and loading are disabled. Materialized query sources disable external access; Parquet and Iceberg narrow access to their authorized same-origin object or table facade.

Iceberg metadata is security-sensitive because it contains object references. The backend validates table location, manifests, metadata logs, and statistics paths and serves approved objects through a root-confined, authorization-checked, same-origin facade. Foreign buckets, credentials, external schemes, absolute filesystem paths, traversal, and encoded escapes are denied. The browser never receives storage account secrets.

NetCDF-C Wasm currently requires a full buffer, so the backend-published source size and configured `maxSourceBytes` are enforced before parsing. Hyperslab, projection, plot, export, and worker-message bounds are enforced separately. Generic HDF5 is not accepted as NetCDF without semantic validation.

The packaged frontend Content Security Policy permits local scripts, Wasm, workers, media, and same-origin API access; it does not permit arbitrary remote data connections. The main application does not allow JavaScript evaluation. The dedicated structured-data worker receives a narrower response policy that permits `unsafe-eval` because the pinned Apache Arrow validity builder uses generated predicates; that exception is confined to the isolated worker and must be revalidated when Arrow changes. The shared runtime is terminated on logout and page teardown. Cagnard does not load arbitrary third-party executable frontend bundles from configuration. Treat any future executable UI or provider plugin as trusted code requiring review and isolation.

The pasteboard stores entry references only in browser memory and synchronizes them between active same-origin tabs for the same canonical principal. It does not persist across a complete browser restart. Paths copied to the system clipboard leave the application security boundary.

## Logs And Errors

User responses should contain actionable but non-sensitive messages. Administrative causes belong in backend logs. Do not log HOCON contents, session cookies, authorization headers, access keys, or uploaded file content. Provider errors can contain endpoint and object names; configure log access accordingly.

## Incident Actions

1. Revoke or rotate affected provider credentials.
2. Remove affected local grants or disable the relevant user/provider, then restart with that configuration. Rotate the Cagnard session protection key on every replica when all sessions must be invalidated. IdP group removal alone does not revoke existing snapshots.
3. Inspect provider audit logs and Cagnard backend logs.
4. Restore or version-recover provider data when supported.
5. Correct root authorization or account scope before restoring service.
