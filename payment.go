package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"
)

// PaymentService defines the interface for payment operations
// This interface allows for easy mocking in tests
type PaymentService interface {
	ProcessPayment(ctx context.Context, amount float64, currency string) (*PaymentResult, error)
}

// PaymentResult represents the result of a payment processing operation
type PaymentResult struct {
	TransactionID string
	Amount        float64
	Currency      string
	Status        string
	Timestamp     time.Time
}

// paymentService implements PaymentService interface
// It simulates a payment processing service with realistic behavior
type paymentService struct {
	// failureRate determines the probability of failure (0.0 to 1.0)
	failureRate float64
	// latency simulates network delay
	latency time.Duration
	// consecutiveFailures tracks failures for simulation
	consecutiveFailures int
	// maxConsecutiveFailures determines when to start succeeding again
	maxConsecutiveFailures int
}

// NewPaymentService creates a new payment service instance
// failureRate: probability of failure (0.0 to 1.0)
// latency: simulated network delay
func NewPaymentService(failureRate float64, latency time.Duration) PaymentService {
	return &paymentService{
		failureRate:            failureRate,
		latency:                latency,
		consecutiveFailures:    0,
		maxConsecutiveFailures: 5, // After 5 failures, start succeeding
	}
}

// ProcessPayment simulates processing a payment
// It can fail based on failureRate or succeed after maxConsecutiveFailures
func (p *paymentService) ProcessPayment(ctx context.Context, amount float64, currency string) (*PaymentResult, error) {
	// Simulate network latency
	select {
	case <-time.After(p.latency):
	case <-ctx.Done():
		return nil, fmt.Errorf("payment processing cancelled: %w", ctx.Err())
	}

	// Check if context is already cancelled
	if ctx.Err() != nil {
		return nil, fmt.Errorf("payment processing cancelled: %w", ctx.Err())
	}

	// Simulate realistic behavior: after maxConsecutiveFailures, start succeeding
	if p.consecutiveFailures >= p.maxConsecutiveFailures {
		p.consecutiveFailures = 0
		return p.createSuccessResult(amount, currency), nil
	}

	// Simulate failure based on failure rate
	if rand.Float64() < p.failureRate {
		p.consecutiveFailures++
		return nil, errors.New("payment service unavailable: network timeout")
	}

	// Success case
	p.consecutiveFailures = 0
	return p.createSuccessResult(amount, currency), nil
}

// createSuccessResult creates a successful payment result
func (p *paymentService) createSuccessResult(amount float64, currency string) *PaymentResult {
	return &PaymentResult{
		TransactionID: generateTransactionID(),
		Amount:        amount,
		Currency:      currency,
		Status:        "completed",
		Timestamp:     time.Now(),
	}
}

// generateTransactionID generates a unique transaction ID
func generateTransactionID() string {
	return fmt.Sprintf("TXN-%d-%d", time.Now().Unix(), rand.Intn(10000))
}
