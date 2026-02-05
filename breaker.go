package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/sony/gobreaker"
)

// CircuitBreakerConfig holds configuration for the circuit breaker
type CircuitBreakerConfig struct {
	// Name identifies the circuit breaker
	Name string
	// MaxRequests is the maximum number of requests allowed to pass through
	// when half-open state is entered
	MaxRequests uint32
	// Interval is the cyclic period of the closed state for the circuit breaker
	// to clear the internal counts
	Interval time.Duration
	// Timeout is the period of the open state, after which the state of the
	// circuit breaker becomes half-open
	Timeout time.Duration
	// FailureThreshold is the number of consecutive failures required to trip
	// the circuit breaker to open state
	FailureThreshold uint32
}

// DefaultCircuitBreakerConfig returns a default configuration
func DefaultCircuitBreakerConfig() CircuitBreakerConfig {
	return CircuitBreakerConfig{
		Name:             "PaymentService",
		MaxRequests:      3,
		Interval:         10 * time.Second,
		Timeout:          5 * time.Second,
		FailureThreshold: 3,
	}
}

// PaymentCircuitBreaker wraps the gobreaker.CircuitBreaker with payment-specific logic
type PaymentCircuitBreaker struct {
	cb           *gobreaker.CircuitBreaker
	config       CircuitBreakerConfig
	fallbackCache *sync.Map // Thread-safe cache for fallback responses
	logger       *log.Logger
}

// NewPaymentCircuitBreaker creates a new payment circuit breaker
func NewPaymentCircuitBreaker(config CircuitBreakerConfig, logger *log.Logger) *PaymentCircuitBreaker {
	settings := gobreaker.Settings{
		Name:        config.Name,
		MaxRequests: config.MaxRequests,
		Interval:    config.Interval,
		Timeout:     config.Timeout,
		// ReadyToTrip is called whenever a request fails in the closed state
		// It determines if the circuit breaker should trip to open state
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			// Trip to open state when consecutive failures reach threshold
			return counts.ConsecutiveFailures >= config.FailureThreshold
		},
		// OnStateChange is called whenever the state of the circuit breaker changes
		// States:
		// - Closed: Normal operation, requests pass through
		// - Open: Circuit is open, requests fail immediately without calling the service
		// - HalfOpen: Testing if service has recovered, limited requests allowed
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			logger.Printf("[CIRCUIT BREAKER] %s state changed: %s -> %s", name, stateToString(from), stateToString(to))
			logger.Printf("[CIRCUIT BREAKER] %s - %s", name, getStateDescription(to))
		},
	}

	cb := gobreaker.NewCircuitBreaker(settings)

	return &PaymentCircuitBreaker{
		cb:            cb,
		config:        config,
		fallbackCache: &sync.Map{},
		logger:        logger,
	}
}

// ExecuteWithContext executes a payment operation with context timeout handling
// and fallback mechanism when circuit is open
func (pcb *PaymentCircuitBreaker) ExecuteWithContext(
	ctx context.Context,
	fn func(context.Context) (*PaymentResult, error),
	fallbackKey string,
) (*PaymentResult, error) {
	// Create a context with timeout for the operation
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	// Try to execute through circuit breaker
	result, err := pcb.cb.Execute(func() (interface{}, error) {
		return fn(operationCtx)
	})

	// If circuit breaker returned an error, check if it's open
	if err != nil {
		// Check if circuit is open (gobreaker returns ErrOpenState)
		if err == gobreaker.ErrOpenState {
			pcb.logger.Printf("[CIRCUIT BREAKER] Circuit is OPEN, using fallback for key: %s", fallbackKey)
			return pcb.getFallback(fallbackKey)
		}

		// Check if context was cancelled or timed out
		if operationCtx.Err() == context.DeadlineExceeded {
			pcb.logger.Printf("[CIRCUIT BREAKER] Request timeout, using fallback for key: %s", fallbackKey)
			return pcb.getFallback(fallbackKey)
		}

		// Other errors (service errors, etc.)
		return nil, err
	}

	// Success - cache the result for fallback use
	if paymentResult, ok := result.(*PaymentResult); ok {
		pcb.cacheFallback(fallbackKey, paymentResult)
		return paymentResult, nil
	}

	return nil, fmt.Errorf("unexpected result type")
}

// getFallback retrieves a cached fallback response
func (pcb *PaymentCircuitBreaker) getFallback(key string) (*PaymentResult, error) {
	if cached, ok := pcb.fallbackCache.Load(key); ok {
		if result, ok := cached.(*PaymentResult); ok {
			pcb.logger.Printf("[FALLBACK] Returning cached response for key: %s", key)
			return result, nil
		}
	}

	// No fallback available
	return nil, fmt.Errorf("circuit breaker is open and no fallback available for key: %s", key)
}

// cacheFallback stores a response for fallback use
func (pcb *PaymentCircuitBreaker) cacheFallback(key string, result *PaymentResult) {
	pcb.fallbackCache.Store(key, result)
}

// GetState returns the current state of the circuit breaker
func (pcb *PaymentCircuitBreaker) GetState() gobreaker.State {
	return pcb.cb.State()
}

// GetCounts returns the current counts of the circuit breaker
func (pcb *PaymentCircuitBreaker) GetCounts() gobreaker.Counts {
	return pcb.cb.Counts()
}

// stateToString converts gobreaker.State to string
func stateToString(state gobreaker.State) string {
	switch state {
	case gobreaker.StateClosed:
		return "CLOSED"
	case gobreaker.StateOpen:
		return "OPEN"
	case gobreaker.StateHalfOpen:
		return "HALF-OPEN"
	default:
		return "UNKNOWN"
	}
}

// getStateDescription returns a description of the circuit breaker state
func getStateDescription(state gobreaker.State) string {
	switch state {
	case gobreaker.StateClosed:
		return "Normal operation - requests pass through to service"
	case gobreaker.StateOpen:
		return "Circuit is open - requests fail immediately, service is unavailable"
	case gobreaker.StateHalfOpen:
		return "Testing recovery - limited requests allowed to test if service recovered"
	default:
		return "Unknown state"
	}
}
