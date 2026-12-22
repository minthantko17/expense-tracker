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
| Time | `created_at` is a `DATETIME` (whole seconds). Ordering tests set `created_at` by hand, so no sleeping. `date` is the calendar day of the transaction (`DATE`, no time zone) and is chosen by the test |

Rules that hold for every method:
- A user only ever sees and changes **their own** rows. Another user's row behaves exactly like a row that does not exist (`ErrNotFound`).
- on an error frame the returned transaction is empty (`Transaction{}`)
- a failed call does not change the table

What the database itself enforces:

| Rule | Where |
|---|---|
| `amount` must be greater than 0 | `CHECK (amount > 0)` |
| `type` is `income` or `expense` | `ENUM`, strict mode rejects anything else |
| `note` at most 255 characters | `VARCHAR(255)`, strict mode rejects longer |
| `date` must be a real calendar day | `DATE NOT NULL`, strict mode rejects `''` and `2026-02-30` |
| The row must belong to an existing user | foreign key `user_id` -> `users(id)` |
| The row must use an existing category | foreign key `category_id` -> `categories(id)` |
| Deleting a user deletes their transactions | `ON DELETE CASCADE` |

---

## 1. Method descriptions (rules)

The repository does no validation of its own (the service does, including "the category exists, has the right type and is not archived"). It only stores and looks up rows, always filtered by `user_id`. Every row it returns carries its `date` as text `YYYY-MM-DD` and its category as `Category{ID, Name, IsArchived}` (from a join), and `IsArchived` is true for an archived category: a transaction keeps showing its category after it is archived.

### Create(userID, input)

Saves a new row for this user (with `input.Date` and `input.CategoryID`) and returns it as stored (with the new `id` and `created_at` set by the database, and its category). If the database refuses the values (amount 0, unknown type, empty or impossible date, unknown user, unknown category), the error is returned as it is, and nothing is saved.

### GetByID(userID, id)

Returns the row if it exists **and** belongs to this user. Otherwise return `ErrNotFound`: no such id, or the id belongs to someone else. The caller cannot tell which.

### List(userID, filter)

