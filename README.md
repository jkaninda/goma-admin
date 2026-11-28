# Goma Admin

*Control Plane for Goma Gateway* — Manage, configure, and monitor distributed API gateways from a single, unified dashboard.

[![CI](https://github.com/jkaninda/goma-admin/actions/workflows/ci.yml/badge.svg)](https://github.com/jkaninda/goma-admin/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/jkaninda/goma-admin)](https://goreportcard.com/report/github.com/jkaninda/goma-admin)
[![Go](https://img.shields.io/github/go-mod/go-version/jkaninda/goma-admin)](https://go.dev/)
[![Go Reference](https://pkg.go.dev/badge/github.com/jkaninda/goma-admin.svg)](https://pkg.go.dev/github.com/jkaninda/goma-admin)
[![GitHub Release](https://img.shields.io/github/v/release/jkaninda/goma-admin)](https://github.com/jkaninda/goma-admin/releases)
![Docker Image Size (latest by date)](https://img.shields.io/docker/image-size/jkaninda/goma-admin?style=flat-square)
![Docker Pulls](https://img.shields.io/docker/pulls/jkaninda/goma-admin?style=flat-square)


## Features

- **Goma Gateway 1.x** — targets Goma Gateway v1.2.2; every route and middleware is validated against the gateway's own schema before it is saved (see [Goma Gateway 1.x](#goma-gateway-1x))
- **Multi-instance management** — configure routes and middlewares per gateway instance
- **File provider** — writes YAML config files that the gateway watches and hot-reloads
- **HTTP provider** — gateways pull config from the Admin API on a schedule, optionally as **signed bundles**
- **Instant reload** — calls the gateway's reload endpoint after every change, and shows whether the gateway accepted it
- **Docker provider** — auto-discovers services from `goma.*` container labels
- **Import / Export** — load and dump Goma-compatible YAML configs
- **Gateway config** — edit, validate and download the gateway-level `goma.yml`, starting from a template wired to Admin
- **API key management** — generate keys for gateway-to-admin authentication, each bound to one instance
- **Metrics** — scrapes Prometheus metrics (latency percentiles, upstream latency, bytes, countries, compression, passive health ejections) and keeps a history for trend charts
- **Analytics** — reads the gateway's Redis analytics stream: top routes, paths, countries and referrers, visitors, and the canary-versus-stable split per backend
- **Health monitoring** — instance health polling and live per-route health from the gateway
- **OAuth support** — pluggable OAuth2 providers (Keycloak, Gitea, etc.)
- **Audit log** — tracks every config change with before/after snapshots and rollback
- **Git sync** — imports instance configuration from Git repositories (token, basic or SSH auth), on a schedule or on a signed push webhook
- **Encryption** — encrypts secrets at rest
- **OpenAPI docs** — auto-generated Swagger UI

## Quick Links

- **Documentation**: [Documentation](https://goma.jkaninda.dev)
- **Source Code**: [Goma Admin on GitHub](https://github.com/jkaninda/goma-admin)
- **Docker Image**: [jkaninda/goma-admin](https://hub.docker.com/r/jkaninda/goma-admin)
- **Goma Gateway**: [Goma Gateway](https://github.com/jkaninda/goma-gateway)
- **HTTP Provider**: [Goma HTTP Provider](https://github.com/jkaninda/goma-http-provider)
- **Docker Provider**: [Goma Docker Provider](https://github.com/jkaninda/goma-docker-provider)
- **Kubernetes Provider**: [Kubernetes Provider](https://github.com/jkaninda/goma-k8s-provider)

## Screenshots

### Dashboard

<p align="center">
  <img src="https://raw.githubusercontent.com/jkaninda/goma-admin/main/dashboard.png" alt="Dashboard" width="900"/>
</p>

### Dashboard (Dark)

<p align="center">
  <img src="https://raw.githubusercontent.com/jkaninda/goma-admin/main/dashboard-dark.png" alt="Dashboard (Dark)" width="900"/>
</p>

### Dashboard Route Details

<p align="center">
  <img src="https://raw.githubusercontent.com/jkaninda/goma-admin/main/dashboard-route-details.png" alt="Dashboard Route Details" width="900"/>
</p>

## Architecture

```mermaid
graph LR
    subgraph Control Plane
        UI[Web Dashboard<br/>Vue 3]
        API[Dashboard API<br/>Go + Okapi]
        DB[(Config Store &<br/>Audit Logs)]
        Git[(Git Provider)]
        DP[Docker Provider<br/>Auto-Discovery]
    end

    subgraph Data Plane
        GW1[Goma Gateway<br/>Production]
        GW2[Goma Gateway<br/>Staging]
        GW3[Goma Gateway<br/>Development]
    end

    subgraph Docker Host
        DC1[Container A]
        DC2[Container B]
        DC3[Container N]
    end

    UI --> API
    API --> DB
    API <--> Git
    DB -->|config versions| API

    DP -->|discover labels| DC1
    DP -->|discover labels| DC2
    DP -->|discover labels| DC3
    DP -->|register routes| API

    GW1 -->|pull config| API
    GW2 -->|pull config| API
    GW3 -->|pull config| API

    GW1 -->|metrics & health| API
    GW2 -->|metrics & health| API
    GW3 -->|metrics & health| API

    style UI fill:#4CAF50
    style API fill:#2196F3
    style DB fill:#FF9800
    style DP fill:#00BCD4
    style GW1 fill:#9C27B0
    style GW2 fill:#9C27B0
    style GW3 fill:#9C27B0
    style DC1 fill:#607D8B
    style DC2 fill:#607D8B
    style DC3 fill:#607D8B
```

### Components

**Control Plane:**
- **Web Dashboard**: Vue 3 based UI for configuration and monitoring
- **Dashboard API**: Go backend built with the Okapi framework
- **Config Store**: PostgreSQL database for configurations and audit logs
- **Docker Provider**: Polls the Docker daemon and auto-registers routes from container `goma.*` labels

**Data Plane:**
- **Goma Gateway Instances**: One or more gateways pulling configuration from the control plane

## Quick Start (Docker Compose)

The fastest way to try Goma Admin is with the provided Docker Compose example.

```bash
cd examples
cp .env.example .env
# Edit .env — at minimum, change GOMA_JWT_SECRET
docker compose up -d
```

This starts three services:

| Service | Description | Port |
|---|---|---|
| **goma-gateway** | API Gateway (data plane) | `80` / `443` |
| **goma-admin** | Control Plane dashboard + API | `9000` |
| **goma-postgres** | PostgreSQL database | internal |

Open `http://localhost:9000` and log in with the credentials from your `.env` file (default: `admin@example.com` / `Admin@1234`).

### How configuration reaches the gateway

Goma Admin and the gateway share a **providers** volume. When you create or update routes and middlewares in the dashboard, Goma Admin writes a `goma.yaml` file into the instance's subdirectory (e.g. `/etc/goma/providers/default/goma.yaml`). The gateway watches that directory and hot-reloads automatically — no restart required.

The example `goma.yml` shipped in the `examples/` directory configures the gateway to use the **file provider**:

```yaml
gateway:
  providers:
    file:
      enabled: true
      directory: /etc/goma/providers/default   # "default" instance
      watch: true
```

Alternatively you can use the **HTTP provider**, where the gateway polls the Admin API directly:

```yaml
gateway:
  providers:
    http:
      enabled: true
      endpoint: "http://goma-admin:9000/api/v1/provider/{instance_name}"
      interval: 60s
      timeout: 10s
      retryAttempts: 5
      retryDelay: 3s
      headers:
        Authorization: "${INSTANCE_API_KEY}"
```

### Provider API

Goma Gateways pull their configuration from these endpoints. All responses are instance-scoped: the instance name is part of the URL.

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/api/v1/provider/{instance_name}` | Full config bundle (routes + middlewares), signed when bundle signing is set up |
| `GET` | `/api/v1/provider/{instance_name}/routes` | Routes only |
| `GET` | `/api/v1/provider/{instance_name}/middlewares` | Middlewares only |

Gateways authenticate using an **API key** passed in the `Authorization` header. You can generate API keys from the dashboard under **API Keys**. A key is bound to the instance that was selected when it was created and can read only that instance; an unknown instance name returns 404.



### Enabling the Docker provider

To auto-discover routes from Docker container labels, set `GOMA_DOCKER_ENABLED=true` in your `.env` and make sure the Docker socket is mounted (it is by default in the example compose file):

```yaml
volumes:
  - /var/run/docker.sock:/var/run/docker.sock:ro
```

Then add `goma.*` labels to your application containers — see [Docker Labels Reference](#docker-labels-reference) below.

### Applying changes at once (reload)

The gateway applies a file or HTTP provider change on its own, after a file event or on its next poll. To apply changes immediately and see whether the gateway accepted them, enable the gateway's reload endpoint:

```yaml
gateway:
  reload:
    enabled: true
    token: ${GOMA_RELOAD_TOKEN}
```

Then turn on **Reload** for the instance in Goma Admin with the same token. Admin calls `POST /gateway/reload` after every change (changes within `GOMA_RELOAD_DEBOUNCE` are coalesced into one reload) and records the result on the instance. A failed reload leaves the gateway on its previous config. Gateway-level keys (`gateway.*`) are read only at startup and need a restart.

### Signed bundles

Gateways can refuse HTTP provider bundles that are not signed (`providers.signing`). To sign them:

1. Create a key pair with `goma config keygen` (the Goma Gateway CLI).
2. Set `GOMA_BUNDLE_SIGNING_KEY` on Goma Admin to the private key.
3. Put the public key in each gateway's `providers.signing.publicKey`. **Settings → Provider bundle signing** shows it.

Admin signs with the gateway CLI (`GOMA_GATEWAY_BINARY`, included in the Docker image), because the signature covers the bundle as the gateway's own types serialize it. Use a CLI from the same release as your gateways. When signing is configured but fails, the provider endpoint answers 503 rather than serve an unsigned bundle.

### Getting started steps

1. Create an **instance** in Goma Admin (a "default" instance is created automatically on first start)
2. Create or import routes and middlewares
3. Generate an **API key** (needed only for the HTTP provider)
4. Configure your gateway with the file or HTTP provider
5. The gateway starts receiving dynamic configuration

## Local Development

### Prerequisites

- Go 1.27+
- Node.js 22+ and npm
- PostgreSQL (or use `make dev` to start one in Docker)

### Setup

```bash
git clone https://github.com/jkaninda/goma-admin.git
cd goma-admin

cp .env.example .env          # edit with your local DB credentials

make dev                      # start PostgreSQL in Docker
make install                  # install frontend dependencies
make build-ui                 # build Vue 3 frontend
go run ./cmd                  # start the backend
```

The dashboard is available at `http://localhost:9000`.

## Configuration

### Database

| Variable | Description | Default |
|---|---|---|
| `GOMA_DB_HOST` | PostgreSQL host | `localhost` |
| `GOMA_DB_USER` | Database user | `goma` |
| `GOMA_DB_PASSWORD` | Database password | `goma` |
| `GOMA_DB_NAME` | Database name | `goma` |
| `GOMA_DB_PORT` | Database port | `5432` |
| `GOMA_DB_SSL_MODE` | SSL mode (`disable`, `require`) | `disable` |
| `GOMA_DB_URL` | Full database URL (overrides individual DB vars) | — |

### Server

| Variable | Description | Default |
|---|---|---|
| `GOMA_PORT` | HTTP server port | `9000` |
| `GOMA_ENVIRONMENT` | Environment (`development`, `production`) | `development` |
| `GOMA_LOG_LEVEL` | Log level (`debug`, `info`, `warn`, `error`) | `info` |
| `GOMA_ENABLE_DOCS` | Enable OpenAPI documentation | `true` |
| `GOMA_WEB_DIR` | Serve the dashboard from this directory instead of the copy embedded in the binary (development, or a customized build) | _(embedded)_ |
| `GOMA_PROVIDERS_DIR` | Directory for instance config output | `/etc/goma/providers` |
| `GOMA_BASE_URL` | Base URL for OAuth callbacks | `http://localhost:9000` |

### Security

| Variable | Description | Default |
|---|---|---|
| `GOMA_JWT_SECRET` | JWT signing secret (**change in production**) | `default-secret-key` |
| `GOMA_JWT_ISSUER` | JWT issuer claim | `goma-admin` |
| `GOMA_CORS_ALLOWED_ORIGINS` | CORS origins (comma-separated) | `*` |
| `GOMA_ADMIN_EMAIL` | Default admin email | `admin@example.com` |
| `GOMA_ADMIN_PASSWORD` | Default admin password | `Admin@1234` |

### Health Checker

| Variable | Description | Default |
|---|---|---|
| `GOMA_HEALTH_CHECK_ENABLED` | Enable background health polling | `true` |
| `GOMA_HEALTH_CHECK_INTERVAL` | Polling interval | `30s` |
| `GOMA_HEALTH_CHECK_TIMEOUT` | Health check timeout | `5s` |

### Docker Provider

| Variable | Description | Default |
|---|---|---|
| `GOMA_DOCKER_ENABLED` | Enable Docker provider | `true` |
| `GOMA_DOCKER_HOST` | Docker daemon socket | `unix:///var/run/docker.sock` |
| `GOMA_DOCKER_POLL_INTERVAL` | Container poll interval | `10s` |
| `GOMA_DOCKER_ENABLE_SWARM` | Enable Docker Swarm service discovery | `false` |

### Git Sync

| Variable | Description | Default |
|---|---|---|
| `GOMA_REPO_SYNC_ENABLED` | Enable Git repository sync | `true` |
| `GOMA_REPO_SYNC_INTERVAL` | Sync interval | `2m` |

When enabled, Goma Admin periodically syncs instance configurations to and from linked Git repositories. Configure repositories from the dashboard under **Repositories**.

### Gateway integration

| Variable | Description | Default |
|---|---|---|
| `GOMA_RELOAD_DEBOUNCE` | Wait this long after a change before calling a gateway's reload endpoint | `1s` |
| `GOMA_RELOAD_TIMEOUT` | Timeout of gateway reload, route health and monitoring requests | `30s` |
| `GOMA_BUNDLE_SIGNING_KEY` | Ed25519 private key (`goma config keygen`) that signs HTTP provider bundles; unset disables signing | — |
| `GOMA_GATEWAY_BINARY` | Goma Gateway CLI used to sign bundles | `goma` (`/usr/local/bin/goma-gateway` in the image) |

### Metrics History

| Variable | Description | Default |
|---|---|---|
| `GOMA_METRICS_HISTORY_ENABLED` | Sample metrics-enabled instances for the history charts | `true` |
| `GOMA_METRICS_HISTORY_INTERVAL` | Sampling interval | `1m` |
| `GOMA_METRICS_HISTORY_RETENTION` | How long samples are kept | `168h` |

### Encryption

| Variable | Description | Default |
|---|---|---|
| `GOMA_ENCRYPTION_KEY` | Key used to encrypt sensitive values at rest | Falls back to `GOMA_JWT_SECRET` |

Secrets (OAuth client secrets, metrics credentials, reload tokens, Redis URLs, repository credentials and webhook secrets) are encrypted before being stored in the database. If `GOMA_ENCRYPTION_KEY` is not set, the JWT secret is used as a fallback.

## Goma Gateway 1.x

Goma Admin targets **Goma Gateway v1.2.2**. The keys it accepts come from the gateway's own Go types: `internal/gomaconfig/schema.json` is generated from a gateway release by `internal/gomaconfig/gen/generate.sh`.

**Upgrading from 0.x.** Goma Gateway 1.0 removed or renamed several keys, for example `destination` → `target`, `disabled` → `enabled` (inverted), `blockCommonExploits` → `security.enableExploitProtection`, route-level `cors` → a `responseHeaders` middleware, and the `oauth` middleware → `oidc`. The gateway refuses these keys in its main config file but silently drops them from provider config, which is how Admin delivers it. Admin does not rewrite them: you upgrade your config yourself, following the [migration guide](https://jkaninda.github.io/goma-gateway/upgrade/v1.0).

- **Compatibility report.** Each instance has one (`GET /api/v1/instances/{id}/compatibility`). It lists every route and middleware the gateway would reject, partly ignore, or answer with 503, and names the replacement for each 0.x key.
- **Saving.** Saving a route or middleware fails on a removed key, an unknown (usually mistyped) key, a rule the gateway would reject, or a reference to an undefined middleware. Since Goma 1.1, a route with a misconfigured security middleware or an undefined middleware answers every request with 503.
- **Imports, Git sync and copying between instances.** These skip invalid items and report why. Unknown keys are reported as warnings.
- **Middlewares in use.** A middleware cannot be deleted or renamed while routes use it.

## Git Repositories

Instances linked to a repository with **auto-sync** import its `*.yaml` files whenever a new commit arrives: on the sync interval, on a manual sync, or on a push webhook.

- **Auth**: `token`, `basic` or `ssh`. SSH needs the private key and the host's `known_hosts` lines (`ssh-keyscan <host>`); host keys are always verified.
- **Webhooks**: `POST /api/v1/repositories/{id}/webhook`. A repository needs a webhook secret before webhooks are accepted. Send it as GitHub's `X-Hub-Signature-256`, Gitea's `X-Gitea-Signature`, GitLab's `X-Gitlab-Token`, or `X-Goma-Webhook-Token`.

## Roles

| Role | Can |
|---|---|
| `viewer` | Read instances, metrics, analytics and the audit log |
| `user` | Also edit routes and middlewares, import, sync, reload and roll back |
| `admin` | Also manage instances, repositories, gateway config, users, API keys and OAuth |

## Docker Labels Reference

### Single-Route Configuration

A container exposing **one route** can use flat `goma.*` labels.

```yaml
services:
  api-service:
    image: your-api:latest
    labels:
      # Core
      - "goma.enable=true"
      - "goma.name=api"
      - "goma.path=/api"
      - "goma.port=8000"
      - "goma.rewrite=/"
      - "goma.priority=100"

      # Hosts & Methods
      - "goma.hosts=api.example.com,api.local"
      - "goma.methods=GET,POST,PUT,DELETE"

      # Health Check
      - "goma.health_check.path=/health"
      - "goma.health_check.interval=30s"
      - "goma.health_check.timeout=5s"
      - "goma.health_check.healthy_statuses=200,204"

      # Security
      - "goma.security.forward_host_headers=true"
      - "goma.security.enable_exploit_protection=true"
      - "goma.security.tls.insecure_skip_verify=false"

      # Features
      - "goma.middlewares=jwt-auth,rate-limit"
      - "goma.disable_metrics=false"
```

### Multi-Route Configuration

If a container exposes **multiple ports or paths**, use the `goma.routes.{routeName}.*` pattern.

```yaml
services:
  multi-service:
    image: your-service:latest
    labels:
      - "goma.enable=true"

      # Route: API
      - "goma.routes.api.path=/api"
      - "goma.routes.api.port=8000"
      - "goma.routes.api.methods=GET,POST,PUT,DELETE"
      - "goma.routes.api.health_check.path=/health"
      - "goma.routes.api.health_check.interval=30s"
      - "goma.routes.api.security.forward_host_headers=true"

      # Route: Metrics
      - "goma.routes.metrics.path=/metrics"
      - "goma.routes.metrics.port=9090"
      - "goma.routes.metrics.methods=GET"
      - "goma.routes.metrics.disable_metrics=true"

      # Route: Admin
      - "goma.routes.admin.path=/admin"
      - "goma.routes.admin.port=8081"
      - "goma.routes.admin.hosts=admin.example.com"
      - "goma.routes.admin.security.enable_exploit_protection=true"
```

### Label Reference

#### Core

| Label | Description | Example |
|---|---|---|
| `goma.enable` | Enable route discovery | `true` |
| `goma.name` | Route name | `api` |
| `goma.path` | Public route path | `/api` |
| `goma.port` | Container port | `8080` |
| `goma.scheme` | Target scheme | `http` |
| `goma.rewrite` | Rewrite path | `/` |
| `goma.priority` | Route priority | `100` |
| `goma.enabled` | Enable/disable route | `true` |

#### Hosts & Methods

| Label | Description |
|---|---|
| `goma.hosts` | Allowed hostnames (comma-separated) |
| `goma.methods` | Allowed HTTP methods (comma-separated) |

#### Health Check

| Label | Description |
|---|---|
| `goma.health_check.path` | Health endpoint |
| `goma.health_check.interval` | Check interval |
| `goma.health_check.timeout` | Timeout |
| `goma.health_check.healthy_statuses` | Valid HTTP statuses |

#### Security

| Label | Description |
|---|---|
| `goma.security.forward_host_headers` | Forward original Host header |
| `goma.security.enable_exploit_protection` | Enable exploit protection |
| `goma.security.tls.insecure_skip_verify` | Skip TLS verification |

#### Features

| Label | Description |
|---|---|
| `goma.middlewares` | Attached middlewares (comma-separated) |
| `goma.disable_metrics` | Disable metrics for route |

#### Multi-Route Pattern

| Pattern | Description |
|---|---|
| `goma.routes.{name}.path` | Route path |
| `goma.routes.{name}.port` | Route port |
| `goma.routes.{name}.scheme` | Route scheme |
| `goma.routes.{name}.methods` | Allowed methods |
| `goma.routes.{name}.hosts` | Hosts |
| `goma.routes.{name}.health_check.*` | Health check |
| `goma.routes.{name}.security.*` | Security options |

## Contributing

Contributions are welcome! This project is in active development and needs help with:

- UI/UX improvements
- Test coverage
- Documentation
- Bug fixes
- New features

## Related Projects

- **[Goma Gateway](https://github.com/jkaninda/goma-gateway)** — Cloud-native API Gateway
- **[Goma HTTP Provider](https://github.com/jkaninda/goma-http-provider)** — HTTP provider specification
- **[Okapi](https://github.com/jkaninda/okapi)** — Go web framework

## License

This project is licensed under the MIT License — see the [LICENSE](LICENSE) file for details.

## Support

- Email: meAtjkaninda.dev
- LinkedIn: [LinkedIn](https://www.linkedin.com/in/jkaninda)

---

Copyright 2026 **Jonas Kaninda**
