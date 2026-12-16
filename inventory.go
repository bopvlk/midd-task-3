// Package inventory implements a thread-safe inventory service.
package inventory

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrProductNotFound   = errors.New("product not found")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrInvalidQuantity   = errors.New("quantity must be positive")
	ErrInvalidProduct    = errors.New("invalid product")
)

type ReserveItem struct {
	ProductID string
	Quantity  int
}

type Product struct {
	ID    string
	Name  string
	Stock int
}

type SafeInventoryService struct {
	mu       sync.RWMutex
	products map[string]*Product
}

// NewSafeInventoryService copies the products, so the caller can't change
// stock outside the lock. It rejects duplicate IDs and negative stock.
func NewSafeInventoryService(products []Product) (*SafeInventoryService, error) {
	s := &SafeInventoryService{products: make(map[string]*Product, len(products))}
	for _, p := range products {
		if p.Stock < 0 {
			return nil, fmt.Errorf("%w: %s has negative stock", ErrInvalidProduct, p.ID)
		}
		if _, ok := s.products[p.ID]; ok {
			return nil, fmt.Errorf("%w: duplicate id %s", ErrInvalidProduct, p.ID)
		}
		s.products[p.ID] = &p
	}
	return s, nil
}

func (s *SafeInventoryService) GetStock(productID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	product := s.products[productID]
	if product == nil {
		return 0
	}
	return product.Stock
}

func (s *SafeInventoryService) Reserve(productID string, quantity int) error {
	if quantity <= 0 {
		return ErrInvalidQuantity
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	product := s.products[productID]
	if product == nil {
		return ErrProductNotFound
	}

	if product.Stock < quantity {
		return ErrInsufficientStock
	}

	product.Stock -= quantity
	return nil
}

func (s *SafeInventoryService) ReserveMultiple(items []ReserveItem) error {
	// Validate input before locking, same as Reserve
	for _, item := range items {
		if item.Quantity <= 0 {
			return ErrInvalidQuantity
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Sum per product, so duplicate items are checked against the total.
	// Comparing with the remaining stock keeps totals <= Stock, so no overflow.
	totals := make(map[string]int, len(items))
	for _, item := range items {
		p := s.products[item.ProductID]
		if p == nil {
			return fmt.Errorf("%w: %s", ErrProductNotFound, item.ProductID)
		}
		if item.Quantity > p.Stock-totals[item.ProductID] {
			return fmt.Errorf("%w: %s", ErrInsufficientStock, item.ProductID)
		}
		totals[item.ProductID] += item.Quantity
	}

	// All checks passed, now reserve
	for id, qty := range totals {
		s.products[id].Stock -= qty
	}

	return nil
}