Returns **one page** of this user's rows and `total`, the number of rows that match the filter in all (every page). The service has already checked and filled in the filter, so the repository only builds the SQL.
- Filters (all optional, all combined with AND):
  - `Type` empty: both types. `income` or `expense`: only that type
  - `CategoryID` not 0: only rows of that category
  - `From` / `To` (`YYYY-MM-DD`): only rows whose `date` is on or after `From` and on or before `To`. Both days are included
  - `Keyword`: only rows whose note **or** category name contains the text. Not case-sensitive (and not accent-sensitive, from the column collation). `%`, `_` and `\` in the keyword are normal characters, not wildcards. A row that matches in both the note and the category name appears once
- Order: by `Sort` and `Order`.
  - `date` (the default): `date`, then `created_at` descending, then `id` descending
  - `amount`: `amount`, then `date` descending, then `created_at` descending, then `id` descending
  - `Order` asc or desc only turns the first column. The tie-breakers always go newest first, so the order is the same on every call
- Page: `Size` rows, starting at row `(Page - 1) * Size` (pages count from 1). A page past the end is an empty list. `total` does not depend on the page
- if there is nothing to return, return an empty list (not `nil`), total 0 and no error

### Update(userID, id, input)

Replaces `amount`, `type`, `date`, `note` and the category of this user's row and returns the row as stored. `id` and `created_at` do not change. If no row with this id belongs to this user return `ErrNotFound`, and change nothing. Saving the same values again is fine (it is not an error even though MySQL changes 0 rows).

### Delete(userID, id)

Deletes this user's row. If no row with this id belongs to this user return `ErrNotFound`, and change nothing.

### Summary(userID, filter)

Adds up this user's rows per category, only the rows whose `date` is in the filter's range (`From` and `To`, both optional, both days included).
- Returns one `CategoryTotal{ID, Name, Type, IsArchived, Total, Count}` for every category that has at least one row in the range. Categories without rows are not listed. An archived category is listed, with `IsArchived` true
- The rows are ordered by `Total` descending, then by category `id`
- `TotalIncome` is the sum of the rows of income categories and `TotalExpense` of expense categories. If there are none of a kind, that total is 0. The totals are the sums of the listed rows, so they always agree
- `ByCategory` is an empty list (not `nil`) when there is nothing to add up
- Other users' rows are not counted. `Balance` is **not** set here (the service calculates it)

### Count(userID, filter)

Returns how many of this user's rows match the filter, as one number. The export asks for it first, to refuse a file that would be too big before anything is written. The filter is an `ExportFilter`. The service has already checked it, so the repository only builds the SQL.
- Only this user's rows are counted. Another user's rows are never counted
- Filters (all optional, all combined with AND):
  - `Type` empty: both types. `income` or `expense`: only that type
  - `CategoryID` not 0: only rows of that category
  - `From` / `To` (`YYYY-MM-DD`): only rows whose `date` is on or after `From` and on or before `To`. Both days are included
  - `Keyword`: only rows whose note **or** category name contains the text. Not case-sensitive (and not accent-sensitive, from the column collation). `%`, `_` and `\` in the keyword are normal characters, not wildcards. A row that matches in both the note and the category name is counted once
- `Sort` and `Order` do not change the number. There is no paging: every matching row is counted
- No matching rows: 0 and no error

### Stream(userID, filter, limit, yield)

Reads this user's matching rows from the database one at a time and gives each one to the `yield` function, instead of returning a list. A big export is never kept in memory. The filter is an `ExportFilter`.
- Which rows: this user's rows that match the filter. The filter rules are the same as in `Count` above (`Type`, `CategoryID`, `From`, `To`, `Keyword`, all combined with AND). Another user's rows are never given
- What each row has: `id`, `amount`, `type`, `date` as text `YYYY-MM-DD`, `note`, `created_at`, and its category as `Category{ID, Name, IsArchived}`. `IsArchived` is true for an archived category: a row keeps showing its category after it is archived
- Order: by `Sort` and `Order`
  - `date` (the default): `date`, then `created_at` descending, then `id` descending
  - `amount`: `amount`, then `date` descending, then `created_at` descending, then `id` descending
  - `Order` asc or desc only turns the first column. The tie-breakers always go newest first, so the order is the same on every call
- `limit`: at most `limit` rows are given. If there are more matching rows, the first `limit` of the order above are given
- Stopping early:
  - if `yield` returns an error, the reading stops at once (`yield` is not called again) and `Stream` returns that same error
  - if the context is cancelled (for example the client went away), `Stream` returns an error that matches `context.Canceled`
- No matching rows: `yield` is never called, and there is no error

### Not tested here

- Validation of amount, type and note before saving: the service (unit tests)
- Two requests changing the same row at the same moment: needs concurrent requests
- Checking that `page`, `size`, `sort`, `order`, the dates and the keyword are valid: the service (unit tests). Here they are always valid values
- How fast the `LIKE '%text%'` search is on a large table (it reads the user's rows; no index helps)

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

  Category: Note
    N1  a normal note                                          [if userExists]
    N2  empty                                                  [single] [if userExists]

  Category: Date
    DT1  a normal day, e.g. "2026-03-15"                       [if userExists]
    DT2  a leap day, "2024-02-29"                              [single] [if userExists]
    DT3  empty                                                 [error] [if userExists]  -> an error from the database (date)
    DT4  not a real day, "2026-02-30"                          [error] [if userExists]  -> an error from the database (date)

  Category: Category
    K1  the built-in "Other" category of the right type        [if userExists]
    K2  an id that no category has                             [error] [if userExists]  -> an error from the database (foreign key)
```

