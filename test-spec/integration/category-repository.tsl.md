# CategoryRepository: contract and TSL (Category-Partition)

Source: internal/domain/repositories/category.go
Same notation as the other specs (annotations: `[error]`, `[single]`, `[property X]`, `[if X]`).

Integration spec: the tests run the real SQL on a real MySQL 8.4 (throwaway container, same `TestMain` as the other repository tests).

## 0. Test setup

| Need | How |
|---|---|
| Clean state | `resetTables(t)` before each test. Custom categories go away with their users. The built-in (system) categories stay: they come from migration 005 |
| Two users | `seedUser(t, email)`: "me" and "other" |
| Categories in a given state | `seedCategory(t, userID, type, name, archived)`, plain SQL (userID 0 = a system category) |
| A category that is in use | `seedTransaction(...)` with that `CategoryID` |

Words used below:
- **visible** to a user = the system categories (no owner) and the user's own. Another user's categories are never visible.
- **own** = created by the user. System categories are not own.

Rules that hold for every method:
- on an error frame the returned category is empty (`Category{}`)
- a failed call does not change the table
- the methods that change data (`Rename`, `Delete`, `Archive`, `Restore`) only ever touch the **user's own** rows (`WHERE user_id = ?`). System rows and other users' rows are never changed

What the database itself enforces:

| Rule | Where |
|---|---|
| A name is unique per user and type, ignoring letter case (`gym` = `Gym`). Archived rows keep their name | `UNIQUE (user_id, type, name)` with the default case-insensitive collation |
| `type` is `income` or `expense` | `ENUM` |
| The owner must exist | foreign key `user_id` -> `users(id)` |
| Deleting a user deletes their categories | `ON DELETE CASCADE` |
| A category used by a transaction cannot be deleted | foreign key `transactions.category_id`, `ON DELETE RESTRICT` |

---

## 1. Method descriptions (rules)

The repository does no validation of its own (the service does). It stores and looks up rows.

### Create(userID, type, name)

Saves a new category owned by this user and returns it as stored (new `id`, `UserID` set, `ArchivedAt` empty, `CreatedAt` set by the database). If the name is already used by the same user with the same type (any letter case, archived or not): `ErrCategoryNameTaken`. Any other database refusal (unknown type, unknown user) is returned as it is. Nothing is saved on an error.

The repository does **not** compare with system names: a user can create `Food & Dining` here. The service blocks that.

### GetByID(userID, id)

Returns the category if it is visible to this user, **including an archived one**. Otherwise `ErrCategoryNotFound`: no such id, or it belongs to someone else.

### FindByName(userID, type, name)

Returns the visible category with this type and name (letter case ignored), archived or not. Otherwise `ErrCategoryNotFound`.

### List(userID, type, includeArchived)

Returns the visible categories: **system ones first, then the user's own, each group sorted by name**.
- `type` empty returns both types, `income` or `expense` returns only that type
- `includeArchived` false hides archived ones, true shows them too
- the result is never `nil`

### CountActive(userID)

Returns how many **own, not archived** categories this user has. System categories, archived ones and other users' categories are not counted.

### Rename(userID, id, name)

Changes the name of this user's own category and returns it as stored. If the name is already used by another category of the same user and type: `ErrCategoryNameTaken`. Changing only the letter case of its own name is fine.

If the id is not visible: `ErrCategoryNotFound`. If it is a **system** category, nothing is changed and the unchanged system row is returned (the service refuses this before calling).

### Delete(userID, id)

Removes this user's own category. If a transaction still uses it: `ErrCategoryInUse`, and the row stays. If there is no such **own** category (no such id, another user's, or a system one): `ErrCategoryNotFound`.

### Archive(userID, id)

