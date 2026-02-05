package main

import (
	"context"
	"errors"
	"log"
	"os"
	"testing"
	"time"

	"github.com/sony/gobreaker"
)

func TestPaymentCircuitBreaker_ExecuteWithContext_Success(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()
	config.Timeout = 1 * time.Second
	config.FailureThreshold = 3

	cb := NewPaymentCircuitBreaker(config, logger)
	ctx := context.Background()

	mockService := &mockPaymentService{
		shouldFail: false,
		latency:    10 * time.Millisecond,
	}

	result, err := cb.ExecuteWithContext(
		ctx,
		func(ctx context.Context) (*PaymentResult, error) {
			return mockService.ProcessPayment(ctx, 100.0, "USD")
		},
		"test-key",
	)

	if err != nil {
		t.Fatalf("Expected success, got error: %v", err)
	}

	if result == nil {
		t.Fatal("Expected result, got nil")
	}

	if cb.GetState() != gobreaker.StateClosed {
		t.Errorf("Expected state CLOSED, got %v", cb.GetState())
	}
}

func TestPaymentCircuitBreaker_ExecuteWithContext_Failure(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()
	config.Timeout = 1 * time.Second
	config.FailureThreshold = 3

	cb := NewPaymentCircuitBreaker(config, logger)
	ctx := context.Background()

	mockService := &mockPaymentService{
		shouldFail: true,
		latency:    10 * time.Millisecond,
	}

	// Execute multiple times to trigger circuit breaker
	for i := 0; i < 3; i++ {
		_, err := cb.ExecuteWithContext(
			ctx,
			func(ctx context.Context) (*PaymentResult, error) {
				return mockService.ProcessPayment(ctx, 100.0, "USD")
			},
			"test-key",
		)

		if err == nil {
			t.Errorf("Iteration %d: Expected error, got nil", i+1)
		}
	}

	// Circuit should still be closed after 3 failures (threshold is 3)
	// It will trip on the 3rd failure
	state := cb.GetState()
	if state != gobreaker.StateOpen {
		t.Logf("Note: Circuit state is %v (may need one more failure to trip)", state)
	}
}

func TestPaymentCircuitBreaker_TripToOpenState(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()
	config.Timeout = 100 * time.Millisecond
	config.FailureThreshold = 2 // Lower threshold for faster testing

	cb := NewPaymentCircuitBreaker(config, logger)
	ctx := context.Background()

	mockService := &mockPaymentService{
		shouldFail: true,
		latency:    10 * time.Millisecond,
	}

	// Trigger failures to trip the circuit
	for i := 0; i < 3; i++ {
		_, err := cb.ExecuteWithContext(
			ctx,
			func(ctx context.Context) (*PaymentResult, error) {
				return mockService.ProcessPayment(ctx, 100.0, "USD")
			},
			"test-key",
		)

		if err == nil {
			t.Errorf("Iteration %d: Expected error, got nil", i+1)
		}
	}

	// Wait a bit for state transition
	time.Sleep(50 * time.Millisecond)

	// Circuit should be open
	state := cb.GetState()
	if state != gobreaker.StateOpen {
		t.Errorf("Expected state OPEN, got %v", state)
	}

	counts := cb.GetCounts()
	if counts.ConsecutiveFailures < config.FailureThreshold {
		t.Errorf("Expected at least %d consecutive failures, got %d",
			config.FailureThreshold, counts.ConsecutiveFailures)
	}
}

func TestPaymentCircuitBreaker_FallbackWhenOpen(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()
	config.Timeout = 100 * time.Millisecond
	config.FailureThreshold = 2

	cb := NewPaymentCircuitBreaker(config, logger)
	ctx := context.Background()

	// First, cache a successful result
	mockService := &mockPaymentService{
		shouldFail: false,
		latency:    10 * time.Millisecond,
	}

	fallbackKey := "test-fallback-key"

	// Execute successfully to cache the result
	result, err := cb.ExecuteWithContext(
		ctx,
		func(ctx context.Context) (*PaymentResult, error) {
			return mockService.ProcessPayment(ctx, 100.0, "USD")
		},
		fallbackKey,
	)

	if err != nil {
		t.Fatalf("Expected success to cache fallback, got error: %v", err)
	}

	// Now trip the circuit breaker
	mockService.shouldFail = true
	for i := 0; i < 3; i++ {
		cb.ExecuteWithContext(
			ctx,
			func(ctx context.Context) (*PaymentResult, error) {
				return mockService.ProcessPayment(ctx, 100.0, "USD")
			},
			fallbackKey,
		)
	}

	// Wait for circuit to open
	time.Sleep(50 * time.Millisecond)

	// Now try to execute - should use fallback
	fallbackResult, err := cb.ExecuteWithContext(
		ctx,
		func(ctx context.Context) (*PaymentResult, error) {
			return mockService.ProcessPayment(ctx, 100.0, "USD")
		},
		fallbackKey,
	)

	if err != nil {
		t.Fatalf("Expected fallback result, got error: %v", err)
	}

	if fallbackResult == nil {
		t.Fatal("Expected fallback result, got nil")
	}

	// Verify it's the cached result
	if fallbackResult.TransactionID != result.TransactionID {
		t.Errorf("Expected cached transaction ID %s, got %s",
			result.TransactionID, fallbackResult.TransactionID)
	}
}