Extra checks:
- **Normal (U1 x T1 x A2 x N1 x K1):** no error; `id` is greater than 0; the fields equal the input (the `date` comes back as `"2026-03-15"`); `created_at` is set; `category` is `{id, name: "Other", is_archived: false}`; `GetByID` finds the same row for this user; the other user does not see it.
- **T2, A1, N2, DT2:** the saved values come back unchanged (N2: empty note is `""`, DT2: the date is `"2024-02-29"`).
- **Every error frame:** the error is not `nil`, the returned transaction is empty, and the table has no row.

Frames: normal 1, T2 1, A1 1, N2 1, DT2 1, T3 1, A3 1, DT3 1, DT4 1, U2 1, K2 1 = **11**

(The frame ids are not renumbered after the title was removed, so the test names stay the same. There is no `L` series any more. The `DT` frames are new.)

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

Extra check on the found frames: all fields equal what was stored (including the `date` text), `created_at` is set, and `category` has the stored category's id and name.

Frames: G1 x O1 x A1 = 1, G1 x O2 `[single]` 1, G1 x A2 `[single]` 1, G2 1, G3 1 = **5**

### 2.3 List

Every frame uses the typical value of the categories it does not mention: no filter, default sort (`date`, newest first), page 1 with a size large enough for all the rows.

```
Environment: Transactions table
  Category: Rows of this user
    R1  none (the other user has rows)                         [property noRows]
    R2  one income and two expense rows on different days      [property hasRows]
        (the order of `created_at` is the opposite of the order of `date`, to show that the day decides)
    R3  rows with the same day and the same second             [single] [if hasRows]
    R4  rows with the same day, different seconds              [single] [if hasRows]

  Category: Rows of other users
    X1  none
    X2  the other user has income and expense rows             [if hasRows]  (must not appear)

Parameter: filter
  Category: Type and category
    F1  empty                                                  [if hasRows]  -> every row of this user
    F2  income                                                 [if hasRows]  -> only income
    F3  expense                                                [if hasRows]  -> only expense
    F4  income, but this user has only expense rows            [single] -> empty list
    F5  a category id, used by some of this user's rows        [single] [if hasRows] -> only the rows of that category

  Category: Date range (rows on 3 Jan, 15 Jan, 31 Jan and 1 Feb)
    D1  none
    D2  only from 15 Jan                                       [single] -> 15 Jan, 31 Jan, 1 Feb (the day itself is included)
    D3  only to 31 Jan                                         [single] -> 3 Jan, 15 Jan, 31 Jan (the day itself is included)
    D4  from and to are both 15 Jan                            [single] -> only the 15 Jan row
    D5  a range with no rows, e.g. March                       [single] -> empty list, total 0

  Category: Keyword
    K1  none
    K2  matches a note, in another case ("TAXI" finds "taxi to airport")   [single]  (the other user's row with the same note is not returned)
    K3  matches only the category name (the note does not have it)         [single]
    K4  "50%" (a percent sign)                                 [single] -> finds "50% off", not "500 off"
    K5  "a_b" (an underscore)                                  [single] -> finds "a_b", not "axb"
    K6  a backslash                                            [single] -> finds the note that has it
    K7  matches nothing                                        [single] -> empty list, total 0
    K8  matches the note and the category name of the same row [single] -> the row appears once
    K9  "cafe" and a note "Café"                               [single] -> found (not accent-sensitive)

  Category: Sorting
    S1  default (date, newest first)                           (same as R2 x F1)
    S2  date, asc                                              [single] -> oldest day first (ties: newest recorded first)
    S3  amount, desc                                           [single]
    S4  amount, asc                                            [single]
    S5  amount, asc, two rows with the same amount on different days   [single] -> the newer day first

  Category: Page (5 rows, size 2)
    P1  page 1                                                 [single] -> rows 1 and 2, total 5
    P2  page 2                                                 [single] -> rows 3 and 4, total 5
    P3  page 3                                                 [single] -> row 5 only, total 5
    P4  page 4 (past the end)                                  [single] -> empty list, total still 5
    P5  type filter + page 1, size 1 (3 rows are income)       [single] -> 1 row, total 3 (the total counts all matching rows)

  Category: Everything together
    C1  type + category + range + keyword + sort amount asc + page 2, size 1   [single]
```

