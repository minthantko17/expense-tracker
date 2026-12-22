# API endpoints: contract and TSL (Category-Partition)

Source: internal/src/gateways/*.go, internal/src/middlewares/auth.go, internal/src/httpx/*.go, internal/app/app.go
Same notation as the other specs (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

Integration spec: the tests send real HTTP requests to the real handler (`app.NewHandler`) on a real MySQL 8.4 (throwaway container). Nothing is faked: handler, middleware, service, repository and SQL all run.

In this spec, the **caller** is the user who sends the request (logged in with a valid access token unless a frame says otherwise), and **another user** is a second user who owns some transactions and categories, to prove the caller cannot reach them.

This spec checks:
- the right **status code and JSON body** for each case
- the **wiring**: every protected route is really protected, and each error from a lower layer becomes the right status
- a user cannot reach **another user's data** through the API

## 0. Test setup

| Need | How |
|---|---|
| Real MySQL 8.4 | The same `TestMain` as the repository tests |
| The app | `app.NewHandler(testDB, cfg)` built once in `TestMain`, shared by all tests |
| Requests | `httptest.NewRecorder()` and `handler.ServeHTTP(...)`. No network port. A small helper `do(t, method, path, token, body)` sends a request and returns status, headers and body |
| Empty tables for every test | `resetTables(t)` |
| A user who can log in | `seedLoginUser(t, email)`: inserts the user with plain SQL, using a password hash made with `bcrypt.MinCost` (made once, so it is fast). The password is always `password123` |
| A valid access token | `loginToken(t, email)`: calls `POST /auth/login` through the API and returns the access token |
| Transactions in a given state | `seedTransaction(...)` (plain SQL), or `POST /transactions` when the test is about that route |
| A second app with another JWT secret | Built once in `TestMain`. A token from it must be refused by the main app |
| A third app whose access tokens are already expired | Built once in `TestMain` with a negative `AccessTokenTTL`, so no clock and no sleeping |

Why users are seeded and not registered through the API: registering hashes the password with the production bcrypt cost (about 0.1 to 0.3 seconds). Only the register tests pay that cost.

Rules that hold for every frame:
- every error response has the body `{"error": "<message>"}` and the header `Content-Type: application/json`
- a rejected request does not change the database

---

## 1. Rules (status codes)

### Error mapping (the gateway)

| Error from a lower layer | Status | Message |
|---|---|---|
| bad JSON, unknown field, invalid id in the path | 400 | `invalid json body` / `invalid id` |
| a query value that is not a number (`category_id`, `page`, `size`) | 400 | `invalid category_id` / `invalid page` / `invalid size` |
| validation error from a service | 400 | the service's message |
| `ErrInvalidCredentials` | 401 | `invalid email or password` |
| `ErrInvalidToken` | 401 | `invalid or expired token` |
| `ErrEmailTaken` | 409 | `email already registered` |
| `ErrNotFound` | 404 | `transaction not found` |
| `ErrCategoryNotFound` (no such category, or it belongs to another user) | 404 | `category not found` |
| `ErrSystemCategory` (a built-in category cannot be changed) | 403 | `system category cannot be modified` |
| `ErrCategoryNameTaken` | 409 | `category name already in use` |
| `ErrCategoryArchived` | 409 | `category is archived` |
| `ErrCategoryLimit` | 422 | `category limit reached` |
| anything else | 500 | `internal server error` (details only in the log) |

### Auth guard (the middleware)

Every `/transactions` and `/categories` route needs the header `Authorization: Bearer <access token>`. Otherwise return 401, with the header `WWW-Authenticate: Bearer`. The message is `missing or malformed Authorization header` when the header is absent, is not `Bearer <something>`, or has an empty token. It is `invalid or expired token` when the token is not accepted. `/health`, `/docs` and `/auth/*` need no token.

### Routes

| Route | Success |
|---|---|
| `GET /health` | 200 `{"status":"ok"}` |
| `POST /auth/register` | 201 the user (`id`, `email`, `created_at`). **Never** the password or its hash |
| `POST /auth/login` | 200 `{access_token, refresh_token, expires_in}` |
| `POST /auth/refresh` | 200 a new token pair. The old refresh token stops working |
| `POST /auth/logout` | 204, no body. An unknown token is also 204 |
| `POST /transactions` | 201 the saved transaction, with its `date` (`YYYY-MM-DD`, required) and its `category` (`id`, `name`, `is_archived`). The owner is always the caller |
| `GET /transactions?type=&category_id=&from=&to=&keyword=&page=&size=&sort=&order=` | 200 one page: `{items, page, size, total, total_pages, is_first, is_last}` (`items` is `[]` when empty), the caller's own transactions only. Default: page 1 (pages count from 1), size 20, newest day first |
| `GET /transactions/{id}` | 200 the transaction |
| `PUT /transactions/{id}` | 200 the changed transaction |
| `DELETE /transactions/{id}` | 204, no body |
| `GET /transactions/summary?from=&to=` | 200 `{total_income, total_expense, balance, by_category}` (balance = income - expense). `by_category` is a list of `{id, name, type, is_archived, total, count}`, one for each category that has transactions in the range (`[]` when none) |
| `GET /transactions/export?type=&category_id=&from=&to=&keyword=&sort=&order=` | 200 a CSV file (`text/csv; charset=utf-8`, `Content-Disposition: attachment; filename="transactions-<UTC date>.csv"`, `Cache-Control: no-store`). It starts with a UTF-8 BOM, then the header row `date,type,category,amount,note`, then one line for every transaction of the caller that matches the filters (the same filters and the same messages as the list; `page` and `size` are ignored). The amount is a decimal number (`12.50`). A text that starts with `=`, `+`, `-`, `@`, a tab or a carriage return gets a `'` in front. No row gives the header row only. More than 100,000 matching rows is a 400 `too many rows to export (max 100000), narrow the filters` |
| `GET /categories?type=&include_archived=` | 200 a list: the built-in categories first, then the caller's own. Archived ones only with `include_archived=true`. Never an `user_id` field |
| `POST /categories` | 201 the category. The owner is always the caller. If the caller has an archived category with that name and type, it is restored instead (same id) |
| `PATCH /categories/{id}` | 200 the renamed category (only `name` is accepted) |
| `DELETE /categories/{id}` | 200 `{"result":"deleted"}`, or `{"result":"archived"}` when transactions still use it |
| `POST /categories/{id}/restore` | 200 the restored category |

A transaction or category of another user is the same as one that does not exist: 404.

### Not tested here

- `/docs` and `/docs/openapi.yaml` (static files)
- The request logger middleware
- `/health` when the database is down
- A request body over 1 MB
- Two requests at the same moment
- The rules inside the services and repositories. The API tests use one or two examples per rule only to prove the wiring.

---

## 2. TSL per endpoint

### 2.1 POST /auth/register (6 frames)

```
Parameter: Request body
  Category: Email
    E1  a new valid email                                      [property emailOk]
    E2  an email that is already registered                    [error]  -> 409 "email already registered"
    E3  the same email with other letter case                  [error] [single]  -> 409 "email already registered"
    E4  not an email, e.g. "not-an-email"                      [error]  -> 400 "email is not valid"
  Category: Password
    P1  valid (8 to 72 visible characters)                     [if emailOk]
    P2  too short, e.g. 7 characters                           [error] [if emailOk]  -> 400 "password must be at least 8 characters"
  Category: Body
    B1  not JSON, e.g. "{{"                                    [error] [single]  -> 400 "invalid json body"
```

Extra checks:
- **E1 x P1:** 201; the body has `id`, `email`, `created_at` and **no** password or hash field; logging in with this email and password works afterwards.

Frames: E1xP1, E2, E3, E4, P2, B1 = **6**

### 2.2 POST /auth/login (4 frames)

```
Parameter: Credentials
  Category: Match
    M1  the right email and password                           [property matches]
    M2  the right email, wrong password                        [error]  -> 401 "invalid email or password"
    M3  an email nobody registered                             [error]  -> 401 "invalid email or password"  (same status and message as M2)
    M4  the right email, typed with capital letters and spaces around it    [single] [if matches]
```

Extra checks:
- **M1, M4:** 200; `access_token` and `refresh_token` are not empty; the access token works on `GET /transactions`.

Frames: **4**

### 2.3 POST /auth/refresh (4 frames)

```
Parameter: Refresh token in the body
  Category: State
    R1  a valid refresh token                                  [property valid]
    R2  one that was already used for a refresh                [error]  -> 401 "invalid or expired token"
    R3  a string nobody issued                                 [error]  -> 401 "invalid or expired token"
    R4  empty (the field is missing)                           [error] [single]  -> 401 "invalid or expired token"
```

Extra checks:
- **R1:** 200 with a new token pair; the new access token works on `GET /transactions`.
- **R2:** the same token is used twice. The first call is R1, the second is R2.

Frames: **4**

### 2.4 POST /auth/logout (3 frames)

```
Parameter: Refresh token in the body
  Category: State
    O1  a valid refresh token                                  [property valid]
    O2  a string nobody issued                                 [single]  -> 204

  Category: Other sessions of the same user
    S1  none
    S2  the same user logged in a second time                  [single] [if valid]
```

Extra checks:
- **O1 x S1:** 204 with no body; refreshing with this token is now 401.
- **O1 x S2:** logging out the first session does not stop the second: refreshing with the second token still gives 200.

Frames: O1xS1, O1xS2, O2 = **3**

### 2.5 The auth guard on the protected routes (18 frames)

```
Parameter: Route
  Category: Which route
    Q1  POST   /transactions
    Q2  GET    /transactions
    Q3  GET    /transactions/{id}
    Q4  PUT    /transactions/{id}
    Q5  DELETE /transactions/{id}
    Q6  GET    /transactions/summary
    Q7  GET    /categories
    Q8  POST   /categories
    Q9  PATCH  /categories/{id}
    Q10 DELETE /categories/{id}
    Q11 POST   /categories/{id}/restore
    Q12 GET    /transactions/export

Parameter: Authorization header
  Category: State
    T1  a valid access token                                   [property tokenOk]  (used by every section below)
    T2  no Authorization header                                [error]  -> 401 "missing or malformed Authorization header"
    T3  a different scheme: "Basic abc"                        [error] [single]  -> 401 "missing or malformed Authorization header"
    T4  only "Bearer", no token                                [error] [single]  -> 401 "missing or malformed Authorization header"
    T5  "Bearer not.a.jwt" (not a token)                       [error] [single]  -> 401 "invalid or expired token"
    T6  an access token that is already expired                [error] [single]  -> 401 "invalid or expired token"
    T7  an access token signed with another secret             [error] [single]  -> 401 "invalid or expired token"
    T8  a refresh token sent as an access token                [error] [single]  -> 401 "invalid or expired token"
```

T2 is tried on **every** route (Q1 to Q12), to prove that no route is left open. T3 to T8 are tried on one route only (Q2), because the middleware is the same for all routes.

Extra check on every frame: the response has the header `WWW-Authenticate: Bearer`.

Frames: T2 x Q1..Q12 = 12, T3..T8 on Q2 = 6 → **18**

### 2.6 POST /transactions (11 frames)

```
Parameter: Request body
  Category: Content
    C1  a valid income (amount, type, date, note) with the built-in "Other" income category   [property valid]
    C2  amount 0                                               [error]  -> 400 "amount must be greater than 0" (service's message)
    C3  type "other"                                           [error]  -> 400 "type must be 'income' or 'expense'" (service's message)
    C4  not JSON                                               [error]  -> 400 "invalid json body"
    C5  has an extra field, e.g. "user_id": 5                  [error] [single]  -> 400 "invalid json body"

  Category: date (the rest of the body is valid)
    E1  missing                                                [error]  -> 400 "date is required" (service's message)
    E2  not a real day, "2026-02-30"                           [error]  -> 400 "date must be a real day in the form YYYY-MM-DD" (service's message)

  Category: category_id (the rest of the body is valid)
    G1  missing                                                [error]  -> 400 "category_id is required"
    G2  a category of another user                             [error]  -> 404 "category not found"
    G3  a category of the other type (an expense category on an income transaction)   [error]  -> 400 "category type must match transaction type"
    G4  an archived category of the caller                     [error]  -> 409 "category is archived"
```

Extra checks:
- **C1:** 201; the body has an `id` and the same fields as the request (including `date`); the owner of the saved row is the caller; `category` is `{id, name: "Other", is_archived: false}`.
- **C5:** no row is saved, so a client cannot choose the owner.
- **E1, E2, G1 to G4:** no row is saved.

Frames: **11**

### 2.7 GET /transactions (19 frames)

The rules behind each query value (ranges, defaults, the SQL) are tested in the service and repository tests. Here every parameter is tested once to show that it reaches them, and that a bad value is a 400 with the right message.

```
Environment: the caller's transactions
  Category: Rows
    L1  the caller has none, but another user has some         [property empty]
    L2  the caller has income and expense rows on different days, and another user has some too    [property hasRows]

Parameter: query "type"
  Category: Value
    Y1  absent                                                 [if hasRows]
    Y2  "income"                                               [single] [if hasRows]
    Y3  "bonus" (not a valid type)                             [error]  -> 400 "type must be 'income' or 'expense'" (service's message)

Parameter: query "category_id"
  Category: Value
    X1  absent                                                 [if hasRows]  (same as Y1)
    X2  the id of one of the caller's categories, used by some of the rows   [single] [if hasRows]
    X3  "abc" (not a number)                                   [error] [single]  -> 400 "invalid category_id"

Parameter: query "page" and "size" (5 rows, the caller's own)
  Category: Value
    P1  page=2&size=2                                          [single] [if hasRows]  -> the 3rd and 4th row
    P2  page=abc                                               [error] [single]  -> 400 "invalid page"
    P3  size=abc                                               [error] [single]  -> 400 "invalid size"
    P4  size=101                                               [error] [single]  -> 400 "size must be between 1 and 100" (service's message)
    P5  page=0 (pages count from 1)                            [error] [single]  -> 400 "page must be between 1 and 1000000" (service's message)

Parameter: query "sort" and "order"
  Category: Value
    S1  sort=amount&order=asc                                  [single] [if hasRows]  -> smallest amount first
    S2  sort=name                                              [error] [single]  -> 400 "sort must be 'date' or 'amount'" (service's message)
    S3  order=up                                               [error] [single]  -> 400 "order must be 'asc' or 'desc'" (service's message)

Parameter: query "from" and "to"
  Category: Value
    D1  from=2026-01-15&to=2026-01-31                          [single] [if hasRows]  -> only the rows of those days, both days included
    D2  from=2026-1-5                                          [error] [single]  -> 400 "from must be a real day in the form YYYY-MM-DD" (service's message)
    D3  from after to                                          [error] [single]  -> 400 "from must not be after to" (service's message)

Parameter: query "keyword"
  Category: Value
    W1  keyword=taxi (matches one note, in another case)       [single] [if hasRows]  -> only that row
    W2  a keyword of 101 characters                            [error] [single]  -> 400 "keyword must be at most 100 characters" (service's message)
```

Extra checks:
- **L1:** 200 and the body is a page with `items` `[]` (an empty JSON list, not `null`), `total` 0, `total_pages` 0, `is_first` true and `is_last` true.
- **L2 x Y1:** only the caller's rows, newest day first. The page uses the defaults: `page` 1 (the gateway sends 1 when the client gives no `page`), `size` 20, `total` = the number of rows, `total_pages` 1, first and last.
- **L2 x Y2:** only the caller's income rows, and `total` counts only them.
- **L2 x X2:** only the caller's rows of that category.
- **P1:** `page` 2, `size` 2, `total` 5, `total_pages` 3, `is_first` false and `is_last` false.
- **Every error frame:** the body is `{"error": "..."}` with the message above, and nothing is changed.

Frames: L1, L2xY1, L2xY2, Y3, L2xX2, X3 = 6, P1 to P5 = 5, S1 S2 S3 = 3, D1 D2 D3 = 3, W1 W2 = 2 = **19**

### 2.8 GET /transactions/{id} (5 frames)

```
Parameter: id in the path
  Category: Value
    I1  the id of an own transaction                           [property own]
    I2  the id of a transaction of another user                [error]  -> 404 "transaction not found"
    I3  an id nobody has                                       [error]  -> 404 "transaction not found"
    I4  not a number, e.g. "abc"                               [error]  -> 400 "invalid id"
    I5  "0"                                                    [error] [single]  -> 400 "invalid id"
```

Extra check on I1: 200 and the body has the stored values.

Frames: **5**

### 2.9 PUT /transactions/{id} (7 frames)

```
Parameter: id and body
  Category: id in the path
    J1  the id of an own transaction                           [property own]
    J2  the id of a transaction of another user                [error]  -> 404 "transaction not found"
    J3  an id nobody has                                       [error]  -> 404 "transaction not found"
    J4  not a number, e.g. "abc"                               [error]  -> 400 "invalid id"
  Category: body
    K1  valid, with values different from the stored ones (another date and another category)   [if own]
    K2  amount 0                                               [error] [if own]  -> 400 "amount must be greater than 0" (service's message)
    K3  the transaction's category has been archived since, and the body keeps that category   [single] [if own]  -> 200
    K4  date missing                                           [error] [single] [if own]  -> 400 "date is required" (service's message)
```

Extra checks:
- **J1 x K1:** 200; the response and the stored row have the new values, including the new date and the new category.
- **J1 x K4:** the stored row is unchanged.
- **J2:** the other user's transaction is unchanged.
- **J1 x K3:** 200. Keeping an archived category is allowed, so the user can still fix the note. (Switching **to** an archived category is the same rule as POST frame G4 and is not repeated here.)

Frames: J1xK1, J1xK2, J1xK3, J1xK4, J2, J3, J4 = **7**

### 2.10 DELETE /transactions/{id} (4 frames)

```
Parameter: id in the path
  Category: Value
    D1  the id of an own transaction                           -> 204, no body
    D2  the id of a transaction of another user                [error]  -> 404 "transaction not found"
    D3  an id nobody has                                       [error]  -> 404 "transaction not found"
    D4  not a number, e.g. "abc"                               [error]  -> 400 "invalid id"
```

Extra checks:
- **D1:** `GET` of the same id is now 404.
- **D2:** the other user's transaction is still there.

Frames: **4**

### 2.11 GET /transactions/summary (6 frames)

```
Environment: the caller's transactions
  Category: Rows
    Z1  the caller has none, but another user has some         -> 200, all zeros and `by_category` is `[]`
    Z2  the caller has income and expense rows in 2 categories (income is more), and another user has some too   -> totals and categories of the caller's rows only
    Z3  the caller's expense is more than the income           [single]  -> negative balance

Parameter: query "from" and "to"
  Category: Value
    R1  from and to, with rows inside and outside the range    [single]  -> only the rows of those days are counted (both days included)
    R2  from=2026-1-5                                          [error] [single]  -> 400 "from must be a real day in the form YYYY-MM-DD" (service's message)
    R3  from after to                                          [error] [single]  -> 400 "from must not be after to" (service's message)
```

Extra checks:
- **Z2:** `balance` = `total_income` - `total_expense`; `by_category` has one item for each category, with `id`, `name`, `type`, `is_archived`, `total` and `count`, the largest `total` first; the items add up to the totals. The route is not read as `/transactions/{id}` (no "invalid id" error).
- **Every error frame:** the body is `{"error": "..."}` with the message above.

Frames: Z1, Z2, Z3, R1, R2, R3 = **6**

### 2.12 Other routes (3 frames)

```
  Category: Request
    H1  GET /health                                            -> 200 {"status":"ok"}
    H2  GET /no-such-route                                     [error] [single]  -> 404
    H3  PUT /transactions (a method this path does not allow)  [error] [single]  -> 405
```

Frames: **3**

### 2.13 One full flow (1 frame)

```
  Category: One user's whole session
    W1  register, log in, create a transaction (with a date), list it (it is in `items` of the page), refresh, try the old refresh token (fails),
        list again with the new access token, log out, try to refresh (fails),
        then a second user logs in and cannot see, change or delete the first user's transaction   [single]
```

No seeding by SQL: this one test shows that the endpoints work **together**.

Frames: **1**

### 2.14 GET /categories (5 frames)

```
Environment: Categories
  Category: What exists
    L1  the caller has own categories of both types (one of them archived), and another user has some too   [property hasOwn]

Parameter: query "type"
  Category: Value
    Y1  absent                                                 [if hasOwn]
    Y2  "income"                                               [single] [if hasOwn]
    Y3  "bonus" (not a valid type)                             [error]  -> 400 "type must be 'income' or 'expense'" (service's message)

Parameter: query "include_archived"
  Category: Value
    A1  absent                                                 [if hasOwn]
    A2  "true"                                                 [single] [if hasOwn]
    A3  "maybe" (not true or false)                            [error] [single]  -> 400 "include_archived must be true or false"
```

Extra checks:
- **L1 x Y1 x A1 (normal):** 200; the built-in categories come first, then the caller's own active ones; no archived category and nothing of the other user. Each item has `id`, `type`, `name`, `archived_at` (null when active) and `created_at`, and **no** `user_id`.
- **L1 x Y2:** only income categories.
- **L1 x A2:** the archived own category is in the list, with `archived_at` set.

Frames: L1xY1xA1, Y2, A2, Y3, A3 = **5**

### 2.15 POST /categories (8 frames)

```
Parameter: Request body
  Category: Content
    B1  a valid expense category, e.g. {"type":"expense","name":"Gym"}   [property valid]
    B2  not JSON                                               [error]  -> 400 "invalid json body"
    B3  has an extra field, e.g. "user_id": 5                  [error] [single]  -> 400 "invalid json body"
    B4  a name with only spaces                                [error]  -> 400 "name is required" (service's message)

  Category: Name already in use (the rest of the body is valid)
    E1  the name of a built-in category of the same type, in another letter case ("food & dining")   [error]  -> 409 "category name already in use"
    E2  the caller's own active category, in another letter case ("gym" when "Gym" exists)           [error]  -> 409 "category name already in use"
    E3  the caller's own ARCHIVED category with that name       [single]  -> 201, the archived category comes back (same id, archived_at null)

  Category: Limit
    M1  the caller already has 20 active custom categories     [error] [single]  -> 422 "category limit reached"
```

Extra checks:
- **B1:** 201; the body has an `id` and the same type and name, `archived_at` is null; the stored row belongs to the caller; the other user does not see it in their list.
- **B2 to M1 (errors):** nothing is saved. B3 proves a client cannot choose the owner.
- **E3:** the caller still has only one category with that name.

Frames: B1, B2, B3, B4, E1, E2, E3, M1 = **8**

### 2.16 PATCH /categories/{id} (6 frames)

```
Parameter: id and body
  Category: category in the path
    J1  an own, active category                                [property own]
    J2  a category of another user                             [error]  -> 404 "category not found", the other user's category is unchanged
    J3  not a number, e.g. "abc"                               [error]  -> 400 "invalid id"
    J4  a built-in category                                    [error]  -> 403 "system category cannot be modified"
    J5  an own, archived category                              [error]  -> 409 "category is archived"
  Category: body
    K1  a new name, e.g. {"name":"Fitness"}                    [if own]
    K2  the body also has the field "type"                     [error] [single] [if own]  -> 400 "invalid json body" (the type can never change)
```

Extra checks:
- **J1 x K1:** 200; the name is changed, the `id` and `type` are the same.
- **K2:** the category is unchanged.

Frames: J1xK1, K2, J2, J3, J4, J5 = **6**

### 2.17 DELETE /categories/{id} (4 frames)

```
Parameter: category in the path
  Category: State
    D1  an own category that no transaction uses               -> 200 {"result":"deleted"}
    D2  an own category that a transaction uses                -> 200 {"result":"archived"}
    D3  a built-in category                                    [error]  -> 403 "system category cannot be modified"
    D4  a category of another user                             [error]  -> 404 "category not found", the other user's category is unchanged
```

Extra checks:
- **D1:** the category is gone, even with `include_archived=true`.
- **D2:** the category is not in the default list but is in the list with `include_archived=true`; the transaction still shows it with `is_archived: true`.

Frames: **4**

### 2.18 POST /categories/{id}/restore (4 frames)

```
Parameter: category in the path
  Category: State
    V1  an own, archived category                              -> 200 the category with archived_at null
    V2  a built-in category                                    [error]  -> 403 "system category cannot be modified"
    V3  a category of another user                             [error]  -> 404 "category not found"
    V4  an own, archived category, but the caller already has 20 active custom categories   [error] [single]  -> 422 "category limit reached"
```

Extra checks:
- **V1:** the category is in the default list again.
- **V3 and V4:** the category is still archived.

Frames: **4**

### 2.19 One category lifecycle (1 frame)

```
  Category: One user's use of a category
    W2  create "Gym", add a transaction in it, delete it (it is archived, not removed), check it is hidden from the
        list and shown with include_archived, check the transaction still shows it as archived, try a new transaction in it (409),
        create "Gym" again (the same category comes back), add a new transaction in it (201)   [single]
```

No seeding by SQL for the categories: this test shows that the category endpoints and the transaction endpoints work **together**.

Frames: **1**

### 2.20 GET /transactions/export (18 frames)

The rules behind each filter value (ranges, defaults, the SQL) are tested in the service and repository tests. Here every filter is tested once to show that it reaches them, and that a bad value is a 400 with the same message as the list. The file format rules (BOM, quoting, `'` prefix, decimal amount) are unit tested in `export.tsl.md`. Here only a few frames show that the whole file comes out right through the real handler.

```
Environment: the caller's transactions
  Category: Rows
    L1  the caller has none, but another user has some         [property empty]
    L2  the caller has income and expense rows on different days, and another user has some too    [property hasRows]
    L3  rows with text that needs care: a non-English note, a note with a comma, a quote and a line break,
        a note that starts with "=", and a category named with "="   [single]

Parameter: query "type"
  Category: Value
    Y1  absent                                                 [if hasRows]
    Y2  "income"                                               [single] [if hasRows]
    Y3  "bonus" (not a valid type)                             [error]  -> 400 "type must be 'income' or 'expense'" (service's message)

Parameter: query "category_id"
  Category: Value
    X2  the id of one of the caller's categories, used by some of the rows   [single] [if hasRows]
    X3  "abc" (not a number)                                   [error] [single]  -> 400 "invalid category_id"

Parameter: query "page" and "size"
  Category: Value
    P1  page=0&size=1 (values the list would refuse or cut)   [single] [if hasRows]  -> ignored: every row is in the file

Parameter: query "sort" and "order"
  Category: Value
    S1  sort=amount&order=asc                                  [single] [if hasRows]  -> smallest amount first
    S2  sort=name                                              [error] [single]  -> 400 "sort must be 'date' or 'amount'" (service's message)
    S3  order=up                                               [error] [single]  -> 400 "order must be 'asc' or 'desc'" (service's message)

Parameter: query "from" and "to"
  Category: Value
    D1  from=2026-01-15&to=2026-01-31                          [single] [if hasRows]  -> only the rows of those days, both days included
    D2  from=2026-1-5                                          [error] [single]  -> 400 "from must be a real day in the form YYYY-MM-DD" (service's message)
    D3  from after to                                          [error] [single]  -> 400 "from must not be after to" (service's message)

Parameter: query "keyword"
  Category: Value
    W1  keyword=taxi (matches one note, in another case)       [single] [if hasRows]  -> only that row
    W2  a keyword of 101 characters                            [error] [single]  -> 400 "keyword must be at most 100 characters" (service's message)

Environment: the size of the result
  Category: Row count
    M1  100,001 matching rows, then 100,000 after one is deleted   [single]  -> 400 "too many rows to export (max 100000), narrow the filters" first, then 200 with 100,000 data lines

Environment: the client connection
  Category: Connection
    N1  the client's connection fails in the middle of the file    [error] [single]  -> the handler aborts (panic with http.ErrAbortHandler), it does not end as a normal response
```

Extra checks:
- **L2 x Y1:** 200 with the headers `Content-Type: text/csv; charset=utf-8`, `Content-Disposition` (a `transactions-<date>.csv` name) and `Cache-Control: no-store`. The body starts with the BOM, then the header row, then only the caller's rows, newest day first, with the amount as a decimal (`12.50`). The route is not read as `/transactions/{id}` (no "invalid id" error).
- **L1:** 200 and the file is the BOM and the header row only.
- **L3:** the file reads back (with a CSV reader) to the right values: the comma, the quote and the line break are kept, the Burmese note is the same, and the cells that start with `=` come out with a `'` in front.
- **Y2, X2, D1, W1, S1:** the lines are those of the expected rows only, in the expected order.
- **Every error frame:** the body is `{"error": "..."}` with the message above, and the headers are not the CSV ones (the file never started).
- **M1:** the 100,001 rows are added by one SQL statement (inserting one by one is too slow). This is the heaviest test of the export (about 3 seconds). It also shows that the limit counts the rows that match, and that exactly 100,000 is allowed.
- **N1:** the handler is called with a response writer that stops accepting bytes after the BOM. The test needs enough rows to fill the CSV buffer (about 4 KB), so 300 rows are added by one SQL statement.

Frames: L1, L2xY1, L3 = 3, Y2, Y3, X2, X3, P1 = 5, S1 S2 S3 = 3, D1 D2 D3 = 3, W1 W2 = 2, M1, N1 = 2 = **18**

---

## 3. Frame count

| Section | Frames |
|---|---|
| 2.1 register | 6 |
| 2.2 login | 4 |
| 2.3 refresh | 4 |
| 2.4 logout | 3 |
| 2.5 auth guard | 18 |
| 2.6 create | 11 |
| 2.7 list | 19 |
| 2.8 get | 5 |
| 2.9 update | 7 |
| 2.10 delete | 4 |
| 2.11 summary | 6 |
| 2.12 other routes | 3 |
| 2.13 full flow | 1 |
| 2.14 categories: list | 5 |
| 2.15 categories: create | 8 |
| 2.16 categories: rename | 6 |
| 2.17 categories: delete | 4 |
| 2.18 categories: restore | 4 |
| 2.19 category lifecycle | 1 |
| 2.20 export | 18 |
| **Total** | **137** |