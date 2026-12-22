# TransactionService: contract and TSL (Category-Partition)

Source: internal/src/services/transaction.go

## 0. How to read the TSL

TSL = Test Specification Language (Category-Partition method). For each method:

1. **Parameters / environment**: what the method receives, and what the outside world does (here: what the repository returns).
2. **Categories**: the different aspects of each parameter that can change the method's behaviour.
3. **Choices**: the groups of values inside a category. Every value in a group behaves the same way.
4. **Annotations**:

| Annotation | Meaning |
|---|---|
| `[error]` | An invalid situation. The method must return an error. Tested in a frame **alone** (not mixed with other choices), so we know which choice caused the error |
| `[single]` | A special or boundary value. Tested in **one frame only**; the other categories use a typical value. Keeps the number of frames small |
| `[property X]` | Gives this choice a label `X` |
| `[if X]` | This choice is only combined with choices that have the label `X` |

A **test frame** = one choice from each category (after the rules above). Each frame becomes one test case.

Every frame also checks the same things (the "oracle"), so they are not repeated below:
- the repository received the same `userID` (and `id`) that the caller gave
- the repository was called **only if** the input was valid
- when the category lookup is called, it received the same `userID` and the `category_id` of the input
- for `List` and `Summary`: when the input is rejected, the repository was **not** called

---

## 1. Method descriptions (business rules)

Plain rules. "Error" means a returned error value.

### validate(input): shared by Create and Update

Cleans up and checks one transaction's input. Checks run in the order below. The **first** problem found is returned, the rest are ignored.

1. Remove spaces at the start and end of `note`.
   Also remove spaces at the start and end of `date`.
2. If `amount` is 0 or less: error `amount must be greater than 0`. (Amount is in cents.)
3. If `type` is not exactly `income` or `expense`: error `type must be 'income' or 'expense'`. (`Income` is not accepted.)
4. If `date` is empty (after trimming): error `date is required`.
5. If `date` is not a real calendar day written as `YYYY-MM-DD` (for example `2026-1-5` or `2026-02-30`): error `date must be a real day in the form YYYY-MM-DD`. (`2024-02-29` is real, a leap day.)
6. If `note` is longer than 255 characters: error `note must be at most 255 characters`. (`note` may be empty.)
7. Otherwise: return the cleaned input (trimmed note and date).

All errors above are `*entities.ValidationError`. `validate` does **not** look at `category_id`: that is `checkCategory`'s job.

### checkCategory(userID, input, currentCategoryID): shared by Create and Update

Decides whether the category in the input may be used. `currentCategoryID` is the category the transaction already has (0 for a new transaction). Checks run in the order below, the **first** problem found is returned.

