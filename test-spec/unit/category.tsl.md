# CategoryService: contract and TSL (Category-Partition)

Source: internal/src/services/category.go
Same notation as `transaction.tsl.md` (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

Unit spec: the tests use a fake `categoryRepository` that returns what the test sets and remembers what it got.

Every frame also checks (the "oracle"), so it is not repeated below:
- the repository received the same `userID` (and `id`) that the caller gave
- an error frame returns an empty value (`Category{}`, or `""` for a delete result)
- a repository method that changes data is called **only** when every earlier rule passed

---

## 1. Method descriptions (business rules)

Limits: a name has at most **30 characters**, a user has at most **20 active custom categories**.

### validateCategoryName(name)

Returns the cleaned name. Checks run in this order, the **first** problem wins:
1. Remove spaces at the start and end.
2. If the name is empty (or only spaces): error `name is required`.
3. If it is longer than 30 **characters**: error `name must be at most 30 characters`. (Characters, not bytes: `あ` counts as 1.)
4. If it contains a control character (for example newline or tab): error `name must not contain control characters`.
5. Otherwise return the trimmed name.

All errors are `*entities.ValidationError`.

### editable(userID, id): shared by Rename, Delete and Restore

Loads a category the user is allowed to change.
1. Ask the repository for category `id` as seen by `userID`. If that fails, return its error unchanged (`ErrCategoryNotFound` when it does not exist or belongs to someone else).
2. If it is a system category: error `ErrSystemCategory`.
3. Otherwise return the category.

### checkLimit(userID): shared by Create and Restore

Counts the user's active custom categories. If the count is **20 or more**: error `ErrCategoryLimit`. Below 20 is fine. If counting fails, return its error unchanged.

### List(userID, type, includeArchived)

1. If `type` is not empty and not `income` or `expense`: error `type must be 'income' or 'expense'`. The repository is not called.
2. Otherwise return the repository's list as it is (same items, same order), after giving it the same `type` and `includeArchived`.
3. If the repository fails, return its error unchanged.

### Create(userID, type, name)

1. If `type` is not `income` or `expense` (empty is not accepted): error `type must be 'income' or 'expense'`.
2. Run `validateCategoryName`. If it fails, return its error.
3. Look for a visible category with the same `type` and the cleaned name (the repository ignores letter case). Then:
   - **the user's own archived category found:** check the limit, then **restore** it and return the restored category (nothing new is created)
   - **any other category found** (a system category, or an active one of the user): error `ErrCategoryNameTaken`
   - **the lookup fails with something other than not found:** return that error unchanged. Nothing is created.
   - **not found:** go on
4. Check the limit.
5. Create the category with the **cleaned** name and return it. If the repository fails, return its error unchanged.

### Rename(userID, id, newName)

1. Run `validateCategoryName`. If it fails, return its error. The repository is not called.
2. Run `editable` (not found and system errors are returned).
3. If the category is archived: error `ErrCategoryArchived`.
4. Look for a visible category with the same `type` as this one and the cleaned name. If a **different** category is found: error `ErrCategoryNameTaken`. (Finding the category itself is fine, so `gym` -> `Gym` works. A system category is "different" and blocks the name.)
5. Rename it with the cleaned name and return the result. If the repository fails (for example `ErrCategoryNameTaken` from the database), return its error unchanged.

### Delete(userID, id)

1. Run `editable`.
2. Ask the repository to delete it.
   - success: return `deleted`
   - `ErrCategoryInUse` (transactions still use it): archive it instead and return `archived`. If archiving fails, return that error (and an empty result, never `archived`).
   - any other error: return it unchanged (and an empty result). Nothing is archived.

### Restore(userID, id)

1. Run `editable`.
2. If the category is **not archived**: return it as it is. Nothing is restored and the limit is not checked.
3. Otherwise check the limit, then restore it and return the restored category.

### Not this service's job (do not test here)

- "Another user's category looks like not found" and the unique name rule in the database: the repository (integration test).
- Whether a category is still used by transactions: the database foreign key (the service only reacts to `ErrCategoryInUse`).
- Turning errors into HTTP status codes: the gateway's `writeError`.

---

## 2. TSL per method

### 2.1 validateCategoryName

```
Parameter: Name
  Category: Name value (after removing end spaces)
    N1  typical, e.g. "Gym"
    N2  30 multi-byte characters, "あ" (90 bytes)   [single]  (must pass: exactly at the limit, counts characters not bytes)
    N3  "  Gym  " (spaces around)                   [single]  (output must be trimmed)
    N4  31 characters                               [error]  -> "name must be at most 30 characters"
    N5  empty, or only spaces                       [error]  -> "name is required"
    N6  contains a newline, e.g. "a\nb"             [error]  -> "name must not contain control characters"
```

| Frames | Count |
|---|---|
| N1 (normal) | 1 |
| `[single]` | N2, N3 = 2 |
| `[error]` | N4, N5, N6 = 3 |
| **Total** | **6** |

### 2.2 editable

```
Environment: Repository lookup
  Category: Lookup result
    E1  finds an own category                       -> returned
    E2  fails with ErrCategoryNotFound              [error]  -> same error returned
    E3  finds a system category (no owner)          [error]  -> ErrSystemCategory
```

Total: **3** frames (E1, E2, E3). Rename, Delete and Restore each have one frame (below) proving they use it.

### 2.3 List

```
Parameter: type and includeArchived
  Category: Filter
    F1  type empty, includeArchived false           (normal)
    F2  type income, includeArchived true           [single]  (both values must reach the repository unchanged)
    F3  type unknown, e.g. "transfer"               [error]   -> ValidationError, repository not called

Environment: Repository
  Category: Result
    R1  returns 2 items                             [if F1]   (same items, same order)
    R2  fails with an error, e.g. errBoom           [error]   -> same error returned
```

| Frames | Count |
|---|---|
| F1 x R1 | 1 |
| F2 `[single]` | 1 |
| F3 `[error]` | 1 |
| R2 `[error]` | 1 |
| **Total** | **4** |

### 2.4 Create

```
Parameter: Input
  Category: type
    Y1  income or expense                           [property validType]
    Y2  unknown, e.g. "transfer"                    [error]  -> "type must be 'income' or 'expense'", nothing else called
  Category: name
    M1  valid, typical                              [if validType]
    M2  valid, with spaces around                   [single] [if validType]  (lookup and repository must get the trimmed name)
    M3  invalid, e.g. only spaces                   [error] [if validType]  -> ValidationError, nothing else called
        (all the detailed name cases are covered in 2.1)

Environment: Lookup of a category with the same name and type
  Category: Lookup result
    E1  not found (ErrCategoryNotFound)             [property free]
    E2  an active category of the user              [error]  -> ErrCategoryNameTaken, nothing created
    E3  a system category                           [error]  -> ErrCategoryNameTaken, nothing created
    E4  an archived category of the user            [single]  -> restored, nothing created
    E5  fails with another error, e.g. errBoom      [error]  -> same error returned, nothing created

Environment: Limit (active custom categories of the user)
  Category: Count
    L1  0                                           (normal)
    L2  19 (one below the limit)                    [single] [if free]  -> allowed
    L3  20 (at the limit)                           [error] [if free]  -> ErrCategoryLimit, nothing created
    L4  20, with an archived category found (E4)    [single][error]  -> ErrCategoryLimit, nothing restored

Environment: Repository result
  Category: Create result
    R1  creates the category (returns it)
    R2  fails with an error, e.g. errBoom           [error]  -> same error returned, empty Category
```

Extra checks:
- **normal (Y1 x M1 x E1 x L1 x R1):** the repository `Create` got the user, the type and the name; the returned category is what the repository returned.
- **E4:** `Restore` was called with the **found** category's id, and the result is what `Restore` returned.

| Frames | Count |
|---|---|
| Y1 x M1 x E1 x L1 x R1 (normal) | 1 |
| M2 `[single]` | 1 |
| Y2 `[error]` | 1 |
| M3 `[error]` | 1 |
| E2 `[error]` | 1 |
| E3 `[error]` | 1 |
| E4 `[single]` | 1 |
| E5 `[error]` | 1 |
| L2 `[single]` | 1 |
| L3 `[error]` | 1 |
| L4 `[single][error]` | 1 |
| R2 `[error]` | 1 |
| **Total** | **12** |

### 2.5 Rename

```
Parameter: New name
  Category: Name
    M1  valid
    M2  invalid, e.g. only spaces                   [error]  -> ValidationError, repository not called
        (all the detailed name cases are covered in 2.1)

Environment: The category being renamed
  Category: State
    C1  an own, active category                     [property ok]
    C2  a system category                           [error]  -> ErrSystemCategory, not renamed   (proves Rename uses editable)
    C3  an own, archived category                   [error]  -> ErrCategoryArchived, not renamed

Environment: Lookup of a category with the new name and the same type
  Category: Lookup result
    F1  not found (ErrCategoryNotFound)             [if ok]
    F2  finds a different category                  [error] [if ok]  -> ErrCategoryNameTaken, not renamed
    F3  finds the category itself                   [single] [if ok]  -> allowed (only the letter case changes)

Environment: Repository result
  Category: Rename result
    R1  renames (returns the category)
    R2  fails, e.g. ErrCategoryNameTaken from the database   [error]  -> same error returned, empty Category
```

Extra checks on the normal frame: the lookup got the category's **type** and the cleaned name; `Rename` got the cleaned name.

| Frames | Count |
|---|---|
| M1 x C1 x F1 x R1 (normal) | 1 |
| M2 `[error]` | 1 |
| C2 `[error]` | 1 |
| C3 `[error]` | 1 |
| F2 `[error]` | 1 |
| F3 `[single]` | 1 |
| R2 `[error]` | 1 |
| **Total** | **7** |

### 2.6 Delete

```
Environment: The category
  Category: State
    C1  an own category                             [property ok]
    C2  a system category                           [error]  -> ErrSystemCategory, nothing deleted or archived   (proves Delete uses editable)

Environment: Repository Delete
  Category: Delete result
    D1  deletes it                                  [if ok]  -> result "deleted", Archive not called
    D2  ErrCategoryInUse                            [if ok]  -> archived instead
    D3  fails with another error, e.g. errBoom      [error] [if ok]  -> same error returned, empty result, Archive not called

Environment: Repository Archive (only after D2)
  Category: Archive result
    A1  archives it                                 -> result "archived", Archive got the same user and id
    A2  fails with an error, e.g. errBoom           [error]  -> same error returned, empty result (not "archived")
```

| Frames | Count |
|---|---|
| C1 x D1 | 1 |
| C1 x D2 x A1 | 1 |
| C2 `[error]` | 1 |
| D3 `[error]` | 1 |
| D2 x A2 `[error]` | 1 |
| **Total** | **5** |

### 2.7 Restore

```
Environment: The category
  Category: State
    C1  an own, archived category                   [property archived]
    C2  an own, active category                     [single]  -> returned as it is, limit not checked, Restore not called
    C3  a system category                           [error]  -> ErrSystemCategory, nothing restored   (proves Restore uses editable)

Environment: Limit
  Category: Count
    L1  below the limit                             [if archived]
    L2  at the limit (20)                           [error] [if archived]  -> ErrCategoryLimit, nothing restored
```

| Frames | Count |
|---|---|
| C1 x L1 (normal: restored category returned) | 1 |
| C2 `[single]` | 1 |
| C3 `[error]` | 1 |
| L2 `[error]` | 1 |
| **Total** | **4** |

---

## 3. Frame count

| Method | Frames |
|---|---|
| validateCategoryName | 6 |
| editable | 3 |
| List | 4 |
| Create | 12 |
| Rename | 7 |
| Delete | 5 |
| Restore | 4 |
| **Total** | **41** |
