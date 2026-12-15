# Expense Tracker API

A small REST API for tracking income and expenses, built with Go (`net/http`) and MySQL.

## Features

- Register and log in (JWT access token + refresh token)
- Create, list, view, update and delete transactions (income or expense)
- Every user only sees their own transactions
- Filter the list by type (`?type=income` or `?type=expense`) or by category
- Categories: built-in ones for everyone, plus your own custom ones
- Summary of total income, total expense and balance
- API docs for the endpoints with Swagger UI at `/docs`

Amounts are stored as integer **cents** (`1250` means `12.50`) to avoid rounding errors.

Every transaction has a `date`: the calendar day it belongs to (`YYYY-MM-DD`), chosen by the client. It has no time and no time zone, so the client sends the user's own local day. `created_at` is only the moment the row was recorded (UTC). The list is ordered by `date`, newest first.

`GET /transactions` returns one page: `{items, page, size, total, total_pages, is_first, is_last}`. Pages start at 0. Query: `page` (default 0), `size` (default 20, max 100), `sort=date|amount` (default `date`), `order=asc|desc` (default `desc`), plus `type`, `category_id` and a day range `from` / `to` (`YYYY-MM-DD`, both days included, each optional), and a search text `keyword` (looks in the note and the category name, not case-sensitive). When rows tie, the most recently recorded comes first.

### Categories

Every transaction has a category of its own type (income or expense). Built-in categories are shared by everyone, and you can add your own. Deleting a category that has transactions archives it instead of removing it, and it can be restored.

## Requirements

