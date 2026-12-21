# Page: contract and TSL (Category-Partition)

Source: internal/domain/entities/page.go

How to read the annotations (`[error]`, `[single]`, `[property X]`, `[if X]`): see section 0 of `transaction.tsl.md`.

---

## 1. Method description (business rules)

### NewPage(items, page, size, total)

Builds one page of a list from the items of that page and the numbers of the request. It does no checking: the caller (the service) makes sure `page` is 1 or more (pages count from 1) and `size` is 1 or more.

1. `items` is kept as it is (same items, same order). If `items` is nil it becomes an empty list, so the JSON shows `[]` and never `null`.
2. `page`, `size` and `total` are copied as they are.
3. `total_pages` = `total / size`, **rounded up**. It is 0 when `total` is 0.
4. `is_first` is true when `page` is 1.
5. `is_last` is true when there is no page after this one: `page >= total_pages`. A page past the end counts as last. With no rows at all, the page is both first and last.

---

## 2. TSL

```
Parameter: Items
  Category: Items given
    I1  two items
    I2  empty list (not nil)
    I3  nil                                   [single]  -> items is [] and not nil

Parameter: Total compared with size (size 20)
  Category: Total
    T1  0                                     [single]  -> total_pages 0, first and last
    T2  less than one page, e.g. 2            -> total_pages 1, first and last (page 1 is the only page)
    T3  exactly one page, 20                  [single]  -> total_pages 1, first and last (a full page, but no next page)
    T4  one more than a full page, 21         [single]  -> total_pages 2, first and not last
    T5  exactly two pages, 40                 [single]  -> total_pages 2, first and not last
    T6  several pages, not a multiple, 45     -> total_pages 3 (first page: first, not last)

Parameter: Page number
  Category: Page position
    P1  the first page (1)
    P2  a page in the middle (2)              [if manyPages]
    P3  the last page (3)                     [if manyPages]
    P4  after the last page (4)               [single]  -> still is_last
```

Rules for the frames:
- `manyPages` is the label of T6 (3 pages). P2 and P3 are only used with T6.
- P1 is combined with T2 and T6. T1, T3, T4, T5 and P4 are `[single]`: they use page 1, except P4 which uses T6.
- I3 is used with T2 and page 1.
- There is no frame for page 0: `NewPage` does no checking, the service rejects it (see `transaction.tsl.md`, `List`).

| Frames | Count |
|---|---|
| I1 x T2 x P1 (one page: first and last) | 1 |
| I1 x T6 x {P1, P2, P3} (first / middle / last) | 3 |
| T1 `[single]` (empty: first and last, total_pages 0) | 1 |
| T3, T4, T5 `[single]` (rounding up) | 3 |
| P4 `[single]` (past the end) | 1 |
| I2 `[single]` | 1 |
| I3 `[single]` | 1 |
| **Total** | **11** |

Oracle for every frame: `page`, `size` and `total` equal the inputs, `items` is the given items (or `[]`), and `total_pages`, `is_first` and `is_last` equal the values written in the frame.
