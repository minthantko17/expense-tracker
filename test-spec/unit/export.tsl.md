# CSV export (gateway): contract and TSL (Category-Partition)

Source: internal/src/gateways/export.go

How to read the TSL (`[single]`, `[error]`, frames) is explained in `transaction.tsl.md`, section 0.

The HTTP handler `exportTransactions` itself (auth, filters, 400 messages, the real database) is tested in the API integration test, not here. This spec covers the three parts that need no database and no service: `csvSafe`, `formatAmount` and the `csvExport` writer.

---

## 1. Rules

### csvSafe(text)

Protects against CSV (formula) injection. A spreadsheet can run a cell that starts with `=`, `+`, `-`, `@`, a tab or a carriage return as a formula.

1. If the text is not empty and its **first** character is one of `=` `+` `-` `@` tab or carriage return: return the text with a `'` in front.
2. Otherwise return the text unchanged. (An empty text stays empty. These characters in the middle of a text are fine. Non-English text is fine.)

### formatAmount(cents)

Shows an amount in cents as a decimal number with 2 digits, with integer math only (no floats).

1. `cents / 100`, a dot, then `cents % 100` with 2 digits (`1250` gives `12.50`, `5` gives `0.05`).
2. A negative amount gets a `-` in front of the same text (`-5` gives `-0.05`). (The app never saves amounts of 0 or less, but the function must not break.)

### csvExport (writes the CSV file into the response)

Methods: `add(transaction)` is called for every row, `finish()` once at the end, `isStarted()` tells whether anything was sent.

1. Nothing is sent before the first `add` or `finish`. `isStarted()` is false until then.
2. The first `add` (or `finish`, when there is no row) **starts** the file once: it sets the headers `Content-Type: text/csv; charset=utf-8`, `Content-Disposition: attachment; filename="transactions-<UTC date YYYY-MM-DD>.csv"` and `Cache-Control: no-store`, writes the UTF-8 BOM, then the header row `date,type,category,amount,note`. Later calls do not repeat it.
3. Each `add` writes one line: `date, type, category name, amount, note`. The category name and the note go through `csvSafe`, the amount through `formatAmount`. Commas, quotes and line breaks inside a value are quoted by the CSV writer, so the file reads back to the same values.
4. After every 1000th row the data written so far is flushed to the client. Not before.
5. `finish()` flushes what is left. With no row at all, the file is the BOM and the header row only.
6. If writing to the client fails: `add` or `finish` returns the error. The error from the **BOM** write (the very first write) comes back with `isStarted()` false. A later write error (found when the CSV writer's buffer of about 4 KB is full, or when flushing) comes back with `isStarted()` true.

---

## 2. TSL

### 2.1 csvSafe

```
Parameter: Text
  Category: Text value
    E1  normal text, e.g. "lunch"
    E2  empty string                          [single]  (stays empty, no crash)
    E3  starts with =                         [single]  -> "'=SUM(1+1)"
    E4  starts with +                         [single]  -> "'+1 plus"
    E5  starts with -                         [single]  -> "'-5"
    E6  starts with @                         [single]  -> "'@cmd"
    E7  starts with a tab                     [single]  -> "'" + the tab + "x"
    E8  starts with a carriage return         [single]  -> "'" + the CR + "x"
    E9  special character only in the middle, "a=b+c"   [single]  (unchanged)
    E10 non-English text, "မြန်မာ ကော်ဖီ"     [single]  (unchanged)
```

Total: **10** frames (E1 to E10).

### 2.2 formatAmount

```
Parameter: Cents
  Category: Amount value
    A1  0                                     [single]  -> "0.00"
    A2  5 (less than one unit)                [single]  -> "0.05"
    A3  99                                    [single]  -> "0.99"
    A4  100 (exactly one unit)                [single]  -> "1.00"
    A5  1250 (typical)                                  -> "12.50"
    A6  largest int64, 9223372036854775807    [single]  -> "92233720368547758.07"
    A7  -1250                                 [single]  -> "-12.50"
    A8  -5                                    [single]  -> "-0.05"
```

Total: **8** frames (A1 to A8).

### 2.3 csvExport

The response is a `httptest.ResponseRecorder`. For the write errors, a writer that fails after a given number of bytes.

```
Parameter: Rows
  Category: How many rows are added
    X1  two rows, then finish                           (headers, BOM, header row once, two lines in order)
    X2  no row, only finish                   [single]  (BOM and header row only, still started)
    X3  rows with a comma, a quote and a line break in the note, a formula in the category and a
        cent amount                           [single]  (the file reads back to the right values)

Parameter: Flushing
  Category: Rows before the flush
    X4  999 rows, then the 1000th             [single]  (not flushed after 999, flushed after the 1000th)

Environment: The client connection
  Category: Write result
    X5  the BOM write fails                   [error]   -> add returns the error, isStarted() false
    X6  a later write fails (found when the csv buffer is full, or at the flush)  [error]   -> add returns the error, isStarted() true
```

Oracle: for X1 to X3 the body starts with the BOM bytes, and `Content-Type`, `Content-Disposition` (a `transactions-<date>.csv` name) and `Cache-Control` are set. Before any call, `isStarted()` is false.

Total: **6** frames (X1 to X6).

---

## 3. Frame count

| Part | Frames |
|---|---|
| csvSafe | 10 |
| formatAmount | 8 |
| csvExport | 6 |
| **Total** | **24** |