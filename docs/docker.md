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

## Receipt scanning

Receipt scanning is optional. It needs a provider, a separate service that reads the photos. The only supported provider is [invoicr](https://github.com/xBlaz3kx/invoicr).

1. Set `ENCRYPTION_KEY` in `.env`. Create it with `openssl rand -base64 32`. It encrypts the API keys that users save. If you change it, users must enter their keys again.
2. Set `RECEIPT_SCANNING_WEBHOOK_SECRET` in `.env`. Create it with `echo "whsec_$(openssl rand -base64 32)"`. Restart the stack.
3. In invoicr, add the channel below to `channels.yaml` and give its container the same secret. Restart invoicr.
4. Open Backoffice > Features as an admin. Under **Service settings**, pick invoicr as the provider and save its URL. Then turn **Receipt scanning** on for all or chosen users. If invoicr runs on the same host, use `http://host.docker.internal:8080`.
5. Each user opens Settings > Receipt scanning, enters an API key with the `extract` permission and turns scanning on. **Test connection** checks the URL, the key and the channel.

```yaml
channels:
  - id: ww                 # the app asks for this id
    type: webhook
    webhook:
      url: https://<your domain>/api/receipt-scans/webhook
      secret_env: RECEIPT_SCANNING_WEBHOOK_SECRET
```

invoicr sends the result to this URL when a receipt is read. It must reach the client container, so without a domain use an address that the invoicr container can open.
`channels test ww` in the invoicr container sends an invented result. HTTP 503 means that the URL and the secret are right, because no scan has that job. HTTP 401 means that the secrets are different or that a clock is wrong.
If a webhook is lost, the app looks for the result 15 minutes after it sent the photo.

On Linux, a container cannot reach a port that is published on `127.0.0.1`. Publish the invoicr port on an address that the API container can reach, such as the Docker bridge (`172.17.0.1`), and keep it closed to the internet.

The photos are in the `receipt_scans` volume. A database backup does not contain them.

A nightly job deletes the photos of confirmed scans, and all rejected and failed scans, after 14 days. Each user can change the period in Settings > Receipt scanning; 0 keeps everything.

## Vehicle valuations

Vehicle valuations are optional. A nightly job sets the balance of each car account to its market price, minus a deduction. The only supported provider is [car-price-estimator](https://github.com/nootey/car-price-estimator).

1. Set `ENCRYPTION_KEY` in `.env`, as for receipt scanning.
2. Set `VEHICLE_VALUATIONS_WEBHOOK_SECRET` in `.env`. Create it with `echo "whsec_$(openssl rand -base64 32)"`. Restart the stack.
3. In car-price-estimator, add the channel below to `delivery/channels.yaml` and set `WW_WEBHOOK_SECRET` to the same secret. Restart it.
4. Open Backoffice > Features as an admin. Under **Service settings**, save the URL of the provider. Then turn **Vehicle valuations** on for all or chosen users. If the provider runs on the same host, use `http://host.docker.internal:9000`.
5. Each user opens Settings > Vehicle valuations, enters an API key with the `create` and `read` scopes and turns the sync on. **Test connection** checks the URL, the key and the channel.
6. Each user adds the make, model, year and kilometres to a car account. Without them, the sync of that car stays off.

```yaml
channels:
  - id: ww                 # the app asks for this id
    type: webhook
    settings:
      url: https://<your domain>/api/vehicle-valuations/webhook
      secret_env: WW_WEBHOOK_SECRET
```

If a webhook is lost, the app looks for the price 15 minutes after it asked for it.
The deduction is 5% by default. Each user can change it in Settings > Vehicle valuations.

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
