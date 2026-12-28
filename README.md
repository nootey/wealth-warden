<div align="center">

# Wealth Warden

**See where your money goes and what you are worth. All on your own server.**

[Quick start](#quick-start) · [Features](#features) · [Docker guide](docs/docker.md) · [Local development](#local-development)

</div>

![Dashboard](docs/images/dash.png)

<table>
  <tr>
    <td><img src="docs/images/accounts.png" /></td>
    <td><img src="docs/images/analytics.png" /></td>
  </tr>
  <tr>
    <td><img src="docs/images/goals.png" /></td>
    <td><img src="docs/images/investments.png" /></td>
  </tr>
</table>

## Why Wealth Warden

It started as my personal Excel spreadsheet. After years of manual updates, the sheet became too complex to maintain. Wealth Warden keeps the simple, spreadsheet-like way of tracking, and adds automation and charts.

## Features

- **Every account in one place.** Track income, expenses and transfers across all your accounts.
- **Goals that fund themselves.** Set a target and a monthly amount, and the app moves the money for you.
- **Live investment prices.** Follow stocks, ETFs and crypto, with prices that sync automatically.
- **Your year at a glance.** See cash flow, categories and net worth over time, and get a Year in Review.
- **Less typing.** Save recurring transactions as templates and run them on a schedule.
- **Your currency.** Pick a default currency per user. Exchange rates are cached.
- **Know what happened.** Get in-app alerts for automated jobs and price moves.

See sample output, made with demo data: a [Year in Review](docs/examples/year-in-review.pdf) (PDF) and a [category report](docs/examples/category-report.xlsx) (Excel).

## Quick start

You need Docker and make.

```sh
git clone https://github.com/nootey/wealth-warden.git
cd wealth-warden
cp .env.example .env    # change the default passwords
make docker-up
make docker-seed        # first start only: creates the admin user
```

Open http://localhost:5000 and sign in with the `SEED_SUPER_ADMIN_*` values from `.env`.

See the [Docker guide](docs/docker.md) for updates, HTTPS and a reverse proxy.

## Local development

The instructions below are for anyone that wants to run the app locally.

### Requirements
- Go 1.27.5+
- Node 22.18+ or 24.11+
- PostgreSQL 19
- Redis 7+
- Docker (`make run` starts the observability stack with Docker Compose)

### Getting started

Create the configuration files from their examples and edit them
- `./.env.example` -> `./.env` (the server and Docker Compose both read it)
- `./client/.env.example` -> `./client/.env` (optional, defaults work for local dev)

Run the migrations and seeders, then start the server and the client

```sh
make migrate-fresh
make run
cd client && pnpm install && pnpm run dev
```

See [docs/database.md](./docs/database.md) for migrations and seeders.

By default, the app will be available at http://localhost:5000

## Current limits

- **Currencies:** multi-currency works for investment accounts only.
- **Permissions:** support is limited.
- **Speed:** large amounts of data can be slow.

## Documentation

- [Docker](docs/docker.md): setup, updates, reverse proxy and observability
- [Database](docs/database.md): migrations and seeders
- [Load tests](docs/k6.md): k6 scripts
- [Mutation tests](docs/mutation-testing.md): how to run them

## License

[MIT](LICENSE)