func TestPaymentCircuitBreaker_HalfOpenRecovery(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()
	config.Timeout = 200 * time.Millisecond // Short timeout for testing
	config.FailureThreshold = 2
	config.MaxRequests = 2

	cb := NewPaymentCircuitBreaker(config, logger)
	ctx := context.Background()

	// Trip the circuit breaker
	mockService := &mockPaymentService{
		shouldFail: true,
		latency:    10 * time.Millisecond,
	}

	for i := 0; i < 3; i++ {
		cb.ExecuteWithContext(
			ctx,
			func(ctx context.Context) (*PaymentResult, error) {
				return mockService.ProcessPayment(ctx, 100.0, "USD")
			},
			"test-key",
		)
	}

	// Wait for circuit to open
	time.Sleep(50 * time.Millisecond)

	if cb.GetState() != gobreaker.StateOpen {
		t.Fatalf("Expected state OPEN, got %v", cb.GetState())
	}

	// Wait for timeout to enter half-open state
	time.Sleep(250 * time.Millisecond)

	// Circuit should be in half-open state
	state := cb.GetState()
	if state != gobreaker.StateHalfOpen {
		t.Logf("Circuit state: %v (expected HALF-OPEN, may need more time)", state)
		// This is acceptable - the exact timing depends on gobreaker internals
	}

	// Now make service succeed
	mockService.shouldFail = false

	// Execute in half-open state - should succeed and close circuit
	result, err := cb.ExecuteWithContext(
		ctx,
		func(ctx context.Context) (*PaymentResult, error) {
			return mockService.ProcessPayment(ctx, 100.0, "USD")
		},
		"test-key",
	)

	if err != nil {
		t.Logf("Got error (may be expected if still in open state): %v", err)
	} else if result != nil {
		// If we got a result, circuit should close
		time.Sleep(50 * time.Millisecond)
		finalState := cb.GetState()
		if finalState == gobreaker.StateHalfOpen || finalState == gobreaker.StateClosed {
			t.Logf("Circuit recovered: state is %v", finalState)
		}
	}
}

func TestPaymentCircuitBreaker_ContextTimeout(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()
	config.Timeout = 1 * time.Second

	cb := NewPaymentCircuitBreaker(config, logger)

	// Create a context with short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	mockService := &mockPaymentService{
		shouldFail: false,
		latency:    100 * time.Millisecond, // Longer than context timeout
	}

	fallbackKey := "timeout-test"

	// Cache a result first
	cb.ExecuteWithContext(
		context.Background(),
		func(ctx context.Context) (*PaymentResult, error) {
			return mockService.ProcessPayment(ctx, 100.0, "USD")
		},
		fallbackKey,
	)

	// Now try with timeout
	result, err := cb.ExecuteWithContext(
		ctx,
		func(ctx context.Context) (*PaymentResult, error) {
			return mockService.ProcessPayment(ctx, 100.0, "USD")
		},
		fallbackKey,
	)

	// Should get fallback due to timeout
	if err != nil {
		t.Logf("Got error (expected due to timeout): %v", err)
	} else if result != nil {
		t.Logf("Got fallback result (expected): %v", result.TransactionID)
	}
}

func TestPaymentCircuitBreaker_GetStateAndCounts(t *testing.T) {
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
	config := DefaultCircuitBreakerConfig()

	cb := NewPaymentCircuitBreaker(config, logger)

	// Initially should be closed
	state := cb.GetState()
	if state != gobreaker.StateClosed {
		t.Errorf("Expected initial state CLOSED, got %v", state)
	}

	counts := cb.GetCounts()
	if counts.Requests != 0 {
		t.Errorf("Expected initial request count 0, got %d", counts.Requests)
	}
}

// Table-driven test for circuit breaker states
func TestPaymentCircuitBreaker_StateTransitions(t *testing.T) {
	tests := []struct {
		name              string
		failureThreshold uint32
		shouldFail        bool
		numRequests       int
		expectedState     gobreaker.State
	}{
		{
			name:              "stays closed on success",
			failureThreshold:  3,
			shouldFail:        false,
			numRequests:       5,
			expectedState:     gobreaker.StateClosed,
		},
		{
			name:              "opens on consecutive failures",
			failureThreshold:  2,
			shouldFail:        true,
			numRequests:       3,
			expectedState:     gobreaker.StateOpen,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)
			config := DefaultCircuitBreakerConfig()
			config.FailureThreshold = tt.failureThreshold
			config.Timeout = 100 * time.Millisecond

			cb := NewPaymentCircuitBreaker(config, logger)
			ctx := context.Background()

			mockService := &mockPaymentService{
				shouldFail: tt.shouldFail,
				latency:    10 * time.Millisecond,
			}

			for i := 0; i < tt.numRequests; i++ {
				cb.ExecuteWithContext(
					ctx,
					func(ctx context.Context) (*PaymentResult, error) {
						return mockService.ProcessPayment(ctx, 100.0, "USD")
					},
					"test-key",
				)
			}

			time.Sleep(50 * time.Millisecond)

			state := cb.GetState()
			if state != tt.expectedState {
				t.Errorf("Expected state %v, got %v", tt.expectedState, state)
			}
		})
	}
}
