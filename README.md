# Expense Tracker API

A small REST API for tracking income and expenses, built with Go (`net/http`) and MySQL.

## Features

- Create, list, view, update and delete transactions (income or expense)
- Filter the list by type (`?type=income` or `?type=expense`)
- Summary of total income, total expense and balance
- API docs for the endpoints with Swagger UI at `/docs`

Amounts are stored as integer **cents** (`1250` means `12.50`) to avoid rounding errors.

## Requirements

- Go 1.22 or newer
- Docker Desktop (for MySQL)
- `make` (optional, for the shortcuts below)

## Getting started

```bash
# 1. create your env file and fill in the values
cp .env.example .env

# 2. start MySQL (the table is created on first start)
make db-up

# 3. run the API
make run
```

Example `.env`:

```env
APP_PORT=8080

DB_HOST=127.0.0.1
DB_PORT=3306
DB_USER=tracker
DB_PASSWORD=tracker_pass
DB_NAME=expense_tracker
DB_ROOT_PASSWORD=root_pass
```

Check that it works:

```bash
curl localhost:8080/health
```

Then open the API docs at <http://localhost:8080/docs>.

## Make commands

| Command | What it does |
|---|---|
| `make run` | Run the API |
| `make build` | Build a binary to `bin/app` |
| `make check` | Compile and run `go vet` |
| `make tidy` | Clean up `go.mod` |
| `make db-up` / `make db-down` | Start / stop MySQL |
| `make db-reset` | Delete all DB data and recreate it |
| `make help` | List all commands |

## API

| Method | Path | Description |
|---|---|---|
| GET | `/health` | Server and database check |
| POST | `/transactions` | Create a transaction |
| GET | `/transactions` | List transactions (optional `?type=`) |
| GET | `/transactions/{id}` | Get one transaction |
| PUT | `/transactions/{id}` | Update a transaction |
| DELETE | `/transactions/{id}` | Delete a transaction |
| GET | `/transactions/summary` | Total income, total expense, balance |


## Project structure

```
cmd/api/                       entry point: wiring only (main.go)
docs/                          openapi.yaml, index.html, docs.go (embeds them)
migrations/                    SQL that creates the table
internal/
  configuration/               reads environment variables
  domain/                      the data side
    datasources/               MySQL connection
    entities/                  types and errors (Transaction, Input, Summary, ...)
    repositories/              SQL only
  src/                         the application side
    services/                  business rules (validation, balance)
    gateways/                  HTTP: routes (route.go) and handlers
    middlewares/               request logger
    httpx/                     JSON response helpers
```

Each layer only calls the one below it:

```
gateways (HTTP)  ->  services (rules)  ->  repositories (SQL)  ->  MySQL
```

The layers talk through small interfaces declared by the layer that uses them
(for example, `services` declares what it needs from a repository).
Only `main.go` knows the concrete types and connects them.

## API docs

The endpoints are described in `docs/openapi.yaml` and shown with Swagger UI at `/docs`.

If you change an endpoint, update that file and restart the server.
