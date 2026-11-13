# Review of requirements and architecture

Status: closed. Review of draft v0.1. Date: 2026-11-12.

Note: this review is historical. The web client now uses React and TypeScript. See `architecture.md` v0.3.

## Verdict

The scope is clear and small. The architecture is sound for one user and one server.

The documents have gaps that block implementation. I fixed the gaps in `requirements.md` v0.2, `architecture.md` v0.2, and `docs/api.md`.

## Blocking findings

1. **The README contradicts the architecture.** The README describes Python-era `workers/`, `db/`, and `client/` folders. The architecture uses Go and `cmd/`, `internal/`, and `web/`. Fixed the README.
2. **The data model omits `transacted_on`.** The Amex profile maps `Date` to `transacted_on`. Added the column.
3. **The `imports` model omits `stored_path`.** IMP-5 requires the stored path of the raw file. Added the column.
4. **No unique rule for the file hash.** IMP-2 requires refusal of the same file. Added `UNIQUE(sha256)`.
5. **Label uniqueness needs a collation.** LBL-4 requires case-insensitive names. Added `COLLATE NOCASE`.
6. **No API contract.** The architecture names a JSON API but gives no routes or shapes. Added `docs/api.md`.
7. **No definition of spend.** RPT-3 needs one rule. Defined net spend for one month.
8. **The total rule for excluded rows is open.** TXN-4 says excluded rows stay out of totals. Defined the rule.
9. **No plan for 10,000 rows.** NFR-3 needs a method. Added paging, SQL totals, and a benchmark.
10. **No rule for browser requests.** NFR-1 has no authentication. A hostile web page can send requests to localhost. Added an Origin check for mutations.
11. **No configuration contract.** Added data directory and address settings.
12. **No asset delivery rule.** NFR-4 forbids network calls. The app must serve the React client and Tailwind assets locally. It must not use a CDN.
13. **Export scope is open.** DAT-1 does not say if tombstones are included. Defined the default and a flag.
14. **Statement period is open.** IMP-1 makes the period optional. Defined NULL for an absent period.
15. **Duplicate hash scope is open.** Defined one global hash namespace.
16. **Account deletion is not in scope.** Accounts are never deleted. Foreign keys use `RESTRICT`.
17. **Empty files and bad headers are open.** Defined clear errors.
18. **Backup method is open.** Defined `VACUUM INTO`.

## Decisions

- One SQLite file. WAL mode. One connection in the process.
- Money is `int64` minor units. Amounts are signed. Money out is negative.
- Dates are `YYYY-MM-DD` text. Timestamps are RFC 3339 UTC text.
- The importer parses the full file before it writes data. The import is one database transaction.
- The importer copies the raw file before the transaction. It removes the copy if the transaction fails.
- Labels use `ON DELETE SET NULL`. Account foreign keys use `RESTRICT`.
- The server binds to `127.0.0.1:8080` by default.
- The app never calls the network. The React client and CSS are local files.
- Mutations from a browser must have a same-origin `Origin`. The API also accepts requests with no `Origin`, such as CLI clients.
- The JSON API is the stable contract. The SPA route handler serves the client.
- Version 0.1 implements one profile: `amex_ca`. The BMO profile is future work.

## Open items that do not block v0.1

- Row dedupe for automatic downloads. Requirements open question 1.
- BMO sign rules. Requirements open question 2.
- Envelope budgets, charts, transfers, and multi-user access. Out of scope.