- Go 1.22 or newer
- Docker Desktop (for MySQL)
- [golang-migrate](https://github.com/golang-migrate/migrate) CLI (`brew install golang-migrate`)
- `make` (optional, for the shortcuts below)

## Getting started

```bash
# 1. create your env file and fill in the values
cp .env.example .env

# 2. start MySQL
make db-up

# 3. create the tables
make migrate-up

# 4. run the API
make run

# 5. (optional) add demo users and transactions, see "Demo data" below
make db-seed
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

# signs the access tokens, at least 32 characters: openssl rand -hex 32
JWT_SECRET=put-a-long-random-value-here
# Go durations: 15m, 24h, 168h
ACCESS_TOKEN_TTL=15m
REFRESH_TOKEN_TTL=168h
```

The server will not start if `JWT_SECRET` is shorter than 32 characters.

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
| `make test` | Run the unit tests |
| `make test-cover` | Run the unit tests and show coverage per function |
| `make test-integration` | Run the integration tests (needs Docker running) |
| `make tidy` | Clean up `go.mod` |
| `make db-up` / `make db-down` | Start / stop MySQL |
| `make db-reset` | Delete all DB data, recreate it and apply migrations |
| `make db-seed` | Add demo users and transactions (empty database only) |
| `make migrate-up` | Apply new migrations |
| `make migrate-down` | Undo the last migration |
| `make migrate-version` | Show the current migration version |
| `make help` | List all commands |

## API

Send the access token as `Authorization: Bearer <access_token>` on every route marked "token".

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/health` | public | Server and database check |
| POST | `/auth/register` | public | Create an account |
| POST | `/auth/login` | public | Get an access token and a refresh token |
| POST | `/auth/refresh` | public | Swap a refresh token for a new pair |
| POST | `/auth/logout` | public | Revoke a refresh token |
| POST | `/transactions` | token | Create a transaction |
| GET | `/transactions` | token | List your transactions, one page at a time (see below) |
| GET | `/transactions/{id}` | token | Get one transaction |
| PUT | `/transactions/{id}` | token | Update a transaction |
| DELETE | `/transactions/{id}` | token | Delete a transaction |
| GET | `/transactions/summary` | token | Total income, total expense, balance, and a breakdown per category (optional `?from=` and `?to=`) |
| GET | `/categories` | token | List built-in and your own categories (`?type=`, `?include_archived=true`) |
| POST | `/categories` | token | Create a custom category |
| PATCH | `/categories/{id}` | token | Rename a custom category |
| DELETE | `/categories/{id}` | token | Delete a custom category (archived instead if it is used) |
| POST | `/categories/{id}/restore` | token | Bring an archived category back |

Errors look like `{"error": "message"}`. A transaction that belongs to someone else returns `404`.

### How login works

- **Access token**: a short-lived JWT (15 minutes by default). Send it on every API call.
- **Refresh token**: a random string, valid for 7 days by default. Use it only to get a new pair.
- Each refresh **replaces** the refresh token, so an old one stops working.
- Logout revokes the refresh token. The access token still works until it expires.

Passwords: 8 to 72 characters, English letters, numbers and symbols only.

## API docs

The endpoints are described in `docs/openapi.yaml` and shown with Swagger UI at `/docs`.
Use the **Authorize** button to paste an access token, then try the transaction endpoints.

If you change an endpoint, update that file and restart the server.

## Project structure

```
.
├── cmd/
│   ├── api/                  main entry point: reads config, connects, starts server
│   └── seed/                 adds seed-demo data to an empty database
├── docs/                     openapi.yaml, index.html, docs.go (embeds them)
├── migrations/               numbered SQL files (NNN_name.up.sql / .down.sql)
├── test/
│   └── integration/          integration tests (real MySQL in a Docker container)
├── test-spec/                test specifications (defined as TSL[Category-Partition] method)
│   ├── unit/
│   └── integration/
└── internal/
    ├── app/                  builds the HTTP handler: repositories -> services -> gateway
    ├── configuration/        reads environment variables
    ├── domain/               Data side
    │   ├── datasources/      MySQL connection
    │   ├── entities/         types and errors (Transaction, User, TokenPair, ...)
    │   └── repositories/     SQL only (transactions, users, refresh tokens)
    └── src/                  Application side
        ├── services/         business rules (validation, balance, login, tokens)
        ├── gateways/         HTTP: routes (route.go) and handlers
        ├── middlewares/      request logger, JWT auth
        └── httpx/            JSON request and response helpers
```

The layers talk through small interfaces declared by the layer that uses them
(for example, `services` declares what it needs from a repository).
Interface is defined under caller's side, not the provider's side.

Only `internal/app` knows the concrete types and connects them (`main.go` and the integration tests both call it).

## Testing

```bash
make test               # unit tests
make test-cover         # test and show the coverage of every function
make test-integration   # integration tests (needs Docker running)
```

| Kind | Where | What it checks |
|---|---|---|
| Unit | `internal/src/services/` | business rules, with fake repositories |
| Integration: database | `test/integration/*_repository_test.go` | the real SQL on a real MySQL 8.4 |
| Integration: API | `test/integration/api_*_test.go` | real HTTP requests to the whole app, including invalid input, missing or bad tokens, and other users' records |

- Integration tests start a throwaway MySQL container and remove it when they finish. They never touch the development database, and are isolated from it.
- They have the build tag `integration`, so `make test` skips them.

#### Test Cases Definition 
- Applied TSL (Test Specification Language) written with the Category-Partition method (categories,choices and the `[error]`, `[single]`, `[if]` constraints). 
- A test name carries its case ID, for example `TestValidate/N4_note_256_characters` or `TestAPI_Guard_BadHeaders/T7_OtherSecret`.
- TSL files are stored under `test-spec/` with subdirectories for `unit/` and `integration/`.


Run one test while working:

```bash
go test ./internal/src/services/ -run TestValidate -v
go test -tags=integration -count=1 ./test/integration/ -run TestAPI_Guard -v
```

## Database migrations

Tables are created by [golang-migrate](https://github.com/golang-migrate/migrate), which remembers
which files already ran, so existing data is kept when a new migration is added.

To change the database, add two files with the next number, then run `make migrate-up`:

```
migrations/005_something.up.sql      the change
migrations/005_something.down.sql    how to undo it
```

Never edit a migration that has already been applied. Add a new one instead.

All times are stored in UTC, in `DATETIME` columns (Initially stored as TIMESTAMP, but updated later to avoid the Y2038 problem).
The connection string sets every connection to UTC, and new rows get their `created_at` from
`UTC_TIMESTAMP()`. Use `UTC_TIMESTAMP()` instead of `NOW()` in your own SQL.

## Demo data

```bash
make db-reset    # empty database with the tables
make db-seed     # add the demo data
```

`make db-seed` runs `cmd/seed`, which creates the users and transactions through the real
services (so passwords are hashed and values are validated as in the API). It refuses to run
if the database already has users, so real data is never touched. Logins:

| Email | Password |
|---|---|
| `alice@example.com` | `password123` |
| `bob@example.com` | `password123` |
| `me@example.com` | `my-password-123!` (the example user of the Swagger docs) |