Extra checks:
- **R1 (no rows):** the result is an empty list, **not** `nil`, total 0, and no error.
- **R2 x F1:** the result has exactly this user's 3 rows, newest `date` first (not newest `created_at`).
- **R3:** rows with the same `date` and the same `created_at` come back with the higher `id` first.
- **R4:** rows with the same `date` come back with the later `created_at` first.
- **F2 / F3:** every returned row has that type and the order is still newest first.
- **X2:** no row of the other user is in any result.
- **S2 to S4:** the amounts (or the days) are in the expected order. Rows with the same amount and day keep the newest-recorded-first order.
- **P1 to P3:** the three pages together are the whole list: no row twice and none missing.
- **K frames:** the total equals the number of rows found.

Frames: R1 1, R2 x X2 x F1 1, R2 x X2 x F2 1, R2 x X2 x F3 1, R3 1, R4 1, F4 1, F5 1, D2 to D5 4, K2 to K9 8, S2 to S5 4, P1 to P5 5, C1 1 = **30**

### 2.4 Update

```
Environment: Transactions table
  Category: The row that is changed
    W1  exists and belongs to this user                        [property rowIsMine]
    W2  no row with this id                                    [error]  -> ErrNotFound
    W3  exists but belongs to another user                     [error]  -> ErrNotFound

Parameter: New values
  Category: Values
    V1  different from the stored ones (all fields, including the date, and another category)   [if rowIsMine]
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
    S1  none (the other user has rows)                         -> totals 0 and 0, by_category is an empty list (not nil)
    S2  only income rows                                       [single] -> expense is 0
    S3  only expense rows                                      [single] -> income is 0
    S4  income and expense rows, and the other user has rows   [property hasBoth]  -> sums of this user's rows only
    S5  amounts above 2^31 that add up to more than 2^32       [single] -> exact sums (no overflow)

  Category: The category rows
    C1  two categories of one type, with 2 and 1 rows          [single] -> one row each, with the right total and count
    C2  a category that was archived                           [single] -> listed, is_archived true
    C3  two categories with the same total                     [single] -> the lower category id first

Parameter: Date range (rows on 3 Jan, 15 Jan, 31 Jan and 1 Feb)
  Category: From and to
    R1  none
    R2  only from 15 Jan                                       [single] -> 15 Jan, 31 Jan and 1 Feb are counted
    R3  only to 31 Jan                                         [single] -> 3 Jan, 15 Jan and 31 Jan are counted
    R4  from and to are both 15 Jan                            [single] -> only that day is counted
    R5  a range with no rows                                   [single] -> totals 0 and 0, empty list
```

Extra checks:
- `Balance` is 0 in every frame (the repository does not set it).
- **S4:** the by_category rows are in the order of `Total` descending, income and expense together, and they add up to the totals.
- **S1 to S5, C1 to C3:** no date range is given. The range frames R2 to R5 add the range to a table with four rows on different days.

Frames: S1 to S5 = 5, C1 to C3 = 3, R2 to R5 = 4 = **12**

### 2.7 Schema rule: cascade delete

```
Environment: Users and transactions
  Category: A user is deleted
    X1  the user has 2 rows, another user has 1 row           [single]
        -> the 2 rows are gone, the other user's row is still there
```

The delete is done with plain SQL (`DELETE FROM users WHERE id = ?`), because the repository has no way to delete a user. This checks the `ON DELETE CASCADE` rule in migration 002.

Frames: **1**

### 2.8 Count

Every frame uses the typical value of the categories it does not mention: no filter.

