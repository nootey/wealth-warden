# Self-hosting with Docker

This guide will help you setup, update, and maintain your self-hosted application with Docker Compose. 
Docker Compose is the recommended way to self-host the app.

## Setup

Follow the guide below to get your app running.

### Install Docker

- Install Docker Engine by following the guide
- Start the Docker service on your machine

### Configure your environment

The stack reads one file: `.env` next to `docker-compose.yaml`. Copy it from `.env.example`.
It configures Compose (ports, the proxy network and Grafana) and the app (release mode, the domain, CORS, the database, Redis, sessions, the mailer and the seed users).

Compose passes `.env` to the `migrate` and `api` containers. It then sets the values that only work inside Docker: the database, Redis and Tempo hosts, and the API's host and port.

> ⚠️ **Warning:** With the example values, the app runs on default credentials. That is not safe.

These `.env` values control how Docker publishes the app:

| Variable | Default | Description |
|----------|---------|-------------|
| `WEB_CLIENT_PORT` | `5000` | Host port of the app. |
| `GRAFANA_PORT` | `3000` | Host port of Grafana. |
| `WEB_CLIENT_BIND` | `127.0.0.1` | Host address of the app port. `127.0.0.1` keeps it on this machine. `0.0.0.0` opens it to your network. |
| `GRAFANA_BIND` | `127.0.0.1` | Host address of the Grafana port, like `WEB_CLIENT_BIND`. |
| `PROXY_NETWORK` | `wealth-warden-proxy` | Network the client and Grafana join. See [Run behind a reverse proxy](#run-behind-a-reverse-proxy). |
| `PROXY_EXTERNAL` | `false` | `true` when `PROXY_NETWORK` is the existing network of your reverse proxy. |

### Images

`docker-compose.yaml` pulls the published images, `nootey/wealth-warden` and `nootey/wealth-warden-client`.
Each release builds them for amd64 and arm64, so the same file runs on a server and on an ARM board.
`docker-compose.build.yaml` builds them from source instead.

Each `make docker-*` command pulls the latest published images, so `make docker-up` also updates the app.
The observability images use fixed versions, so a pull does not update them.
To update one, change its tag in `docker-compose.yaml`.
To build from source instead, add `build=1`, for example `make docker-up build=1`.

### Migrations

The `migrate` service runs `migrate up` before the API starts.
Each start applies new migrations, so the first start also creates the schema.

### Log folder

The app runs as a user with the fixed id `1000`, not as root. It writes its log to the `logs/` folder on the host.
The `logs-owner` service gives that folder to user `1000` before each start, also when an older version wrote it as root.

If you keep your own `docker-compose.yaml` from an older version, add the `logs-owner` service, or run this once in the folder of `docker-compose.yaml` before you update:

```sh
sudo chown -R 1000:1000 logs
```

Without it, the `migrate` service stops with `permission denied` and the API does not start. The older version can still write to the folder after this step.

## Run the stack

`docker-compose.yaml` holds the app and the observability stack (Prometheus, Tempo, Loki, Alloy and Grafana).
To start all services, use:

```sh
make docker-up
```

The app is then available at `http://localhost:<WEB_CLIENT_PORT>`, and Grafana at `http://localhost:<GRAFANA_PORT>`.
Both ports listen on `127.0.0.1` only. To reach them from other devices, set `WEB_CLIENT_BIND` and `GRAFANA_BIND` to `0.0.0.0`.
The traffic is then plain HTTP, so keep `RELEASE=false`.

To restart or stop all services, use:

```sh
make docker-restart
make docker-down
```

Without make, the same stack is:

```sh
docker compose up -d
```

To build from source instead, add the build overlay:

```sh
docker compose -f ./docker-compose.yaml -f ./docker-compose.build.yaml up -d --build
```

To spin up just the db component, you can use:

```sh
docker compose up -d db
```

## Run behind a reverse proxy

For a host that already runs a reverse proxy, such as Caddy, on a Docker network. The proxy serves HTTPS.

Set these values in `.env`. The network must already exist.

```sh
PROXY_NETWORK=<network of your proxy>
PROXY_EXTERNAL=true
```

The client and Grafana join that network, and the proxy reaches them by container name:

- the app: `wealth-warden-client-1:80`
- Grafana: `wealth-warden-grafana-1:3000`

The database, Redis and the API stay on the stack's private network. The host ports stay on `127.0.0.1`, so other devices come in only through the proxy.

With HTTPS in front, turn on release mode in `.env`. Release mode sends cookies only over HTTPS, checks CORS, and builds `https` links. It needs these values:

```sh
RELEASE=true
WEB_CLIENT_DOMAIN=<your domain>
CORS_ALLOWED_ORIGINS=https://<your domain>
REDIS_PASSWORD=<a strong password>
```

Start the stack with `make docker-up`, as above.

## Deploy without the source code

A host that only runs the published images needs these files from the repository, in one folder:

- `docker-compose.yaml`
- `.env`
- `config/docker/` (Prometheus rules, Tempo, Loki, Alloy and Grafana)

Start or update the stack from that folder:

```sh
docker compose pull
docker compose up -d
```

The `name:` line in `docker-compose.yaml` sets the project name, and the project name prefixes the volumes. A new name starts with empty volumes.

## Seed the database

The seed data is generated in Go code. There are no SQL seed files. Both flows below use
the `migrate` service, because that service holds the app binary.

To drop the database, run migrations, and seed in one step, override the migrate command:

```sh
# Types: fresh-seed-basic (minimal), fresh-seed-full (more data)
docker compose run --rm migrate migrate fresh-seed-basic
```

To seed a database that already has the schema, run the `seed` subcommand:

```sh
# Types: basic, full, bulk, individual
docker compose run --rm migrate seed basic
```

The Makefile wraps both flows:

```sh
make docker-migrate-fresh                   # drop + migrate + basic seed
make docker-migrate-fresh seed=full         # drop + migrate + full seed
make docker-seed                            # basic seed on an existing schema
make docker-seed-bulk users=1000            # bulk seed with N users
```

Seed credentials come from the `SEED_*` values in `.env` (see `.env.example`).
Set `SEED_SUPER_ADMIN_PASSWORD` before the first seed. Without it, the seed stops and creates nothing. Release mode does not accept `password`.
If the admin already exists, the seed does not need the value.

## Observability

The observability stack (Prometheus, Tempo, Loki, Alloy and Grafana) is included by default.
Grafana is available at `http://localhost:<GRAFANA_PORT>`, or through your reverse proxy.
Make sure to set `GRAFANA_PASSWORD` in your `.env` file before deploying publicly.

For local development, `make run` starts only the observability services, then runs the server on your host.
Prometheus then scrapes the server at `host.docker.internal:2000`, and the server sends traces to Tempo on `localhost:4317`.
`make observe` starts only the observability services.
