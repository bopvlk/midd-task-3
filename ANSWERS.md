# Answers

## Q1

The mutex is useless because `var mu sync.Mutex` creates a new mutex on every call of `SafeReserve`. A mutex doesn't lock variables or code, it only blocks other goroutines that try to lock the same mutex. Here every goroutine gets its own mutex that nobody else uses, so `Lock()` never waits and two goroutines can still check and change `Stock` at the same time.

The data (`products` and `Stock`) lives one level higher, in the `InventoryService` struct, so the mutex should be there too. Then all goroutines lock the same mutex and only one of them can work with the stock at a time.

## Q2

With per-product locks you can get a deadlock. Goroutine 1 locks A and waits for B, goroutine 2 locks B and waits for A. Both wait forever.

To prevent it, all locks for the request should be taken in one place, before the check, and always in the same order. For example, sort the product IDs and lock them in that order, then check and reserve everything, then unlock. If everyone locks in the same order, two goroutines can't hold each other's lock. Duplicate IDs should be removed too, because `sync.Mutex` isn't reentrant: a request like `[{A,1}, {A,2}]` would lock A twice and the goroutine would wait for itself forever.

In my `SafeInventoryService` I used one lock for the whole service, so there is only one lock and this deadlock can't happen. Per-product locks with sorted order are the next step if one lock becomes too slow under load.

## Q3

The bug is check-then-act. The lock is released after reading the product and taken again for the update, so there is a gap in the middle. Another goroutine can change `Stock` in this gap, and the check is done on an old value. With `Stock = 1` two goroutines both pass the check and the stock ends at -1, so we oversell.

Why it is worse than no locks: the code looks thread-safe. It passes code review because there are locks, and nobody looks for a problem there. With no locks at all, the problem is obvious. Also the locks make the gap smaller, so the bug happens more rarely. Tests usually pass, and it shows up only in production under load, where it is hardest to find. And we still pay for locking without getting correct behavior.

Two more bugs here. `product.Stock < quantity` reads `Stock` with no lock at all, so it is also a real data race (`-race` would catch this one). And there is no `nil` check, so an unknown ID panics.

Fix: one `Lock()` for the whole block, fetching the product, checking and changing the stock, with `defer Unlock()`.

## Q4

No, it doesn't mean the code is race-free.

The race detector tracks happens-before relations while the program runs, so it only sees races that actually happened during this run. If tests don't cover some path, or the race appears only under high load, with timeouts or retries, `-race` will not see it.

Also, it finds only data races (two goroutines accessing the same memory without synchronization, at least one of them writing). It doesn't find logical race conditions. For example, if in Q3 the read was also done under a lock (lock, read, unlock, lock, write, unlock), there would be no data race and `-race` would be silent, but the oversell bug would still be there. The same goes for deadlocks and wrong lock order.
