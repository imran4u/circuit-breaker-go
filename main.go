package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"

	"github.com/sony/gobreaker"
)

func main() {
	// Initialize logger
	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lmicroseconds)
	logger.Println("=== Payment Service with Circuit Breaker ===")
	logger.Println()

	// Initialize random seed for realistic simulation
	rand.Seed(time.Now().UnixNano())

	// Create payment service with configurable failure rate
	// Start with high failure rate to trigger circuit breaker
	paymentService := NewPaymentService(0.8, 100*time.Millisecond)

	// Configure circuit breaker
	config := DefaultCircuitBreakerConfig()
	config.FailureThreshold = 3 // Trip after 3 consecutive failures
	config.Timeout = 5 * time.Second // Stay open for 5 seconds
	config.MaxRequests = 2 // Allow 2 requests in half-open state

	logger.Printf("Circuit Breaker Configuration:")
	logger.Printf("  Name: %s", config.Name)
	logger.Printf("  Failure Threshold: %d", config.FailureThreshold)
	logger.Printf("  Timeout: %v", config.Timeout)
	logger.Printf("  Max Requests (Half-Open): %d", config.MaxRequests)
	logger.Printf("  Interval: %v", config.Interval)
	logger.Println()

	// Create circuit breaker
	cb := NewPaymentCircuitBreaker(config, logger)

	// Simulate payment processing requests
	ctx := context.Background()
	amounts := []float64{100.0, 200.0, 150.0, 300.0, 250.0}
	currencies := []string{"USD", "EUR", "GBP", "USD", "EUR"}

	logger.Println("Starting payment processing simulation...")
	logger.Println("Note: Initial requests will likely fail to demonstrate circuit breaker behavior")
	logger.Println()

	// Phase 1: Simulate failures to trip the circuit breaker
	logger.Println("=== Phase 1: Simulating failures to trip circuit breaker ===")
	for i := 0; i < 5; i++ {
		processPaymentRequest(ctx, cb, paymentService, amounts[i%len(amounts)], currencies[i%len(currencies)], logger, i+1)
		time.Sleep(500 * time.Millisecond)
	}

	logger.Println()
	logger.Println("=== Waiting for circuit breaker timeout (5 seconds) ===")
	logger.Println("Circuit breaker is now OPEN - requests will use fallback")
	time.Sleep(6 * time.Second)

	// Phase 2: Circuit is open, demonstrate fallback
	logger.Println()
	logger.Println("=== Phase 2: Circuit is OPEN - demonstrating fallback ===")
	for i := 0; i < 3; i++ {
		processPaymentRequest(ctx, cb, paymentService, amounts[i%len(amounts)], currencies[i%len(currencies)], logger, i+6)
		time.Sleep(500 * time.Millisecond)
	}

	logger.Println()
	logger.Println("=== Phase 3: Circuit enters HALF-OPEN state ===")
	logger.Println("Testing if service has recovered...")

	// Phase 3: Circuit enters half-open, service should start succeeding
	// Modify payment service to start succeeding
	paymentService = NewPaymentService(0.1, 100*time.Millisecond) // Low failure rate

	for i := 0; i < 5; i++ {
		processPaymentRequest(ctx, cb, paymentService, amounts[i%len(amounts)], currencies[i%len(currencies)], logger, i+9)
		time.Sleep(500 * time.Millisecond)
	}

	// Print final state
	logger.Println()
	logger.Println("=== Final Circuit Breaker State ===")
	printCircuitBreakerState(cb, logger)
}

// processPaymentRequest processes a single payment request through the circuit breaker
func processPaymentRequest(
	ctx context.Context,
	cb *PaymentCircuitBreaker,
	paymentService PaymentService,
	amount float64,
	currency string,
	logger *log.Logger,
	requestNum int,
) {
	fallbackKey := fmt.Sprintf("payment-%s-%.2f", currency, amount)

	logger.Printf("[REQUEST %d] Processing payment: %.2f %s", requestNum, amount, currency)

	result, err := cb.ExecuteWithContext(
		ctx,
		func(ctx context.Context) (*PaymentResult, error) {
			return paymentService.ProcessPayment(ctx, amount, currency)
		},
		fallbackKey,
	)

	if err != nil {
		logger.Printf("[REQUEST %d] ❌ FAILED: %v", requestNum, err)
	} else {
		logger.Printf("[REQUEST %d] ✅ SUCCESS: TransactionID=%s, Status=%s, Amount=%.2f %s",
			requestNum, result.TransactionID, result.Status, result.Amount, result.Currency)
	}

	// Print current circuit breaker state
	state := cb.GetState()
	counts := cb.GetCounts()
	logger.Printf("[REQUEST %d] Circuit State: %s | Requests: %d | Successes: %d | Failures: %d | Consecutive Failures: %d",
		requestNum, stateToString(state), counts.Requests, counts.TotalSuccesses, counts.TotalFailures, counts.ConsecutiveFailures)
	logger.Println()
}

// printCircuitBreakerState prints the current state of the circuit breaker
func printCircuitBreakerState(cb *PaymentCircuitBreaker, logger *log.Logger) {
	state := cb.GetState()
	counts := cb.GetCounts()

	logger.Printf("State: %s", stateToString(state))
	logger.Printf("Total Requests: %d", counts.Requests)
	logger.Printf("Total Successes: %d", counts.TotalSuccesses)
	logger.Printf("Total Failures: %d", counts.TotalFailures)
	logger.Printf("Consecutive Failures: %d", counts.ConsecutiveFailures)
}

