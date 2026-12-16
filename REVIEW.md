# Review

## Race Condition 1: `GetStock`

- Code:
  ```go
  return product.Stock
  ```
- What happens: `Stock` is read without any lock, while `Reserve` can write it at the same time. That's a data race, so the read can return an old value (by Go memory model it's undefined behavior actually).
- Production scenario: G1 is in checkout and runs `Reserve("A", 1)`, G2 is product page polling `GetStock("A")`. G2 shows "1 left" when real stock is already 0.
- Fix approach: `s.mu.RLock()` / `defer s.mu.RUnlock()` around the read. Readers still don't block each other.

## Race Condition 2: `Reserve`

- Code:
  ```go
  if product.Stock < quantity {
      return ErrInsufficientStock
  }
  product.Stock -= quantity
  ```
- What happens: check and update are two separate steps (check-then-act), and `-=` is not atomic too.
- Production scenario: `Stock = 1`. G1 and G2 both pass the check, then G1 sets 0 and G2 sets -1. Two customers bought the last item, we oversell.
- Fix approach: `s.mu.Lock()` for whole check + update, so they run in one critical section.

## Race Condition 3: `ReserveMultiple`

- Code:
  ```go
  for _, item := range items {
      if s.products[item.ProductID].Stock < item.Quantity {
          return ErrInsufficientStock
      }
  }
  for _, item := range items {
      s.products[item.ProductID].Stock -= item.Quantity
  }
  ```
- What happens: same check-then-act, but across several products. Between the check loop and the update loop other goroutines can change stock.
- Production scenario: A = 5, B = 5. G1 wants 5 of A and 5 of B, checks and passes. Then G2 reserves 3 of B. G1 subtracts anyway, B = -3.
- Fix approach: hold one `s.mu.Lock()` for the whole method, check everything first and only then update.

## Race Condition 4: `SafeReserve`

- Code:
  ```go
  var mu sync.Mutex
  mu.Lock()
  defer mu.Unlock()
  ```
- What happens: every call creates its own mutex, so no two goroutines ever lock the same one. `Lock()` never waits and it works same as `Reserve` without lock.
- Production scenario: same as #2, `Stock = 1`, G1 and G2 call `SafeReserve` at the same time, both lock their own `mu`, both pass the check, stock goes to -1.
- Fix approach: the mutex must be shared, put it on the struct (`s.mu`) next to the data it protects.

## Additional Fixes

Not races and not required by the task, but I fixed them in `SafeInventoryService`.

### Fix 1

```go
return ErrInsufficientStock
```

In `ReserveMultiple` the error doesn't say which product failed, so if there are 10 items you don't know which one is out of stock. Fix: add the product ID to the error with `fmt.Errorf("%w: %s", ErrInsufficientStock, id)`, same for `ErrProductNotFound`. `errors.Is` still works because of `%w`.

### Fix 2

```go
product.Stock -= quantity
```

Quantity is never checked, so `Reserve("A", -5)` adds 5 to stock instead of reserving. Fix: return `ErrInvalidQuantity` if quantity is `<= 0`, in both `Reserve` and `ReserveMultiple`. The check is done before `Lock()` because it doesn't touch shared data, so the lock is held shorter.

### Fix 3

```go
for _, item := range items {
    if product.Stock < item.Quantity { ... }
}
```

Every item is checked alone, so the same product twice in one request passes. With stock 10, `[{A, 6}, {A, 6}]` passes both checks and stock goes to -2. Also adding up huge quantities can overflow: `[{A, MaxInt}, {A, 1}]` wraps to a negative number and passes the check. Fix: sum quantities per product and compare each item with the stock that's left (`Stock - total`), so the total never goes above stock and can't overflow.

### Fix 4

```go
s.products[p.ID] = &p
```

The constructor takes any data. If two products have the same ID, the second one silently replaces the first. Negative stock is also accepted. Fix: `NewSafeInventoryService` returns `ErrInvalidProduct` for a duplicate ID or `Stock < 0`.

### Fix 5

```go
product := s.products[item.ProductID]
if product.Stock < item.Quantity {
```

`ReserveMultiple` and `SafeReserve` don't check for `nil`. Unknown product ID means nil pointer and the whole service panics, one bad request can take it down. Fix: check `nil` and return `ErrProductNotFound` (with the ID in `ReserveMultiple`), same as `Reserve` already does.