Sets `archived_at` on this user's own category. If it is already archived, the **original** time is kept. It returns only an error: a category that is not the user's own (other user's, system, unknown) is not changed, and there is no error.

### Restore(userID, id)

Clears `archived_at` of this user's own category and returns it. Restoring an active category returns it unchanged. A category that is not visible: `ErrCategoryNotFound`.

### Not tested here

- The rules around these calls (name length, limits, "system categories cannot be renamed", "delete falls back to archive"): the service (unit tests).
- Two requests at the same moment.

---

## 2. TSL per method

### 2.1 Create

```
Environment: Users table
  Category: The owner
    U1  the user exists                                        [property userExists]
    U2  no user with that id                                   [error]  -> an error from the database (foreign key)

Parameter: Input
  Category: Type
    T1  expense                                                [if userExists]
    T2  income                                                 [single] [if userExists]
    T3  anything else, e.g. "other"                            [error] [if userExists]  -> an error from the database (enum)

Environment: Existing categories
  Category: Name already there?
    D1  none                                                   [if userExists]
    D2  the same user has the same name and type               [error] [if userExists]  -> ErrCategoryNameTaken
    D3  the same, but the other letter case (gym / Gym)        [error] [single] [if userExists]  -> ErrCategoryNameTaken
    D4  the same user has an ARCHIVED category with that name and type   [error] [single] [if userExists]  -> ErrCategoryNameTaken
    D5  the same user has that name with the other type        [single] [if userExists]  -> created
    D6  another user has that name and type                    [single] [if userExists]  -> created
    D7  a system category has that name and type               [single] [if userExists]  -> created (the service blocks it, not the repository)
```

Extra checks:
- **Normal (U1 x T1 x D1):** no error; `id` is greater than 0; type and name equal the input; `UserID` is the caller; `ArchivedAt` is empty; `CreatedAt` is set; `GetByID` finds it for the owner; the other user does not see it.
- **Every error frame:** the error is not `nil`, the returned category is empty, and the table has no new row.
- **D2, D3, D4:** `errors.Is(err, ErrCategoryNameTaken)` and the existing category is unchanged.

Frames: normal 1, T2 1, T3 1, U2 1, D2 1, D3 1, D4 1, D5 1, D6 1, D7 1 = **10**

### 2.2 GetByID

```
Environment: The category that is asked for
  Category: State
    G1  an own, active category                                [property visible]
    G2  an own, archived category                              [single]  -> still returned, ArchivedAt is set
    G3  a system category                                      [single]  -> returned, no owner
    G4  no category with this id                               [error]  -> ErrCategoryNotFound
    G5  a category of another user                             [error]  -> ErrCategoryNotFound
```

Extra check on the found frames: id, type and name equal what was stored.

Frames: **5**

### 2.3 List

```
Environment: Categories in the table
  Category: Rows
    R1  the user has own categories of both types (one of them archived), and another user has some too   [property hasOwn]

Parameter: Filter
  Category: type
    F1  empty                                                  [if hasOwn]
    F2  income                                                 [single] [if hasOwn]
  Category: includeArchived
    A1  false                                                  [if hasOwn]
    A2  true                                                   [single] [if hasOwn]
```

Extra checks:
- **R1 x F1 x A1 (normal):** all the system categories come first, then the user's own **active** ones; each group is sorted by name; the archived one and the other user's categories are not in the result.
- **R1 x F2 x A1:** only income categories (system and own).
- **R1 x F1 x A2:** the archived own category is in the result too.
- The result is never `nil`.

Frames: R1xF1xA1 1, F2 `[single]` 1, A2 `[single]` 1 = **3**

### 2.4 FindByName

```
Parameter: type and name
  Category: What is asked for
    N1  the name of a system category, with its type         
    N2  the name of an own category, with its type
    N3  an own category's name in another letter case (gym / Gym)   [single]
    N4  an own category's name with the other type           [error]  -> ErrCategoryNotFound
    N5  the name of another user's category                  [error]  -> ErrCategoryNotFound
    N6  the name of an own ARCHIVED category                 [single]  -> still found
```

Extra check on the found frames: id and type are the stored ones.

Frames: **6**

### 2.5 CountActive

```
Environment: Categories in the table
  Category: Rows
    C1  the user has no own categories (system ones exist)    -> 0
    C2  the user has 2 active and 1 archived own categories, and another user has 3   [single]  -> 2
```

Frames: **2**

### 2.6 Rename

```
Environment: The category
  Category: State
    W1  an own category                                        [property own]
    W2  a category of another user                             [error]  -> ErrCategoryNotFound, the other user's row is unchanged
    W3  a system category                                      [single]  -> unchanged row returned, nothing is saved
    W4  no category with this id                               [error]  -> ErrCategoryNotFound

Parameter: New name
  Category: Name
    M1  a name nobody has                                      [if own]
    M2  a name the user already uses with the same type        [error] [if own]  -> ErrCategoryNameTaken, nothing changed
    M3  the same name in another letter case (gym -> Gym)      [single] [if own]  -> renamed
```

Extra checks:
- **W1 x M1:** the returned category has the new name and the same `id` and type; `GetByID` shows the new name.
- **M3:** the name is now stored in the new letter case.

Frames: W1xM1 1, M2 1, M3 1, W2 1, W3 1, W4 1 = **6**

### 2.7 Delete

```
Environment: The category
  Category: State
    D1  an own category that no transaction uses               -> removed
    D2  an own category that a transaction uses                [error]  -> ErrCategoryInUse, the row and the transaction stay
    D3  a category of another user                             [error]  -> ErrCategoryNotFound, the row stays
    D4  a system category                                      [error]  -> ErrCategoryNotFound, the row stays
```

Extra check on D1: `GetByID` now gives `ErrCategoryNotFound`; the user's other categories are still there.

Frames: **4**

### 2.8 Archive

```
Environment: The category
  Category: State
    H1  an own, active category                                -> ArchivedAt is set
    H2  an own category that is already archived               [single]  -> keeps the ORIGINAL ArchivedAt
    H3  a category of another user                             [single]  -> no error, the row is unchanged
```

Frames: **3**

### 2.9 Restore

```
Environment: The category
  Category: State
    V1  an own, archived category                              -> returned with ArchivedAt empty, and stored that way
    V2  an own, active category                                [single]  -> returned unchanged
    V3  a category of another user                             [error]  -> ErrCategoryNotFound, the row is unchanged
```

Frames: **3**

### 2.10 Schema rules

```
Environment: Users and categories
  Category: What is checked
    S1  a user with 2 own categories is deleted, another user has 1   [single]
        -> the 2 are gone, the other user's category stays, the system categories stay
    S2  the built-in categories made by migration 005          [single]
        -> 17 expense and 9 income system categories; each type has one named "Other"
```

S1 deletes with plain SQL (`DELETE FROM users WHERE id = ?`): the repository cannot delete users. It checks `ON DELETE CASCADE`. S2 is a guard: other tests rely on these rows.

Frames: **2**

---

## 3. Frame count

| Method | Frames |
|---|---|
| Create | 10 |
| GetByID | 5 |
| List | 3 |
| FindByName | 6 |
| CountActive | 2 |
| Rename | 6 |
| Delete | 4 |
| Archive | 3 |
| Restore | 3 |
| Schema rules | 2 |
| **Total** | **44** |
