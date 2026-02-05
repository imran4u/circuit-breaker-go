# Circuit Breaker Pattern for Payment Service

A production-ready Go implementation demonstrating the Circuit Breaker pattern for a Payment Service using the `github.com/sony/gobreaker` library.

## Overview

This project demonstrates how to implement a circuit breaker pattern to protect a payment service from cascading failures. The circuit breaker monitors the health of the payment service and automatically opens when failures exceed a threshold, preventing further requests from overwhelming a failing service.

### Circuit Breaker States

1. **CLOSED**: Normal operation - requests pass through to the service
2. **OPEN**: Circuit is open - requests fail immediately without calling the service (uses fallback)
3. **HALF-OPEN**: Testing recovery - limited requests allowed to test if service has recovered

## Project Structure

```
.
├── main.go           # Main execution flow and simulation
├── payment.go        # Payment service implementation
├── breaker.go        # Circuit breaker wrapper and configuration
├── payment_test.go   # Unit tests for payment service
├── breaker_test.go   # Unit tests for circuit breaker
├── go.mod           # Go module dependencies
└── README.md        # This file
```

## Features

- ✅ **Configurable failure threshold** - Trip circuit after N consecutive failures
- ✅ **Timeout for Open state** - Automatically transition to half-open after timeout
- ✅ **Half-open retry logic** - Test service recovery with limited requests
- ✅ **Context timeout handling** - Proper timeout management for requests
- ✅ **Fallback mechanism** - Return cached responses when circuit is open
- ✅ **Comprehensive logging** - Detailed logs of circuit breaker state transitions
- ✅ **Realistic simulation** - Simulates payment service with configurable failure rates
- ✅ **Full test coverage** - Unit tests for all components

## Prerequisites

- Go 1.21 or higher
- Internet connection (for downloading dependencies)

## Installation

1. Clone the repository:
```bash
cd /Users/imranali/go/src/github.com/personal/go-circuit-breaker
```

2. Download dependencies:
```bash
go mod download
```

## Running the Program

Run the main program to see the circuit breaker in action:

```bash
go run main.go payment.go breaker.go
```

### Expected Output

The program demonstrates three phases:

1. **Phase 1**: Simulates failures to trip the circuit breaker
   - Multiple payment requests fail
   - Circuit breaker transitions from CLOSED to OPEN
   - State transitions are logged

2. **Phase 2**: Circuit is OPEN
   - Requests fail immediately without calling the service
   - Fallback mechanism returns cached responses
   - Demonstrates protection against cascading failures

3. **Phase 3**: Circuit enters HALF-OPEN state
   - After timeout, circuit allows limited requests
   - Service starts succeeding
   - Circuit transitions back to CLOSED

## Running Tests

Run all tests:

```bash
go test -v ./...
```

Run tests for a specific package:

```bash
# Test payment service
go test -v -run TestPaymentService

# Test circuit breaker
go test -v -run TestPaymentCircuitBreaker
```

Run specific test:

```bash
go test -v -run TestPaymentCircuitBreaker_TripToOpenState
```

### Test Coverage

Generate test coverage report:

```bash
go test -cover ./...
```

Generate detailed coverage report:

```bash
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## Configuration

The circuit breaker can be configured in `main.go`:

```go
config := DefaultCircuitBreakerConfig()
config.FailureThreshold = 3  // Trip after 3 consecutive failures
config.Timeout = 5 * time.Second  // Stay open for 5 seconds
config.MaxRequests = 2  // Allow 2 requests in half-open state
```

### Configuration Parameters

- **Name**: Identifier for the circuit breaker
- **MaxRequests**: Maximum requests allowed in half-open state
- **Interval**: Time window for counting failures in closed state
- **Timeout**: Duration to stay in open state before transitioning to half-open
- **FailureThreshold**: Number of consecutive failures to trip the circuit

## Code Quality

The code follows Go best practices:

- ✅ Idiomatic Go code
- ✅ Clean error handling
- ✅ No global variables (except necessary ones)
- ✅ Interfaces for testability (`PaymentService` interface)
- ✅ Meaningful comments and documentation
- ✅ Proper context handling
- ✅ Thread-safe fallback cache using `sync.Map`

## Key Components

### PaymentService Interface

```go
type PaymentService interface {
    ProcessPayment(ctx context.Context, amount float64, currency string) (*PaymentResult, error)
}
```

Allows for easy mocking in tests and dependency injection.

### PaymentCircuitBreaker

Wraps `gobreaker.CircuitBreaker` with:
- Context timeout handling
- Fallback mechanism with caching
- Enhanced logging
- State monitoring

### Circuit Breaker States Explained

- **CLOSED**: Normal operation. All requests pass through. Failures are counted.
- **OPEN**: Circuit is tripped. Requests fail immediately. No service calls made.
- **HALF-OPEN**: Testing recovery. Limited requests allowed to test if service recovered.

## Example Usage

```go
// Create payment service
paymentService := NewPaymentService(0.2, 100*time.Millisecond)

// Configure circuit breaker
config := DefaultCircuitBreakerConfig()
config.FailureThreshold = 3
cb := NewPaymentCircuitBreaker(config, logger)

// Execute payment with circuit breaker
result, err := cb.ExecuteWithContext(
    ctx,
    func(ctx context.Context) (*PaymentResult, error) {
        return paymentService.ProcessPayment(ctx, 100.0, "USD")
    },
    "payment-key",
)
```

## Testing Strategy

The test suite includes:

1. **Payment Service Tests**:
   - Success scenarios
   - Failure scenarios
   - Context timeout handling
   - Context cancellation
   - Failure rate simulation

2. **Circuit Breaker Tests**:
   - Successful execution
   - Failure handling
   - State transitions (CLOSED → OPEN → HALF-OPEN → CLOSED)
   - Fallback mechanism
   - Context timeout handling
   - Half-open recovery

3. **Table-Driven Tests**:
   - Multiple failure rate scenarios
   - Different state transition scenarios

## Troubleshooting

### Dependencies not found

If you get dependency errors, run:

```bash
go mod tidy
go mod download
```

### Tests failing

Make sure all dependencies are installed:

```bash
go mod download
go test ./...
```

## License

This is a demonstration project for educational purposes.

## References

- [gobreaker library](https://github.com/sony/gobreaker)
- [Circuit Breaker Pattern](https://martinfowler.com/bliki/CircuitBreaker.html)
