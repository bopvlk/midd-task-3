# Review

## Race Condition 1

```go
func (s *InventoryService) GetStock(productID string) int {
    product := s.products[productID]
    if product == nil {
        return 0
    }
    return product.Stock
}
```

`Stock()` is read without a lock when `Reserve()` can write it at the same time. If g1 does `Stock -= 1` while g2 calls `GetStock`, g2 can get an old value. Fix: wrap the read in `s.mu.RLock()` / `defer s.mu.RUnlock()`.

## Race Condition 2

```go
if product.Stock < quantity {
    return ErrInsufficientStock
}
product.Stock -= quantity
```

The check and the update are separate steps, and `-=` is not atomic either. With `Stock = 1`, G1 and G2 both pass the check, then G1 sets 0 and G2 sets -1, so we oversell. Fix: `s.mu.Lock()` around both the check and the update so they run in one critical section.

## Race Condition 3

```go
for _, item := range items {
    product := s.products[item.ProductID]
    if product.Stock < item.Quantity {
        return ErrInsufficientStock
    }
}
for _, item := range items {
    s.products[item.ProductID].Stock -= item.Quantity
}
```

`ReserveMultiple()` has same check problem, but put across all products. With A = 5 and B = 5, G1 checks (A:5, B:5) and passes. Then G2 reserves 3 of B, and G1 subtracts anyway, so B = -3. Check and update should be done together. Fix: hold one `s.mu.Lock()` for the whole method.

## Race Condition 4

```go
var mu sync.Mutex
mu.Lock()
defer mu.Unlock()
```

`mu` is created inside  function `SafeReserve`, but the function operates variables outside, so the mutex doesn't block anything. It behaves exactly like `Reserve` with no lock, with the same oversell. Fix: use a shared mutex on the struct (`s.mu`), not a local variable.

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
