package inventory_test

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"

	inventory "github.com/bopvlk/midd-task-3"
)

func TestReserve_ConcurrentOversell(t *testing.T) {
	const stock, workers = 100, 200

	s, err := inventory.NewSafeInventoryService([]inventory.Product{{ID: "A", Stock: stock}})
	if err != nil {
		t.Fatal(err)
	}

	var (
		wg        sync.WaitGroup
		start     = make(chan struct{})
		successes atomic.Int64
		failures  atomic.Int64
	)

	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			<-start // start all goroutines at once

			err := s.Reserve("A", 1)
			if err == nil {
				successes.Add(1)
			} else if errors.Is(err, inventory.ErrInsufficientStock) {
				failures.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if successes.Load() != stock {
		t.Errorf("successes = %d, want %d", successes.Load(), stock)
	}
	if failures.Load() != workers-stock {
		t.Errorf("failures = %d, want %d", failures.Load(), workers-stock)
	}
	if got := s.GetStock("A"); got != 0 {
		t.Errorf("stock = %d, want 0", got)
	}
}

func TestReserveMultiple_Atomicity(t *testing.T) {
	s, err := inventory.NewSafeInventoryService([]inventory.Product{
		{ID: "A", Stock: 10},
		{ID: "B", Stock: 5},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = s.ReserveMultiple([]inventory.ReserveItem{{ProductID: "A", Quantity: 8}, {ProductID: "B", Quantity: 8}})
	if !errors.Is(err, inventory.ErrInsufficientStock) {
		t.Errorf("err = %v, want ErrInsufficientStock", err)
	}
	if got := s.GetStock("A"); got != 10 {
		t.Errorf("A = %d, want 10", got)
	}
	if got := s.GetStock("B"); got != 5 {
		t.Errorf("B = %d, want 5", got)
	}
}

func TestReserveMultiple_ConcurrentWithReaders(t *testing.T) {
	const stock, writers, readers, readsPerReader = 100, 150, 50, 100

	s, err := inventory.NewSafeInventoryService([]inventory.Product{
		{ID: "A", Stock: stock},
		{ID: "B", Stock: stock},
	})
	if err != nil {
		t.Fatal(err)
	}

	var (
		wg        sync.WaitGroup
		start     = make(chan struct{})
		successes atomic.Int64
		badRead   atomic.Bool
	)

	wg.Add(writers + readers)

	// writers: each reserves 1 of A and 1 of B
	for range writers {
		go func() {
			defer wg.Done()
			<-start

			items := []inventory.ReserveItem{{ProductID: "A", Quantity: 1}, {ProductID: "B", Quantity: 1}}
			if s.ReserveMultiple(items) == nil {
				successes.Add(1)
			}
		}()
	}

	// readers: stock must always be between 0 and stock
	for range readers {
		go func() {
			defer wg.Done()
			<-start

			for range readsPerReader {
				a, b := s.GetStock("A"), s.GetStock("B")
				if a < 0 || a > stock || b < 0 || b > stock {
					badRead.Store(true)
				}
			}
		}()
	}

	close(start)
	wg.Wait()

	if successes.Load() != stock {
		t.Errorf("successes = %d, want %d", successes.Load(), stock)
	}
	if badRead.Load() {
		t.Errorf("GetStock returned a value outside 0..%d", stock)
	}
	if got := s.GetStock("A"); got != 0 {
		t.Errorf("A = %d, want 0", got)
	}
	if got := s.GetStock("B"); got != 0 {
		t.Errorf("B = %d, want 0", got)
	}
}

func TestReserve(t *testing.T) {
	testCases := []struct {
		name      string
		productID string
		quantity  int
		wantErr   error
		wantStock int
	}{
		{name: "ok", productID: "A", quantity: 3, wantErr: nil, wantStock: 7},
		{name: "exact stock", productID: "A", quantity: 10, wantErr: nil, wantStock: 0},
		{name: "insufficient stock", productID: "A", quantity: 11, wantErr: inventory.ErrInsufficientStock, wantStock: 10},
		{name: "product not found", productID: "X", quantity: 1, wantErr: inventory.ErrProductNotFound, wantStock: 10},
		{name: "zero quantity", productID: "A", quantity: 0, wantErr: inventory.ErrInvalidQuantity, wantStock: 10},
		{name: "negative quantity", productID: "A", quantity: -5, wantErr: inventory.ErrInvalidQuantity, wantStock: 10},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := inventory.NewSafeInventoryService([]inventory.Product{{ID: "A", Stock: 10}})
			if err != nil {
				t.Fatal(err)
			}

			err = s.Reserve(tc.productID, tc.quantity)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if got := s.GetStock("A"); got != tc.wantStock {
				t.Errorf("stock = %d, want %d", got, tc.wantStock)
			}
		})
	}
}

func TestReserveMultiple(t *testing.T) {
	testCases := []struct {
		name    string
		items   []inventory.ReserveItem
		wantErr error
		wantA   int
		wantB   int
	}{
		{
			name:    "ok",
			items:   []inventory.ReserveItem{{ProductID: "A", Quantity: 4}, {ProductID: "B", Quantity: 5}},
			wantErr: nil, wantA: 6, wantB: 0,
		},
		{
			name:    "empty",
			items:   nil,
			wantErr: nil, wantA: 10, wantB: 5,
		},
		{
			name:    "duplicate items within stock",
			items:   []inventory.ReserveItem{{ProductID: "A", Quantity: 6}, {ProductID: "A", Quantity: 4}},
			wantErr: nil, wantA: 0, wantB: 5,
		},
		{
			name:    "duplicate items over stock", // 6 + 6 is more than 10
			items:   []inventory.ReserveItem{{ProductID: "A", Quantity: 6}, {ProductID: "A", Quantity: 6}},
			wantErr: inventory.ErrInsufficientStock, wantA: 10, wantB: 5,
		},
		{
			name:    "overflow", // MaxInt + 1 wraps to a negative number
			items:   []inventory.ReserveItem{{ProductID: "A", Quantity: math.MaxInt}, {ProductID: "A", Quantity: 1}},
			wantErr: inventory.ErrInsufficientStock, wantA: 10, wantB: 5,
		},
		{
			name:    "product not found",
			items:   []inventory.ReserveItem{{ProductID: "A", Quantity: 1}, {ProductID: "X", Quantity: 1}},
			wantErr: inventory.ErrProductNotFound, wantA: 10, wantB: 5,
		},
		{
			name:    "invalid quantity",
			items:   []inventory.ReserveItem{{ProductID: "A", Quantity: 1}, {ProductID: "B", Quantity: -1}},
			wantErr: inventory.ErrInvalidQuantity, wantA: 10, wantB: 5,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := inventory.NewSafeInventoryService([]inventory.Product{
				{ID: "A", Stock: 10},
				{ID: "B", Stock: 5},
			})
			if err != nil {
				t.Fatal(err)
			}

			err = s.ReserveMultiple(tc.items)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if got := s.GetStock("A"); got != tc.wantA {
				t.Errorf("A = %d, want %d", got, tc.wantA)
			}
			if got := s.GetStock("B"); got != tc.wantB {
				t.Errorf("B = %d, want %d", got, tc.wantB)
			}
		})
	}
}

func TestNewSafeInventoryService(t *testing.T) {
	testCases := []struct {
		name     string
		products []inventory.Product
		wantErr  error
	}{
		{name: "ok", products: []inventory.Product{{ID: "A", Stock: 10}, {ID: "B", Stock: 0}}, wantErr: nil},
		{name: "duplicate id", products: []inventory.Product{{ID: "A", Stock: 1}, {ID: "A", Stock: 2}}, wantErr: inventory.ErrInvalidProduct},
		{name: "negative stock", products: []inventory.Product{{ID: "A", Stock: -1}}, wantErr: inventory.ErrInvalidProduct},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := inventory.NewSafeInventoryService(tc.products)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
