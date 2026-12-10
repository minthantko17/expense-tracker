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

---

## 1. Method descriptions (business rules)

Plain rules. "Error" means a returned error value.

### validate(input): shared by Create and Update

Cleans up and checks one transaction's input. Checks run in the order below. The **first** problem found is returned, the rest are ignored.

1. Remove spaces at the start and end of `title` and `note`.
2. If `title` is empty (or only spaces): error `title is required`.
3. If `title` is longer than 255 **characters**: error `title must be at most 255 characters`. (Characters, not bytes: `あ` counts as 1.)
4. If `amount` is 0 or less: error `amount must be greater than 0`. (Amount is in cents.)
5. If `type` is not exactly `income` or `expense`: error `type must be 'income' or 'expense'`. (`Income` is not accepted.)
6. If `note` is longer than 255 characters: error `note must be at most 255 characters`. (`note` may be empty.)
7. Otherwise: return the cleaned input (trimmed title and note).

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

1. If `filter.Type` is empty: no type filter, return all of the user's transactions.
2. If `filter.Type` is `income` or `expense`: return only that type.
3. If `filter.Type` is anything else: error `type must be 'income' or 'expense'`. The repository is not called.
4. `filter.CategoryID` is passed to the repository unchanged. The service does not check it (the gateway rejects ids that are not positive, and an unknown id simply matches nothing).
5. Return the repository's list as it is (same items, same order). An empty list is not an error.
6. If the repository fails, return its error unchanged.

### GetByID(userID, id)

1. Ask the repository for transaction `id` of `userID` and return it.
2. If not found or any other failure, return the repository's error unchanged. (No validation, no changes.)

### Delete(userID, id)

1. Ask the repository to delete transaction `id` of `userID`. Return no error if it worked.
2. If not found or any other failure, return the repository's error unchanged.

### Summary(userID)

1. Get `TotalIncome` and `TotalExpense` for `userID` from the repository.
2. Set `Balance = TotalIncome - TotalExpense`. The service always calculates this itself and ignores any balance the repository sent. Balance can be negative.
3. If the repository fails, return its error unchanged (and an empty summary).

### Not this service's job (do not test here)

- "Another user's row is not found": the repository's `WHERE user_id=?` (integration test).
- "Another user's category looks like not found": the category repository's visibility rule (integration test).
- Turning errors into HTTP status codes (for example `ErrCategoryArchived` -> 409): the gateway's `writeError` (handler test).
- Reading `userID` from the token: the auth middleware.

---

## 2. TSL per method

### 2.1 validate (the detailed one: all input rules are tested here)

```
Parameter: Title
  Category: Title length (after removing end spaces)
    T1  empty string                          [error]  -> "title is required"
    T2  only spaces                           [error]  -> "title is required"
    T3  1 character                           [single]
    T4  typical, e.g. "Lunch"
    T5  exactly 255 characters                [single]
    T6  256 characters                        [error]  -> "title must be at most 255 characters"
    T7  255 multi-byte chars (765 bytes), "あ" [single]  (must pass: counts characters, not bytes)
    T8  typical, with spaces around           [single]  (output must be trimmed)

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

Parameter: Note
  Category: Note length (after removing end spaces)
    N1  empty string
    N2  typical, e.g. "with friends"
    N3  exactly 255 characters                [single]
    N4  256 characters                        [error]  -> "note must be at most 255 characters"
    N5  255 characters with spaces around     [single]  (raw length over 255, but valid after trimming)

Parameter: Several problems at once (checks the order of the rules)
  Category: Combination
    X1  title empty + amount 0 + type unknown          [single][error]  -> "title is required"
    X2  amount 0 + type unknown + note 256 characters  [single][error]  -> "amount must be greater than 0"
    X3  type unknown + note 256 characters             [single][error]  -> "type must be 'income' or 'expense'"
```

**Frames**

| Kind | Frames | Count |
|---|---|---|
| Normal: T4 x A4 x {Y1, Y2} x {N1, N2} | 4 combinations | 4 |
| `[single]` | T3, T5, T7, T8, A3, A5, N3, N5 | 8 |
| `[error]` (one each) | T1, T2, T6, A1, A2, Y3, Y4, Y5, N4 | 9 |
| `[single][error]` | X1, X2, X3 | 3 |
| **Total** | | **24** |

Without `[single]` and `[error]` the full product would be 8 x 5 x 5 x 5 = 1000 frames.

### 2.2 Create

```
Parameter: Input
  Category: Input state
    I1  valid                                 (use a Validate frame, e.g. T4/A4/Y1/N2, with a category_id)
    I2  valid, with spaces around title/note  [single]  (repository must get the trimmed values)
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
    I2  valid, with spaces around title/note  [single]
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

```
Parameter: Filter
  Category: Filter type
    F1  empty (no filter)                     [property validFilter]
    F2  income                                [property validFilter]
    F3  expense                               [property validFilter]
    F4  unknown, e.g. "transfer"              [error]   -> ValidationError, repository not called
    F5  wrong case, "Income"                  [error]   -> same
    F6  no type, but a category id (e.g. 5)   [single]  (the repository must receive category id 5)

Environment: Repository
  Category: Repository result
    R1  returns 2 items                       [if validFilter]  (same items, same order)
    R2  returns an empty list                 [single]          (no error, 0 items)
    R3  fails with an error, e.g. errBoom     [error]           -> same error returned
```

| Frames | Count |
|---|---|
| {F1, F2, F3} x R1 | 3 |
| F6 `[single]` | 1 |
| R2 `[single]` | 1 |
| R3 `[error]` | 1 |
| F4, F5 `[error]` | 2 |
| **Total** | **8** |

The oracle also checks that the repository received the same filter (type and category id) that was given.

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
```

| Frames | Count |
|---|---|
| I1 x {E1, E4} (zero/zero = no data, zero/expense = negative) | 2 |
| I2 x {E1, E2, E3, E4} | 4 |
| B2 `[single]` | 1 |
| R2 `[error]` | 1 |
| **Total** | **8** |

(R1 and B1 are combined into every normal frame. E2 and E3 are not combined with I1 because of `[if incomePositive]`.)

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

---

## 3. Frame count

| Method | Frames |
|---|---|
| validate | 24 |
| checkCategory | 6 |
| Create | 5 |
| Update | 7 |
| List | 8 |
| GetByID | 3 |
| Delete | 3 |
| Summary | 8 |
| **Total** | **64** |