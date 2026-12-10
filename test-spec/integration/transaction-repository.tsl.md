# TransactionRepository: contract and TSL (Category-Partition)

Source: internal/domain/repositories/transaction.go
Same notation as the other specs (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

Integration spec: the tests run the real SQL on a real MySQL 8.4 (throwaway container).
The "environment" is the state of the `transactions` table (and who owns each row).

## 0. Test setup

| Need | How |
|---|---|
| Real MySQL 8.4 | Same `TestMain` as the other repository tests |
| Empty tables for every test | `resetTables(t)` |
| Owners | `seedUser(t, email)`. Most tests use two users: "me" and "other" |
| Rows in a given state | `seedTransaction(t, userID, input, createdAt)` helper. Plain SQL, not the repository under test, and `createdAt` can be set so ordering is testable |
| Reading the table | `countTransactions(t, userID)` helper, plain SQL |
| Categories | The built-in "Other" categories (one for income, one for expense) come from migration 005, so they exist in every test. `seedCategory(t, userID, type, name, archived)` adds a custom one with plain SQL. `seedTransaction` uses the input's `CategoryID`, or the built-in "Other" of the input's type when it is 0 |
| Time | `created_at` is a `TIMESTAMP` (whole seconds). Ordering tests set `created_at` by hand, so no sleeping |

Rules that hold for every method:
- A user only ever sees and changes **their own** rows. Another user's row behaves exactly like a row that does not exist (`ErrNotFound`).
- on an error frame the returned transaction is empty (`Transaction{}`)
- a failed call does not change the table

What the database itself enforces:

| Rule | Where |
|---|---|
| `amount` must be greater than 0 | `CHECK (amount > 0)` |
| `type` is `income` or `expense` | `ENUM`, strict mode rejects anything else |
| `title` at most 255 characters, `note` at most 255 | `VARCHAR(255)`, strict mode rejects longer |
| The row must belong to an existing user | foreign key `user_id` -> `users(id)` |
| The row must use an existing category | foreign key `category_id` -> `categories(id)` |
| Deleting a user deletes their transactions | `ON DELETE CASCADE` |

---

## 1. Method descriptions (rules)

The repository does no validation of its own (the service does, including "the category exists, has the right type and is not archived"). It only stores and looks up rows, always filtered by `user_id`. Every row it returns carries its category as `Category{ID, Name, IsArchived}` (from a join), and `IsArchived` is true for an archived category: a transaction keeps showing its category after it is archived.

### Create(userID, input)

Saves a new row for this user (with `input.CategoryID`) and returns it as stored (with the new `id` and `created_at` set by the database, and its category). If the database refuses the values (amount 0, unknown type, too-long title, unknown user, unknown category), the error is returned as it is, and nothing is saved.

### GetByID(userID, id)

Returns the row if it exists **and** belongs to this user. Otherwise return `ErrNotFound`: no such id, or the id belongs to someone else. The caller cannot tell which.

### List(userID, filter)

Returns all rows of this user, newest first (`created_at` descending; rows with the same second: higher `id` first).
- if `filter.Type` is empty return both types
- if `filter.Type` is `income` or `expense` return only that type
- if `filter.CategoryID` is not 0 return only rows of that category (it can be combined with the type)
- if there is nothing to return, return an empty list (not `nil`) and no error

### Update(userID, id, input)

Replaces `title`, `amount`, `type`, `note` and the category of this user's row and returns the row as stored. `id` and `created_at` do not change. If no row with this id belongs to this user return `ErrNotFound`, and change nothing. Saving the same values again is fine (it is not an error even though MySQL changes 0 rows).

### Delete(userID, id)

Deletes this user's row. If no row with this id belongs to this user return `ErrNotFound`, and change nothing.

### Summary(userID)

Returns `TotalIncome` (sum of this user's income amounts) and `TotalExpense` (sum of expense amounts). If there are no rows of a kind, that total is 0. Other users' rows are not counted. `Balance` is **not** set here (the service calculates it).

### Not tested here

- Validation of title, amount and type before saving: the service (unit tests)
- Two requests changing the same row at the same moment: needs concurrent requests

---

## 2. TSL per method

### 2.1 Create

```
Environment: Users table
  Category: The row's user
    U1  the user exists                                        [property userExists]
    U2  no user with that id                                   [error]  -> an error from the database (foreign key)

Parameter: Input
  Category: Type
    T1  income                                                 [if userExists]
    T2  expense                                                [single] [if userExists]
    T3  anything else, e.g. "other"                            [error] [if userExists]  -> an error from the database (enum)

  Category: Amount
    A1  1 (smallest allowed)                                   [single] [if userExists]
    A2  1234                                                   [if userExists]
    A3  0                                                      [error] [if userExists]  -> an error from the database (check)

  Category: Title
    L1  a normal title                                         [if userExists]
    L2  255 characters                                         [single] [if userExists]
    L3  256 characters                                         [error] [if userExists]  -> an error from the database (too long)

  Category: Note
    N1  a normal note                                          [if userExists]
    N2  empty                                                  [single] [if userExists]

  Category: Category
    K1  the built-in "Other" category of the right type        [if userExists]
    K2  an id that no category has                             [error] [if userExists]  -> an error from the database (foreign key)
```

Extra checks:
- **Normal (U1 x T1 x A2 x L1 x N1 x K1):** no error; `id` is greater than 0; the fields equal the input; `created_at` is set; `category` is `{id, name: "Other", is_archived: false}`; `GetByID` finds the same row for this user; the other user does not see it.
- **T2, A1, L2, N2:** the saved values come back unchanged (L2: all 255 characters; N2: empty note is `""`).
- **Every error frame:** the error is not `nil`, the returned transaction is empty, and the table has no row.

Frames: normal 1, T2 1, A1 1, L2 1, N2 1, T3 1, A3 1, L3 1, U2 1, K2 1 = **10**

### 2.2 GetByID

```
Environment: Transactions table
  Category: The row that is asked for
    G1  exists and belongs to this user                        [property rowIsMine]
    G2  no row with this id                                    [error]  -> ErrNotFound
    G3  exists but belongs to another user                     [error]  -> ErrNotFound

  Category: Other rows in the table
    O1  none
    O2  one other row of mine and one row of another user      [single] [if rowIsMine]  (must return the right one)

  Category: The row's category
    A1  an active category                                     [if rowIsMine]
    A2  an archived category                                   [single] [if rowIsMine]  -> still returned, with is_archived true
```

Extra check on the found frames: all fields equal what was stored, `created_at` is set, and `category` has the stored category's id and name.

Frames: G1 x O1 x A1 = 1, G1 x O2 `[single]` 1, G1 x A2 `[single]` 1, G2 1, G3 1 = **5**

### 2.3 List

```
Environment: Transactions table
  Category: Rows of this user
    R1  none (the other user has rows)                         [property noRows]
    R2  one income and two expense rows, different seconds     [property hasRows]
    R3  rows in the same second                                [single] [if hasRows]

  Category: Rows of other users
    X1  none
    X2  the other user has income and expense rows             [if hasRows]  (must not appear)

Parameter: filter
  Category: Type
    F1  empty                                                  [if hasRows]  -> every row of this user
    F2  income                                                 [if hasRows]  -> only income
    F3  expense                                                [if hasRows]  -> only expense
    F4  income, but this user has only expense rows            [single] -> empty list
    F5  a category id, used by some of this user's rows        [single] [if hasRows] -> only the rows of that category
```

Extra checks:
- **R1 (no rows):** the result is an empty list, **not** `nil`, and no error.
- **R2 x F1:** the result has exactly this user's 3 rows, newest `created_at` first.
- **R3:** rows with the same `created_at` come back with the higher `id` first.
- **F2 / F3:** every returned row has that type and the order is still newest first.
- **X2:** no row of the other user is in any result.

Frames: R1 1, R2 x X2 x F1 1, R2 x X2 x F2 1, R2 x X2 x F3 1, R3 `[single]` 1, F4 `[single]` 1, F5 `[single]` 1 = **7**

### 2.4 Update

```
Environment: Transactions table
  Category: The row that is changed
    W1  exists and belongs to this user                        [property rowIsMine]
    W2  no row with this id                                    [error]  -> ErrNotFound
    W3  exists but belongs to another user                     [error]  -> ErrNotFound

Parameter: New values
  Category: Values
    V1  different from the stored ones (all fields, and another category)   [if rowIsMine]
    V2  exactly the same as the stored ones                    [single] [if rowIsMine]
    V3  amount 0                                               [error] [if rowIsMine]  -> an error from the database (check)
```

Extra checks:
- **W1 x V1:** the returned row has the new values (including the new category), the same `id` and the same `created_at`. A second row of mine is not changed. `GetByID` shows the new values.
- **V2:** no error, the same row comes back.
- **W3:** the other user's row is unchanged.
- **V3 and every error frame:** the stored row is unchanged.

Frames: W1 x V1 1, V2 1, V3 1, W2 1, W3 1 = **5**

### 2.5 Delete

```
Environment: Transactions table
  Category: The row that is deleted
    D1  exists and belongs to this user                        [property rowIsMine]
    D2  no row with this id                                    [error]  -> ErrNotFound
    D3  exists but belongs to another user                     [error]  -> ErrNotFound
```

Extra checks:
- **D1:** no error; `GetByID` now gives `ErrNotFound`; my other row and the other user's row are still there.
- **D3:** the other user's row is still there.

Frames: **3**

### 2.6 Summary

```
Environment: Transactions table
  Category: Rows of this user
    S1  none (the other user has rows)                         -> 0 and 0
    S2  only income rows                                       [single] -> expense is 0
    S3  only expense rows                                      [single] -> income is 0
    S4  income and expense rows, and the other user has rows   [property hasBoth]  -> sums of this user's rows only
    S5  amounts above 2^31 that add up to more than 2^32       [single] -> exact sums (no overflow)
```

Extra check: `Balance` is 0 in every frame (the repository does not set it).

Frames: **5**

### 2.7 Schema rule: cascade delete

```
Environment: Users and transactions
  Category: A user is deleted
    X1  the user has 2 rows, another user has 1 row           [single]
        -> the 2 rows are gone, the other user's row is still there
```

The delete is done with plain SQL (`DELETE FROM users WHERE id = ?`), because the repository has no way to delete a user. This checks the `ON DELETE CASCADE` rule in migration 002.

Frames: **1**

---

## 3. Frame count

| Method | Frames |
|---|---|
| Create | 10 |
| GetByID | 5 |
| List | 7 |
| Update | 5 |
| Delete | 3 |
| Summary | 5 |
| Schema rule (cascade) | 1 |
| **Total** | **36** |
