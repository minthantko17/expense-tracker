# RefreshTokenRepository: contract and TSL (Category-Partition)

Source: internal/domain/repositories/refresh_token.go
Same notation as the other specs (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

Integration spec: the tests run the real SQL on a real MySQL 8.4 (throwaway container).
The "environment" is the state of the `refresh_tokens` table.

## 0. Test setup

| Need | How |
|---|---|
| Real MySQL 8.4 | Same `TestMain` as the user repository tests |
| Empty tables for every test | `resetTables(t)` |
| A user the tokens belong to | `seedUser(t, email)` |
| Tokens in a given state (valid, revoked, expired) | `seedRefreshToken(t, userID, hash, expiresAt, revoked)` helper. It inserts with plain SQL, not through the repository under test |
| Time | Tests use "1 hour from now" and "1 hour ago", rounded to whole seconds. No fixed clock and no sleeping, and no chance of a flaky result |
| Token hashes | Any 64-character string, for example `strings.Repeat("a", 64)` |


- on an error frame the returned token is empty (`RefreshToken{}`) and `Revoke` returns `false`
- a failed call does not change the table

What the database itself enforces:

| Rule | Where |
|---|---|
| `token_hash` is unique and at most 64 characters | `CHAR(64) UNIQUE` |
| The token must belong to an existing user | foreign key `user_id` -> `users(id)` |
| Deleting a user deletes their tokens | `ON DELETE CASCADE` |
| A token is valid only if `revoked_at` is empty **and** `expires_at` is in the future (UTC) | the SQL in `GetValid` |
| `expires_at` is stored in whole seconds | `TIMESTAMP` column |

---

## 1. Method descriptions (rules)

The repository does no hashing and no checking of the token text. It only stores and looks up hashes.

### Create(userID, tokenHash, expiresAt)

Saves a new token: the user it belongs to, the hash, and when it expires. It is not revoked. If the user does not exist, or the hash already exists, the database refuses and the error is returned as it is (it is **not** turned into a special error).

### GetValid(tokenHash)

Returns the token (`id`, `user_id`, `expires_at`) with this hash **only if** it is not revoked **and** has not expired. In every other case (no such hash, revoked, expired) return `ErrInvalidToken`. The caller cannot tell which of the three it was.

### Revoke(tokenHash)

Marks the token as revoked (sets `revoked_at` to now, UTC). Returns:
- `true` if this call revoked it
- `false` if nothing was revoked: no such hash, or it was already revoked

It does not matter whether the token has expired. Only that token is changed. Not finding anything is not an error.

### Not tested here

- Creating, hashing and rotating tokens: the service (unit tests)
- Two requests revoking the same token at the same moment: needs concurrent requests, which comes with the API tests
- Dates after the year 2038 (the `TIMESTAMP` limit): refresh tokens live for days
- A MySQL session whose time zone is not UTC. The app assumes UTC everywhere (the Go driver writes and reads times as UTC, and `GetValid` compares with `UTC_TIMESTAMP()`). It stays correct while every connection uses the same zone, but a token written by a UTC session and checked by a non-UTC session can be judged wrongly, and `created_at` values come back shifted by the zone's offset. The test container and your Docker database both run in UTC, so these tests cannot show it.

---

## 2. TSL per method

### 2.1 Create

```
Environment: Users table
  Category: The token's user
    U1  the user exists                                        [property userExists]
    U2  no user with that id                                   [error]  -> an error from the database (foreign key)

Parameter: Token hash
  Category: Hash value
    H1  a new 64-character hash                                [if userExists]
    H2  the same hash as a token that already exists           [error] [if userExists]  -> an error from the database (unique)
```

Extra checks:
- **U1 x H1 (normal):** no error; `GetValid(hash)` now returns the token with the right `user_id`, and its `expires_at` equals the given time (to the second).
- **U2:** the error is not `nil`, and the table has no token.
- **H2:** the existing token is unchanged: it is still valid, for the original user and expiry.

Frames: U1 x H1, U2, H2 = **3**

### 2.2 GetValid

```
Environment: Refresh tokens table
  Category: State of the token that is asked for
    T1  valid: not revoked, expires in 1 hour                  [property tokenValid]
    T2  no token with this hash                                [error]  -> ErrInvalidToken
    T3  revoked, would expire in 1 hour                        [error]  -> ErrInvalidToken
    T4  not revoked, expired 1 hour ago                        [error]  -> ErrInvalidToken

  Category: Other tokens in the table
    O1  none
    O2  two tokens of other users                              [single] [if tokenValid]  (must return the right one)
```

Extra check on found frames: `id` is greater than 0, `user_id` is the owner's id, `expires_at` equals the stored time (to the second).

Frames: T1 x O1 = 1, T1 x O2 `[single]` 1, T2 1, T3 1, T4 1 = **5**

### 2.3 Revoke

```
Environment: Refresh tokens table
  Category: State of the token that is asked for
    R1  active (not revoked, not expired)                      -> true
    R2  already revoked                                        [error] -> false
    R3  no token with this hash                                [error] -> false (and no error)
    R4  not revoked but expired 1 hour ago                     [single] -> true

  Category: Other tokens in the table
    O1  none
    O2  one other active token                                 [single] [if R1]  (must stay valid)
```

Extra checks:
- **R1:** after the call `GetValid` returns `ErrInvalidToken` for that hash.
- **R2:** `revoked_at` is unchanged (the first revoke time is kept), checked by asking `GetValid` and the time in the table.
- **R1 x O2:** the other token is still valid.

Frames: R1 x O1 = 1, R1 x O2 `[single]` 1, R2 1, R3 1, R4 `[single]` 1 = **5**

### 2.4 Schema rule: cascade delete

```
Environment: Users and tokens
  Category: A user is deleted
    X1  the user has 2 tokens, another user has 1 token       [single]
        -> the 2 tokens are gone (GetValid gives ErrInvalidToken), the other user's token is still valid
```

The delete is done with plain SQL (`DELETE FROM users WHERE id = ?`), because the repository has no way to delete a user. This checks the `ON DELETE CASCADE` rule in the migration.

Frames: X1 = **1**

---

## 3. Frame count

| Method | Frames |
|---|---|
| Create | 3 |
| GetValid | 5 |
| Revoke | 5 |
| Schema rule (cascade) | 1 |
| **Total** | **14** |