1. If `category_id` is 0 or less: error `category_id is required` (`ValidationError`). The category lookup is not called.
2. Look the category up for `userID`. If the lookup fails, return its error unchanged (for example `ErrCategoryNotFound`, which is also what another user's category looks like).
3. If the category's type is not the input's `type`: error `category type must match transaction type` (`ValidationError`).
4. If the category is archived **and** its id is not `currentCategoryID`: error `ErrCategoryArchived`. (Keeping the archived category a transaction already has is allowed. Switching to one is not.)
5. Otherwise: no error.

The type rule (3) comes before the archived rule (4).

### Create(userID, input)

1. Run `validate`. If it fails, return its error. Nothing else is called.
2. Run `checkCategory` with `currentCategoryID` 0. If it fails, return its error. The repository is not called.
3. Otherwise save the **cleaned** input (including `category_id`) for `userID` through the repository and return the saved transaction.
4. If the repository fails, return its error unchanged (and an empty transaction).

### Update(userID, id, input)

1. Run `validate`. If it fails, return its error. Nothing else is called.
2. Load the current transaction `id` of `userID` from the repository. If that fails (`ErrNotFound` or anything else), return the error unchanged. The category is not checked and nothing is updated.
3. Run `checkCategory` with the current transaction's category id. If it fails, return its error. Nothing is updated.
4. Otherwise update transaction `id` of `userID` with the **cleaned** input and return the updated transaction.
5. If the update fails (`ErrNotFound` or any other error), return that error unchanged (and an empty transaction).
6. The service does **not** decide itself whether `id` belongs to the user. That is the repository's job.

### List(userID, filter)

Returns one **page** of the user's transactions. Checks run in the order below, the **first** problem found is returned and the repository is not called.

1. If `filter.Type` is anything other than empty, `income` or `expense`: error `type must be 'income' or 'expense'`.
2. Date range (`filter.From`, `filter.To`, both optional, both ends included):
   - a value that is not a real day written as `YYYY-MM-DD`: error `from must be a real day in the form YYYY-MM-DD` (or `to must be ...`);
   - `from` later than `to`: error `from must not be after to`. (The same day for both is allowed.)
3. Remove spaces at the start and end of `filter.Keyword`. If it is longer than 100 characters: error `keyword must be at most 100 characters`. A keyword that is only spaces becomes empty, which means no search.
4. Defaults: `size` 0 becomes 20, an empty `sort` becomes `date`, an empty `order` becomes `desc`.
5. Paging and sorting values:
   - `page` must be between 1 and 1,000,000 (pages count from 1; the service does not default it, the gateway sends 1 when the client gives none): error `page must be between 1 and 1000000`;
   - `size` must be between 1 and 100: error `size must be between 1 and 100`;
   - `sort` must be `date` or `amount`: error `sort must be 'date' or 'amount'`;
   - `order` must be `asc` or `desc`: error `order must be 'asc' or 'desc'`.
6. The repository receives the **normalised** filter (trimmed keyword, defaults filled in, the rest unchanged, including `CategoryID`). The service does not check `CategoryID` (the gateway rejects ids that are not positive, and an unknown id simply matches nothing).
7. The repository returns the items of the page and `total` (all the rows that match). The service returns them as a page: same items in the same order, `page` and `size` as used, `total`, `total_pages` (rounded up, 0 when there is no row), `is_first` (page is 1) and `is_last` (no page after this one). An empty list is not an error and `items` is `[]`, never null.
8. If the repository fails, return its error unchanged (and an empty page).

All the errors above are `*entities.ValidationError`.

### GetByID(userID, id)

1. Ask the repository for transaction `id` of `userID` and return it.
2. If not found or any other failure, return the repository's error unchanged. (No validation, no changes.)

### Delete(userID, id)

1. Ask the repository to delete transaction `id` of `userID`. Return no error if it worked.
2. If not found or any other failure, return the repository's error unchanged.

### Summary(userID, filter)

1. Check the date range of the filter with the same rules as the list (step 2 of `List`): a bad `from` or `to`, or `from` later than `to`, is a `ValidationError` and the repository is not called.
2. Get `TotalIncome`, `TotalExpense` and `ByCategory` for `userID` and the filter from the repository. The filter is passed unchanged.
3. Set `Balance = TotalIncome - TotalExpense`. The service always calculates this itself and ignores any balance the repository sent. Balance can be negative.
4. `ByCategory` is returned as the repository gave it (same rows, same order).
5. If the repository fails, return its error unchanged (and an empty summary).

### Export(userID, filter, yield)

Gives **every** transaction of the user that matches the filter to the `yield` function, one at a time, in the order of the filter's `sort` and `order` (for the CSV export). Nothing is collected in memory. Checks run in the order below, the **first** problem found is returned, and when a check fails neither `Count` nor `Stream` is called.

1. If `filter.Type` is anything other than empty, `income` or `expense`: error `type must be 'income' or 'expense'`.
2. Date range (`filter.From`, `filter.To`, both optional, both ends included):
   - a value that is not a real day written as `YYYY-MM-DD`: error `from must be a real day in the form YYYY-MM-DD` (or `to must be ...`);
   - `from` later than `to`: error `from must not be after to`. (The same day for both is allowed.)
3. Remove spaces at the start and end of `filter.Keyword`. If it is longer than 100 characters: error `keyword must be at most 100 characters`. A keyword that is only spaces becomes empty, which means no search.
4. Sorting: an empty `sort` becomes `date`, an empty `order` becomes `desc`. Then:
   - `sort` must be `date` or `amount`: error `sort must be 'date' or 'amount'`;
   - `order` must be `asc` or `desc`: error `order must be 'asc' or 'desc'`.
5. Ask the repository to count the rows that match (`Count`, with the **normalised** filter). If it fails, return its error unchanged. Nothing is streamed.
6. If the count is more than the limit (100,000 by default, `WithMaxExportRows` changes it): error `too many rows to export (max 100000), narrow the filters`. Nothing is streamed. A count equal to the limit is allowed.
7. Otherwise call `Stream` with the normalised filter, the limit and `yield`, and return its error unchanged. (The repository gives the rows to `yield` in order. An error from `yield` stops the reading and is returned.)
8. Steps 1 to 6 finish before the first call of `yield`. So an error returned **without** any call of `yield` means nothing was exported yet. The gateway relies on this to send a normal error response.

The errors of steps 1 to 4 and 6 are `*entities.ValidationError`. The service does not check `CategoryID`: the gateway rejects ids that are not positive, and an unknown id simply matches nothing. `ExportFilter` has no `page` or `size`, so there is nothing to check or default for them.

### Not this service's job (do not test here)

- "Another user's row is not found": the repository's `WHERE user_id=?` (integration test).
- The SQL itself: filtering by date, keyword (case, `%` and `_` as normal characters, category name), sorting, `LIMIT/OFFSET`, `COUNT` and the per-category sums (repository integration test).
- Building the page numbers from `total` (`total_pages`, `is_first`, `is_last`) is `entities.NewPage`: it has its own spec, `page.tsl.md`. Here only a few frames check that `List` uses it.
- "Another user's category looks like not found": the category repository's visibility rule (integration test).
- Turning errors into HTTP status codes (for example `ErrCategoryArchived` -> 409): the gateway's `writeError` (handler test).
- Reading `userID` from the token: the auth middleware.

---

## 2. TSL per method

### 2.1 validate (the detailed one: all input rules are tested here)

```
Parameter: Amount
  Category: Amount value
    A1  negative, e.g. -1                     [error]  -> "amount must be greater than 0"
    A2  zero                                  [error]  -> "amount must be greater than 0"
    A3  1 (smallest valid)                    [single]
    A4  typical, e.g. 1250
    A5  largest int64                         [single]

Parameter: Type
  Category: Type value
    Y1  income
    Y2  expense
    Y3  empty string                          [error]  -> "type must be 'income' or 'expense'"
    Y4  unknown, e.g. "transfer"              [error]  -> same
    Y5  wrong case, "Income"                  [error]  -> same

Parameter: Date
  Category: Date value (after removing end spaces)
    D1  typical, e.g. "2026-03-15"
    D2  empty string                          [error]  -> "date is required"
    D3  only spaces                           [error]  -> "date is required"  (spaces are removed first)
    D4  wrong shape, e.g. "2026-1-5"          [error]  -> "date must be a real day in the form YYYY-MM-DD"
    D5  not a real day, e.g. "2026-02-30"     [error]  -> same
    D6  leap day "2024-02-29"                 [single]
    D7  valid with spaces around              [single]  (the repository must get the trimmed date)

Parameter: Note
  Category: Note length (after removing end spaces)
    N1  empty string
    N2  typical, e.g. "with friends"
    N3  exactly 255 characters                [single]
    N4  256 characters                        [error]  -> "note must be at most 255 characters"
    N5  255 characters with spaces around     [single]  (raw length over 255, but valid after trimming)

Parameter: Several problems at once (checks the order of the rules)
  Category: Combination
    X2  amount 0 + type unknown + note 256 characters  [single][error]  -> "amount must be greater than 0"
    X3  type unknown + note 256 characters             [single][error]  -> "type must be 'income' or 'expense'"
    X4  date wrong + note 256 characters               [single][error]  -> "date must be a real day in the form YYYY-MM-DD"
```

**Frames**

| Kind | Frames | Count |
|---|---|---|
| Normal: A4 x {Y1, Y2} x D1 x {N1, N2} | 4 combinations | 4 |
| `[single]` | A3, A5, D6, D7, N3, N5 | 6 |
| `[error]` (one each) | A1, A2, Y3, Y4, Y5, D2, D3, D4, D5, N4 | 10 |
| `[single][error]` | X2, X3, X4 | 3 |
| **Total** | | **23** |

Without `[single]` and `[error]` the full product would be 5 x 5 x 7 x 5 = 875 frames.

(The frame ids are not renumbered after the title was removed, so the ids of the tests stay the same. There is no `T` series and no `X1` any more. The `date` frames are new: D1 to D7 and X4.)

### 2.2 Create

```
Parameter: Input
  Category: Input state
    I1  valid                                 (use a Validate frame, e.g. A4/Y1/D1/N2, with a category_id)
    I2  valid, with spaces around the note    [single]  (repository must get the trimmed note)
    I3  invalid, e.g. amount 0                [error]   -> ValidationError, category lookup and repository not called
        (all the detailed invalid cases are covered in 2.1)

Environment: Category check
  Category: Category result
    K1  category can be used
    K2  category is rejected, e.g. ErrCategoryNotFound   [error]   -> same error returned, empty Transaction, repository not called
        (all the detailed category cases are covered in 2.8)

Environment: Repository
  Category: Repository result
    R1  saves the transaction (returns it)
    R2  fails with an error, e.g. errBoom     [error]   -> same error returned, empty Transaction
```

Extra checks: the repository receives the input **with** its `category_id`, and the category lookup receives that same `category_id` and the user's id.

| Frames | Count |
|---|---|
| I1 x K1 x R1 | 1 |
| I2 `[single]` | 1 |
| I3 `[error]` | 1 |
| K2 `[error]` | 1 |
| R2 `[error]` | 1 |
| **Total** | **5** |

### 2.3 Update

```
Parameter: Input
  Category: Input state
    I1  valid
    I2  valid, with spaces around the note    [single]
    I3  invalid, e.g. amount 0                [error]   -> ValidationError, nothing else called

Environment: Repository, loading the current transaction
  Category: Load result
    G1  finds it (it has a category)
    G2  fails, e.g. not found (ErrNotFound)   [error]   -> same error returned, empty Transaction, category not checked, nothing updated
        (any other load error takes the same path: it is returned unchanged)

Environment: Category check
  Category: Category result
    K1  category can be used
    K2  category is rejected, e.g. ErrCategoryArchived   [error]   -> same error returned, empty Transaction, nothing updated
        (all the detailed category cases are covered in 2.8)

Environment: Repository, saving the update
  Category: Update result
    U1  updates the row (returns it)
    U2  not found (entities.ErrNotFound)      [error]   -> errors.Is(err, ErrNotFound), empty Transaction
    U3  other error, e.g. errBoom             [error]   -> same error returned, empty Transaction
```

Extra checks: `checkCategory` receives the **current** transaction's category id (frame I1: the current category is 5 and the input also uses 5, so an archived 5 would still be accepted. That rule itself is tested in 2.8).

| Frames | Count |
|---|---|
| I1 x G1 x K1 x U1 | 1 |
| I2 `[single]` | 1 |
| I3 `[error]` | 1 |
| G2 `[error]` | 1 |
| K2 `[error]` | 1 |
| U2 `[error]` | 1 |
| U3 `[error]` | 1 |
| **Total** | **7** |

### 2.4 List

Every frame uses the typical value of the categories it does not mention: no category, no dates, no keyword, `page` 1, `size` 0 (default), `sort` and `order` empty (defaults).

```
Parameter: Filter type
  Category: Filter type
    F1  empty (no filter)                     [property validFilter]
    F2  income                                [property validFilter]
    F3  expense                               [property validFilter]
    F4  unknown, e.g. "transfer"              [error]   -> ValidationError, repository not called
    F5  wrong case, "Income"                  [error]   -> same
    F6  no type, but a category id (e.g. 5)   [single]  (the repository must receive category id 5)

Parameter: Page number
  Category: Page
    G1  1 (first page)
    G2  2                                     [single]  (passed to the repository unchanged)
    G3  1,000,000 (largest allowed)           [single]
    G4  0                                     [error]   -> "page must be between 1 and 1000000"
    G5  -1                                    [error]   -> same
    G6  1,000,001                             [error]   -> same

Parameter: Page size
  Category: Size
    Z1  0 (not given)                         (the repository must receive 20)
    Z2  50                                    [single]  (passed unchanged)
    Z3  1 (smallest allowed)                  [single]
    Z4  100 (largest allowed)                 [single]
    Z5  -1                                    [error]   -> "size must be between 1 and 100"
    Z6  101                                   [error]   -> same

Parameter: Sorting
  Category: Sort
    S1  empty                                 (the repository must receive "date")
    S2  amount                                [single]
    S3  unknown, e.g. "name"                  [error]   -> "sort must be 'date' or 'amount'"
  Category: Order
    O1  empty                                 (the repository must receive "desc")
    O2  asc                                   [single]
    O3  unknown, e.g. "up"                    [error]   -> "order must be 'asc' or 'desc'"

Parameter: Date range
  Category: From and to
    D1  none
    D2  only from                             [single]  (passed unchanged)
    D3  only to                               [single]
    D4  from and to are the same day          [single]  (allowed)
    D5  from is not a day, e.g. "2026-1-5"    [error]   -> "from must be a real day in the form YYYY-MM-DD"
    D6  to is not a real day, "2026-02-30"    [error]   -> "to must be a real day in the form YYYY-MM-DD"
    D7  from later than to                    [error]   -> "from must not be after to"

Parameter: Keyword
  Category: Keyword
    W1  none
    W2  "  taxi  " (spaces around)            [single]  (the repository must receive "taxi")
    W3  only spaces                           [single]  (the repository must receive "", no search)
    W4  exactly 100 characters                [single]
    W5  101 characters                        [error]   -> "keyword must be at most 100 characters"

Environment: Repository
  Category: Repository result
    R1  returns 2 items, total 2              [if validFilter]  (same items, same order)
    R2  returns an empty list, total 0        [single]          (no error, items [] and not null)
    R3  fails with an error, e.g. errBoom     [error]           -> same error returned, empty page

  Category: Page numbers in the result
    V1  one page only (page 1, size 20, total 2)
    V2  a page in the middle (page 2, size 20, total 45)   [single]  -> total_pages 3, not first, not last
    V3  the last page (page 3, size 20, total 45)          [single]  -> total_pages 3, not first, is last
```

Oracle (besides the common one): the repository received the filter **after** the defaults and the trimming. The page returned has the same `page` and `size`, and the `total` of the repository.

| Frames | Count |
|---|---|
| {F1, F2, F3} x R1 x V1 (normal; also checks the defaults Z1, S1, O1, and that G1 passes unchanged) | 3 |
| F6 `[single]` | 1 |
| R2 `[single]` (total 0: total_pages 0, first and last) | 1 |
| R3 `[error]` | 1 |
| F4, F5 `[error]` | 2 |
| G2, G3 `[single]` | 2 |
| G4, G5, G6 `[error]` | 3 |
| Z2, Z3, Z4 `[single]` | 3 |
| Z5, Z6 `[error]` | 2 |
| S2, O2 `[single]` | 2 |
| S3, O3 `[error]` | 2 |
| D2, D3, D4 `[single]` | 3 |
| D5, D6, D7 `[error]` | 3 |
| W2, W3, W4 `[single]` | 3 |
| W5 `[error]` | 1 |
| V2, V3 `[single]` | 2 |
| **Total** | **34** |

Without `[single]` and `[error]` the full product would be far too large (6 x 5 x 6 x 3 x 3 x 7 x 5 x ... frames), which is why each special value is tested once.

### 2.5 GetByID

```
Environment: Repository
  Category: Repository result
    R1  finds the transaction                 (same transaction returned)
    R2  not found (entities.ErrNotFound)      [error]   -> errors.Is(err, ErrNotFound)
    R3  other error, e.g. errBoom             [error]   -> same error returned
```

Total: **3** frames (R1, R2, R3).

### 2.6 Delete

```
Environment: Repository
  Category: Repository result
    R1  deletes the row                       (no error)
    R2  not found (entities.ErrNotFound)      [error]   -> errors.Is(err, ErrNotFound)
    R3  other error, e.g. errBoom             [error]   -> same error returned
```

Total: **3** frames (R1, R2, R3).

### 2.7 Summary

```
Environment: Repository
  Category: Repository result
    R1  succeeds
    R2  fails with an error, e.g. errBoom     [error]   -> same error returned, empty Summary

  Category: Total income (from repository)
    I1  zero                                  [property incomeZero]
    I2  positive, e.g. 5000                   [property incomePositive]

  Category: Total expense compared with income
    E1  zero
    E2  positive and less than income         [if incomePositive]  -> Balance positive
    E3  equal to income                       [if incomePositive]  -> Balance 0
    E4  more than income                                           -> Balance negative

  Category: Balance field sent by the repository
    B1  not filled (0)
    B2  a wrong number, e.g. 999              [single]  -> must be ignored, Balance = income - expense

  Category: By-category rows from the repository
    C1  none
    C2  two rows                              [single]  -> returned in the same order

Parameter: Filter
  Category: Date range (the same rules as List 2.4)
    M1  none
    M2  from and to given                     [single]  (the repository must receive them unchanged)
    M3  from is not a day, e.g. "2026-1-5"    [error]   -> "from must be a real day in the form YYYY-MM-DD", repository not called
    M4  to is not a real day, "2026-02-30"    [error]   -> "to must be a real day in the form YYYY-MM-DD"
    M5  from later than to                    [error]   -> "from must not be after to"
```

| Frames | Count |
|---|---|
| I1 x {E1, E4} (zero/zero = no data, zero/expense = negative) | 2 |
| I2 x {E1, E2, E3, E4} | 4 |
| B2 `[single]` | 1 |
| R2 `[error]` | 1 |
| C2 `[single]` | 1 |
| M2 `[single]` | 1 |
| M3, M4, M5 `[error]` | 3 |
| **Total** | **13** |

(R1, B1, C1 and M1 are combined into every normal frame. E2 and E3 are not combined with I1 because of `[if incomePositive]`.)

### 2.8 checkCategory (the detailed one: all category rules are tested here)

```
Parameter: Input
  Category: category_id
    C1  0 or less (tested with 0)             [error]  -> "category_id is required", lookup not called
    C2  a positive id, e.g. 3                 [property hasId]

  Category: Transaction type
    Y1  expense                               [if hasId]
    Y2  income                                [if hasId]

Parameter: currentCategoryID
  Category: Current category of the transaction
    P1  0 (a new transaction)                 [if hasId]
    P2  another category, e.g. 9              [if hasId]
    P3  the same category as the input (3)    [if hasId]

Environment: Category lookup
  Category: Lookup result
    K1  finds an active category of type expense
    K2  fails, e.g. not found (ErrCategoryNotFound)   [error]   -> same error returned
        (any other lookup error takes the same path: it is returned unchanged)
    K3  finds an archived category of type expense
```

Rules for the frames:
- The normal frame is C2 x Y1 x P1 x K1: no error.
- Type mismatch: Y2 with an expense category (K1), error `category type must match transaction type`.
- Archived and not the current one: K3 x P2 gives `ErrCategoryArchived`. (A new transaction, P1, takes the same path, so it is not tested separately.)
- `[single]`: keeping the archived category (K3 x P3) is allowed.

| Frames | Count |
|---|---|
| C1 `[error]` | 1 |
| C2 x Y1 x P1 x K1 (normal) | 1 |
| K2 `[error]` | 1 |
| Y2 x K1 `[error]` (type mismatch) | 1 |
| K3 x P2 `[error]` (archived, switching to it) | 1 |
| K3 x P3 `[single]` (archived, keeping it: allowed) | 1 |
| **Total** | **6** |

Oracle for C1: the category lookup is **not** called. For every other frame it is called once.

Not tested on purpose (same code path as a frame above): negative ids, other lookup errors, archived category on a new transaction, switching to another active category, and the order of the type and archived rules.

### 2.9 Export

Every frame uses the typical value of the categories it does not mention: no category, no dates, no keyword, `sort` and `order` empty (defaults), a repository that counts 2 rows and streams them, and the default limit (100,000).

The filter rules are the same as `List` (2.4), so the frames use the same ids and messages. The paging frames (G, Z) do not exist here.

```
Parameter: Filter type
  Category: Filter type
    F1  empty (no filter)                     [property validFilter]
    F2  income                                [property validFilter]
    F3  expense                               [property validFilter]
    F4  unknown, e.g. "transfer"              [error]   -> ValidationError, Count and Stream not called
    F5  wrong case, "Income"                  [error]   -> same
    F6  no type, but a category id (e.g. 5)   [single]  (the repository must receive category id 5)

Parameter: Sorting
  Category: Sort
    S1  empty                                 (the repository must receive "date")
    S2  amount                                [single]
    S3  unknown, e.g. "name"                  [error]   -> "sort must be 'date' or 'amount'"
  Category: Order
    O1  empty                                 (the repository must receive "desc")
    O2  asc                                   [single]
    O3  unknown, e.g. "up"                    [error]   -> "order must be 'asc' or 'desc'"

Parameter: Date range
  Category: From and to
    D1  none
    D2  only from                             [single]  (passed unchanged)
    D3  only to                               [single]
    D4  from and to are the same day          [single]  (allowed)
    D5  from is not a day, e.g. "2026-1-5"    [error]   -> "from must be a real day in the form YYYY-MM-DD"
    D6  to is not a real day, "2026-02-30"    [error]   -> "to must be a real day in the form YYYY-MM-DD"
    D7  from later than to                    [error]   -> "from must not be after to"

Parameter: Keyword
  Category: Keyword
    W1  none
    W2  "  taxi  " (spaces around)            [single]  (the repository must receive "taxi")
    W3  only spaces                           [single]  (the repository must receive "", no search)
    W4  exactly 100 characters                [single]
    W5  101 characters                        [error]   -> "keyword must be at most 100 characters"

Environment: Repository
  Category: Row count (limit 3 in the tests, via WithMaxExportRows)
    R1  fewer rows than the limit             [if validFilter]  (the rows reach yield in the same order; Stream gets the limit)
    R2  exactly the limit                     [single]          (allowed)
    R3  one more than the limit               [error]           -> "too many rows to export (max 3), narrow the filters", Stream not called
    R4  one more than the default limit       [single][error]   -> "... (max 100000) ...": the default limit is 100,000
  Category: Count result
    C1  fails with an error, e.g. errBoom     [error]           -> same error returned, Stream not called
  Category: Stream result
    T1  fails with an error, e.g. errBoom     [error]           -> same error returned
```

Oracle (besides the common one): `Count` and `Stream` received the filter **after** the defaults and the trimming (the same filter for both), the user's id, and `Stream` received the limit. When the filter is rejected, neither is called.

| Frames | Count |
|---|---|
| {F1, F2, F3} x R1 (normal; also checks the defaults S1, O1, D1, W1) | 3 |
| F6 `[single]` | 1 |
| F4, F5 `[error]` | 2 |
| S2, O2 `[single]` | 2 |
| S3, O3 `[error]` | 2 |
| D2, D3, D4 `[single]` | 3 |
| D5, D6, D7 `[error]` | 3 |
| W2, W3, W4 `[single]` | 3 |
| W5 `[error]` | 1 |
| R2 `[single]` | 1 |
| R3 `[error]` | 1 |
| R4 `[single][error]` | 1 |
| C1 `[error]` | 1 |
| T1 `[error]` | 1 |
| **Total** | **25** |

Not tested here on purpose:
- The SQL (`WHERE`, `ORDER BY`, `LIMIT`) and `COUNT`: repository integration test.
- That an error from `yield` stops the reading: the repository's loop (integration test).
- The CSV file, the headers and the abort when the client disappears: `export.tsl.md` and the API integration test.

---

## 3. Frame count

| Method | Frames |
|---|---|
| validate | 23 |
| checkCategory | 6 |
| Create | 5 |
| Update | 7 |
| List | 34 |
| GetByID | 3 |
| Delete | 3 |
| Summary | 13 |
| Export | 25 |
| **Total** | **119** |