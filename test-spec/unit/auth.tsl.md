# AuthService: contract and TSL (Category-Partition)

Source: internal/src/services/auth.go
Same notation as `transaction.tsl.md` (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

For a function that returns true/false (like `isVisibleASCII`), `[error]` means "the result is false".

## 0. Test setup (what the tests need)

| Need | How |
|---|---|
| Fake user repository | `Create`, `GetByEmail`. Returns what the test sets, remembers what it got |
| Fake refresh-token repository | `Create`, `GetValid`, `Revoke`. Same idea |
| Fixed clock | `svc.now = func() time.Time { return clock }`. Tests can move `clock` forward |
| Fast bcrypt | `bcryptCost = bcrypt.MinCost`, and the test builds its own cheap dummy hash |
| Test service builder | `newTestAuthService(users, tokens, clock)`, builds `AuthService` directly (skips the constructor) |

Every frame also checks (the "oracle"), so it is not repeated below:
- an error frame returns an empty value (`User{}`, `TokenPair{}`)
- nothing is written to a repository after the step that failed

---

## 1. Method descriptions (business rules)

### isVisibleASCII(s)

Returns true only if **every** byte of `s` is between `0x21` (`!`) and `0x7E` (`~`). That means English letters, digits and symbols. No space, tab, control characters (like DEL, `0x7F`) or non-English characters. An empty string returns true (there is nothing wrong in it; the length rules reject it elsewhere).

### normalizeEmail(email)

Removes spaces at both ends, then turns all letters to lower case.

### hashToken(token)

Returns the SHA-256 of the token as 64 lower-case hex characters. The same token always gives the same result; a different token gives a different result. (Refresh tokens are stored as this hash, never raw.)

### validateCredentials(in)

Returns the **normalized email** if everything is fine. Checks run in this order, and the first problem wins:

1. Email (after `normalizeEmail`) must be one plain address like `user@example.com`: not empty, has `@`, no display name (`Bob <bob@x.com>`), and at most 255 characters. Otherwise: `email is not valid`.
2. Password must be visible ASCII only (`isVisibleASCII`). Otherwise: `password may only contain English letters, numbers and symbols`.
3. Password has at least 8 characters. Otherwise: `password must be at least 8 characters`.
4. Password has at most 72 characters (bcrypt's limit). Otherwise: `password must be at most 72 characters`.

All errors are `*entities.ValidationError`.

### Register(in)

1. Run `validateCredentials`. If it fails, return its error. Nothing is hashed or saved.
2. Hash the password with bcrypt (the plain password is never stored).
3. Save the user with the normalized email and the hash. Return the saved user.
4. If saving fails (for example `ErrEmailTaken`), return that error unchanged.

### Login(in)

1. Normalize the email.
2. Look the user up by email.
3. If there is no such user: compare the password with a dummy hash anyway (so the response time looks the same), then return `ErrInvalidCredentials`.
4. If the lookup fails in another way, return that error unchanged.
5. If the password does not match the stored hash, return `ErrInvalidCredentials` (**the same error** as an unknown email, so nobody can find out which emails exist).
6. Otherwise issue a token pair (see `issueTokens`) for that user.

### issueTokens(userID): checked through Login and Refresh

1. `now` is the clock time (UTC).
2. Access token: a JWT signed with HS256, `sub` = user ID, `iat` = now, `exp` = now + access lifetime.
3. Refresh token: 32 random bytes as base64url text (43 characters). The repository stores **only** its hash (`hashToken`) with `expires_at` = now + refresh lifetime.
4. Returns both tokens and `ExpiresIn` = access lifetime in seconds.
5. If the repository cannot store the refresh token, return that error and no tokens.

### Refresh(rawToken)

1. Hash the raw token and ask the repository for a **valid** one (exists, not revoked, not expired). If that fails, return the error unchanged.
2. Revoke it (one use only). If revoking fails, return that error.
3. If revoking says "nothing was revoked" (someone used it a moment earlier), return `ErrInvalidToken`.
4. Otherwise issue a new token pair for the token's user. (The old token is already revoked: rotation.)

### Logout(rawToken)

Revokes the token (by its hash). If the token is unknown or already revoked, that is **not** an error (logging out twice is fine). If the repository fails, return that error.

### ParseAccessToken(tokenStr)

Returns the user ID inside a valid access token. Returns `ErrInvalidToken` if the signature is wrong or the token is expired (checked against the clock).

<!-- Not tested on purpose (kept small): `alg:none`, tampered payload, token without `exp`, bad `sub`, garbage strings. The code already blocks them, and they can be added later. -->

---

## 2. TSL per function

### 2.1 isVisibleASCII

```
Parameter: Text
  Category: Characters in the text
    V1  typical mix, "Passw0rd!"
    V2  empty string                        [single]   -> true
    V3  only the lowest allowed char, "!"   [single]   (0x21) -> true
    V4  only the highest allowed char, "~"  [single]   (0x7E) -> true
    V5  contains a space                    [error]    (0x20, just below the range) -> false
    V6  contains a tab                      [error]    -> false
    V7  contains DEL                        [error]    (0x7F, just above the range) -> false
    V8  contains a multi-byte char, "é"     [error]    -> false
```

Frames: V1, V2, V3, V4, V5, V6, V7, V8 = **8**

### 2.2 normalizeEmail

```
Parameter: Email
  Category: Letters
    L1  all lower case
    L2  upper or mixed case                 -> lower case in result
  Category: Spaces at the ends
    S1  none
    S2  spaces around                       -> removed
  Category: Special
    Z1  empty string                        [single]   -> empty string
```

Frames: (L1, L2) x (S1, S2) = 4, plus Z1 = **5**

### 2.3 hashToken

```
Parameter: Token
  Category: Token value
    K1  "abc"                               (known SHA-256: ba7816bf...15ad)
    K2  empty string                        [single]   (known SHA-256: e3b0c442...b855)
    K3  typical 43-character token          (check only: 64 characters, lower-case hex)

Parameter: Comparison
  Category: Two calls
    P1  same token twice                    [single]   -> same hash
    P2  two different tokens                [single]   -> different hashes
```

Frames: K1, K2, K3, P1, P2 = **5**

### 2.4 validateCredentials

```
Parameter: Email
  Category: Email value
    E1  typical, "user@example.com"
    E2  upper case with spaces around       [single]   (result must be normalized)
    E3  empty string                        [error]    -> "email is not valid"
    E4  no @, "userexample.com"             [error]    -> same
    E5  with a display name, "Bob <bob@example.com>"   [error]  -> same
    E6  exactly 255 characters              [single]   (243 "a" + "@example.com")
    E7  256 characters                      [error]    -> same

Parameter: Password
  Category: Password value
    P1  typical, "my-password-123!"
    P2  contains a space                    [error]    -> "password may only contain English letters, numbers and symbols"
    P3  contains a non-English char         [error]    -> same
    P4  7 characters                        [error]    -> "password must be at least 8 characters"
    P5  exactly 8 characters                [single]
    P6  exactly 72 characters               [single]
    P7  73 characters                       [error]    -> "password must be at most 72 characters"
    P8  empty string                        [error]    -> "password must be at least 8 characters"

Parameter: Several problems at once (checks the order)
  Category: Combination
    X1  bad email + bad password            [single][error]  -> "email is not valid"
    X2  password with a space and only 7 characters  [single][error]  -> "password may only contain ..."
```

| Kind | Frames | Count |
|---|---|---|
| Normal: E1 x P1 | 1 | 1 |
| `[single]` | E2, E6, P5, P6 | 4 |
| `[error]` | E3, E4, E5, E7, P2, P3, P4, P7, P8 | 9 |
| `[single][error]` | X1, X2 | 2 |
| **Total** | | **16** |

### 2.5 Register

```
Parameter: Input
  Category: Input state
    I1  valid
    I2  valid, email in upper case with spaces   [single]   (repository must get the normalized email)
    I3  invalid, e.g. password too short         [error]    -> ValidationError, repository not called

Environment: User repository
  Category: Save result
    R1  saves and returns the user
    R2  email already taken (ErrEmailTaken)      [error]    -> same error returned
    R3  other error                              [error]    -> same error returned
```

Extra check on I1: the password the repository received is a **bcrypt hash** of the input password (`bcrypt.CompareHashAndPassword` succeeds), and it is not the plain password.

Frames: I1 x R1, I2, I3, R2, R3 = **5**

### 2.6 Login

```
Environment: User repository
  Category: Lookup result
    U1  user found
    U2  user not found (ErrUserNotFound)         [error]    -> ErrInvalidCredentials
    U3  other error                              [error]    -> same error returned

Parameter: Password
  Category: Password state
    W1  correct
    W2  wrong                                    [error]    -> ErrInvalidCredentials (same as U2)

Parameter: Email
  Category: Email state
    M1  as stored
    M2  upper case with spaces around            [single]   (repository must be asked with the normalized email)

Environment: Refresh-token repository
  Category: Save result
    T1  saves the token
    T2  fails                                    [error]    -> same error returned, no tokens
```

Frames: U1 x W1 x M1 x T1 = 1, M2 `[single]` 1, U2 1, U3 1, W2 1, T2 1 = **6**

Extra checks on the normal frame (these are the `issueTokens` rules), with the clock fixed at `T0`:
- the access token is for the right user and `ParseAccessToken` accepts it
- `ExpiresIn` = access lifetime in seconds
- the refresh token is 43 characters
- the repository got `hashToken(refresh token)` (not the raw token), the right user ID, and `expires_at` = `T0` + refresh lifetime

### 2.7 Refresh

```
Environment: Refresh-token repository
  Category: GetValid result
    G1  valid token (returns it)
    G2  not valid: unknown, revoked or expired (ErrInvalidToken)   [error]  -> same error returned
    G3  other error                              [error]    -> same error returned

  Category: Revoke result
    V1  revoked (true)
    V2  nothing revoked (false)                  [error]    -> ErrInvalidToken
    V3  fails                                    [error]    -> same error returned
```

Frames: G1 x V1 = 1, G2 1, G3 1, V2 1, V3 1 = **5**

Extra checks:
- on the normal frame: the repository was asked for `hashToken(raw token)` (never the raw token), the same hash was revoked, and a **new** pair was issued for the token's user
- on every error frame: no new token was created

### 2.8 Logout

```
Environment: Refresh-token repository
  Category: Revoke result
    V1  revoked (true)
    V2  nothing to revoke (false)                [single]   -> no error (logging out twice is fine)
    V3  fails                                    [error]    -> same error returned
```

Extra check: the repository got `hashToken(raw token)`, never the raw token.

Frames: V1, V2, V3 = **3**

### 2.9 ParseAccessToken

```
Parameter: Token
  Category: Token state
    A1  valid (issued with the same secret, still inside its lifetime)   -> the user ID
    A2  expired (clock moved past the lifetime)                          [error]  -> ErrInvalidToken
    A3  signed with a different secret                                   [error]  -> ErrInvalidToken
```

The clock for A2 is moved forward by the test (no sleeping). A3 is built in the test with the same jwt library.

Frames: A1, A2, A3 = **3**

---

## 3. Frame count

| Function | Frames |
|---|---|
| isVisibleASCII | 8 |
| normalizeEmail | 5 |
| hashToken | 5 |
| validateCredentials | 16 |
| Register | 5 |
| Login | 6 |
| Refresh | 5 |
| Logout | 3 |
| ParseAccessToken | 3 |
| **Total** | **56** |
