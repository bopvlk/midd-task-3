# Thread-Safe Inventory Service

## Files

- `inventory.go`: thread-safe `SafeInventoryService`
- `inventory_test.go`: concurrent and unit tests
- `REVIEW.md`: race conditions in the original code and additional fixes
- `ANSWERS.md`: answers to Q1-Q4
- `Makefile`: fmt, vet, lint and test commands

## How to run

```bash
make check   # fmt + vet + lint + race tests (100 runs on 1, 4 and 8 CPUs)
make test    # tests once with -race
```

Requires Go 1.26+ and `golangci-lint` for `make lint`.

## Design

One `sync.RWMutex` for the whole service:

- `GetStock` takes `RLock`, so readers don't block each other.
- `Reserve` and `ReserveMultiple` take `Lock` for the whole check and update, so there is no gap between them.
- `ReserveMultiple` checks every item before changing anything, so it is all-or-nothing.

I chose one lock over per-product locks because it is simple and can't deadlock. Per-product locks give more parallelism, but need sorted lock order and no duplicate IDs (see Q2 in `ANSWERS.md`). I'd switch only if one lock became a bottleneck.

## How I checked that the tests catch races

Tests that only pass on correct code prove nothing, so I broke the code on purpose (locally, not committed) and checked that the tests fail:

- Removed `RLock` from `GetStock`: `TestReserveMultiple_ConcurrentWithReaders` fails with `WARNING: DATA RACE`.
- Ran the oversell test against the original buggy code from the task: `-race` reports a data race, and without `-race` more than 100 reservations can succeed (up to 170 of 200 in my runs).