```
Environment: Transactions table
  Category: Rows of this user
    N1  none (the other user has rows)                         -> 0
    N2  one income and two expense rows, and the other user has rows too   [property hasRows]  -> 3 (the other user's rows are not counted)

Parameter: filter
  Category: Type and category
    F2  income                                                 [single] [if hasRows]  -> only the income rows
    F5  a category id, used by some of this user's rows        [single] [if hasRows]  -> only the rows of that category
  Category: Date range (rows on 3 Jan, 15 Jan, 31 Jan and 1 Feb)
    D1  from 15 Jan and to 31 Jan                              [single]  -> 2 (both days included)
  Category: Keyword
    K2  matches a note, in another case                        [single]  (the other user's row with the same note is not counted)
    K3  matches only the category name                         [single]
    K4  "50%" (a percent sign)                                 [single] -> counts "50% off", not "500 off"
  Category: Everything together
    C1  type + category + range + keyword                      [single]
```

Extra check: for every filter above, the number equals the number of rows that `Stream` gives for the same filter.

Frames: N1, N2, F2, F5, D1, K2, K3, K4, C1 = **9**

### 2.9 Stream

Every frame uses the typical value of the categories it does not mention: no filter, default sort (`date`, newest first), a limit large enough for all the rows. A helper collects the rows given to `yield`.

```
Environment: Transactions table
  Category: Rows of this user
    R1  none (the other user has rows)                         -> `yield` never called, no error
    R2  one income and two expense rows on different days, and the other user has rows too   [property hasRows]
        (the order of `created_at` is the opposite of the order of `date`, to show that the day decides)
        -> only this user's 3 rows, newest `date` first

Parameter: filter
  Category: Type and category
    F2  income                                                 [single] [if hasRows]  -> only income
    F5  a category id, used by some of this user's rows        [single] [if hasRows]  -> only the rows of that category
  Category: Date range (rows on 3 Jan, 15 Jan, 31 Jan and 1 Feb)
    D1  from 15 Jan and to 31 Jan                              [single]  -> 15 Jan and 31 Jan, newest first
  Category: Keyword
    K2  matches a note, in another case                        [single]
    K3  matches only the category name                         [single]
    K4  "50%" (a percent sign)                                 [single] -> finds "50% off", not "500 off"
  Category: Sorting
    S2  date, asc                                              [single] -> oldest day first (ties: newest recorded first)
    S4  amount, asc                                            [single]
    S5  amount, asc, two rows with the same amount on different days   [single] -> the newer day first
  Category: Everything together
    C1  type + category + range + keyword + sort amount asc    [single]

Parameter: limit
  Category: Limit
    L1  smaller than the number of rows (2 of 3)               [single] -> the first 2 rows of the order, not more

Environment: The row's category
  Category: Category state
    A2  a row whose category is archived                       [single] -> still given, with is_archived true

Parameter: yield and context
  Category: Behaviour of the caller
    Y1  yield returns an error on the 2nd row                  [error] -> Stream returns that same error, yield was called 2 times only
    Q1  the context is already cancelled                       [error] [single] -> an error that matches context.Canceled, yield never called
```

Extra checks:
- **R2:** the rows have all the fields stored (`id`, `amount`, `type`, `date` text, `note`, `created_at`, category `id` and `name`), the same as `List` gives.
- **C1:** the number of rows equals `Count` for the same filter.
- **Every filter frame:** no row of the other user is given.

Frames: R1, R2, F2, F5, D1, K2, K3, K4, S2, S4, S5, C1, L1, A2, Y1, Q1 = **16**

---

## 3. Frame count

| Method | Frames |
|---|---|
| Create | 11 |
| GetByID | 5 |
| List | 30 |
| Update | 5 |
| Delete | 3 |
| Summary | 12 |
| Schema rule (cascade) | 1 |
| Count | 9 |
| Stream | 16 |
| **Total** | **92** |
