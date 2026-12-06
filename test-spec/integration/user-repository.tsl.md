# UserRepository: contract and TSL (Category-Partition)

Source: internal/domain/repositories/user.go
Same notation as the unit specs (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

This is an **integration** spec: the tests run the real SQL against a real MySQL 8.4 (a throwaway
container). The "environment" is the state of the `users` table, not a fake.

## 0. Test setup

| Need | How |
|---|---|
| Real MySQL 8.4 | Started once per test run in Docker (testcontainers), tables created from `migrations/*.up.sql` |
| Empty tables for every test | `resetTables(t)` at the start of each test (`DELETE FROM`, children first) |
| Rows the test needs | `seedUser(t, email)` helper. It inserts straight into the table |
| No hard-coded ids | Tests use the id the database returned (ids keep growing between tests) |

What the database itself enforces:

| Rule | Where |
|---|---|
| `email` is unique | `UNIQUE` on `users.email` |
| `email` is at most 255 characters | `VARCHAR(255)`. In strict mode a longer value is **rejected**, not cut |
| Emails are compared **without case** (`User@X.com` = `user@x.com`) | column collation `utf8mb4_0900_ai_ci` |
| `created_at` is filled by the database | `DEFAULT CURRENT_TIMESTAMP` |

---

## 1. Method descriptions (rules)

The repository does **no validation and no cleaning** (that is the service's job). It only runs SQL.

### Create(email, passwordHash)

1. Insert a new user with this email and password hash.
2. Return the saved user, read back from the database: the new `id` (greater than 0), the email, the password hash, and `created_at` (set by the database).
3. If a user with this email already exists (the database says duplicate, error 1062), return `ErrEmailTaken`. Nothing is inserted and the existing user is unchanged.
4. Any other database error (for example, an email longer than 255 characters) is returned as it is. It must **not** be reported as `ErrEmailTaken`.

### GetByEmail(email)

Returns the user with this email, including the stored password hash and `created_at`. If there is none, return `ErrUserNotFound`. The match ignores letter case, because of the column's collation.

### GetByID(id)

Returns the user with this id. If there is none, return `ErrUserNotFound`.

### Not tested here

- Email format and password rules: the service (`validateCredentials`, unit tests)
- Normalizing the email (lower case, trimmed): the service (`normalizeEmail`, unit tests)
- "Deleting a user deletes their transactions and tokens": tested in the transaction and refresh-token specs, because the data that disappears lives in those tables

---

## 2. TSL per method

### 2.1 Create

```
Environment: Users table before the call
  Category: Existing users
    D1  empty table
    D2  one user, email "user@example.com"           [property hasUser]

Parameter: Email
  Category: Email value
    E1  new email, "new@example.com"                              [if D1]
    E2  same email as the existing user                           [error] [if hasUser]  -> ErrEmailTaken
    E3  same letters, other case, "USER@Example.COM"              [error] [single] [if hasUser]  -> ErrEmailTaken
    E4  exactly 255 characters (the longest the column allows)    [single] [if D1]   -> saved
    E5  256 characters (one more than the column allows)          [error] [single] [if D1]  -> an error that is NOT ErrEmailTaken
```

Extra checks:
- **E1 (normal):** the returned `id` is greater than 0; email and hash are the ones given; `created_at` is not zero; `GetByID(returned id)` returns the same user (it really was saved).
- **E2, E3:** the table still has exactly one user, and the existing user's hash is unchanged.
- **E5:** the error is not `ErrEmailTaken`, and the table is still empty.

Frames: E1, E2, E3, E4, E5 = **5**

### 2.2 GetByEmail

```
Environment: Users table before the call
  Category: Existing users
    D1  empty table                                               [error]  -> ErrUserNotFound
    D2  only the wanted user                                      [property wantedExists]
    D3  the wanted user and two others                            [property wantedExists] [single]  (must return the right one)
    D4  other users only, the wanted email is not there           [error]  -> ErrUserNotFound

Parameter: Email
  Category: Letter case of the query
    C1  exactly as stored
    C2  different case, "USER@Example.COM"                        [single] [if wantedExists]  -> found (case is ignored)
```

Extra check on every found frame: the user returned has the right `id`, email, password hash, and a `created_at` that is not zero.

Frames: D2 x C1 = 1, D3 `[single]` 1, D1 `[error]` 1, D4 `[error]` 1, C2 `[single]` 1 = **5**

### 2.3 GetByID

```
Environment: Users table before the call
  Category: Existing users
    D1  the wanted user and two others                            (must return the right one)

Parameter: Id
  Category: Id value
    I1  the id of an existing user
    I2  an id nobody has (the highest id + 1000)                  [error]  -> ErrUserNotFound
    I3  zero                                                      [error] [single]  -> ErrUserNotFound
```

Frames: D1 x I1 = 1, I2 `[error]` 1, I3 `[single][error]` 1 = **3**

---

## 3. Frame count

| Method | Frames |
|---|---|
| Create | 5 |
| GetByEmail | 5 |
| GetByID | 3 |
| **Total** | **13** |