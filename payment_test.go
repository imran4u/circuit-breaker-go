package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

// mockPaymentService is a mock implementation of PaymentService for testing
type mockPaymentService struct {
	shouldFail bool
	latency    time.Duration
	callCount  int
}

func (m *mockPaymentService) ProcessPayment(ctx context.Context, amount float64, currency string) (*PaymentResult, error) {
	m.callCount++
	time.Sleep(m.latency)

	if m.shouldFail {
		return nil, errors.New("mock payment service error")
	}

	return &PaymentResult{
		TransactionID: "MOCK-TXN-123",
		Amount:        amount,
		Currency:      currency,
		Status:        "completed",
		Timestamp:     time.Now(),
	}, nil
}

func TestPaymentService_ProcessPayment_Success(t *testing.T) {
	service := NewPaymentService(0.0, 10*time.Millisecond) // 0% failure rate
	ctx := context.Background()

	result, err := service.ProcessPayment(ctx, 100.0, "USD")

	if err != nil {
		t.Fatalf("Expected success, got error: %v", err)
	}

	if result == nil {
		t.Fatal("Expected result, got nil")
	}

	if result.Amount != 100.0 {
		t.Errorf("Expected amount 100.0, got %.2f", result.Amount)
	}

	if result.Currency != "USD" {
		t.Errorf("Expected currency USD, got %s", result.Currency)
	}

	if result.Status != "completed" {
		t.Errorf("Expected status 'completed', got %s", result.Status)
	}

	if result.TransactionID == "" {
		t.Error("Expected transaction ID, got empty string")
	}
}

func TestPaymentService_ProcessPayment_Failure(t *testing.T) {
	service := NewPaymentService(1.0, 10*time.Millisecond) // 100% failure rate
	ctx := context.Background()

	// Try multiple times to ensure we get a failure
	var err error
	for i := 0; i < 10; i++ {
		_, err = service.ProcessPayment(ctx, 100.0, "USD")
		if err != nil {
			break
		}
	}

	if err == nil {
		t.Fatal("Expected error, got nil")
	}
}

func TestPaymentService_ProcessPayment_ContextTimeout(t *testing.T) {
	service := NewPaymentService(0.0, 100*time.Millisecond) // No failure, but slow
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := service.ProcessPayment(ctx, 100.0, "USD")

	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	if ctx.Err() != context.DeadlineExceeded {
		t.Errorf("Expected DeadlineExceeded, got %v", ctx.Err())
	}
}

func TestPaymentService_ProcessPayment_ContextCancellation(t *testing.T) {
	service := NewPaymentService(0.0, 100*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())

	// Cancel immediately
	cancel()

	_, err := service.ProcessPayment(ctx, 100.0, "USD")

	if err == nil {
		t.Fatal("Expected cancellation error, got nil")
	}
}

// Table-driven test for different failure rates
func TestPaymentService_FailureRate(t *testing.T) {
	tests := []struct {
		name        string
		failureRate float64
		iterations  int
		minFailures int // Minimum expected failures
	}{
		{
			name:        "zero failure rate",
			failureRate: 0.0,
			iterations:  10,
			minFailures: 0,
		},
		{
			name:        "low failure rate",
			failureRate: 0.2,
			iterations:  20,
			minFailures: 1,
		},
		{
			name:        "high failure rate",
			failureRate: 0.8,
			iterations:  20,
			minFailures: 10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewPaymentService(tt.failureRate, 10*time.Millisecond)
			ctx := context.Background()

			failures := 0
			for i := 0; i < tt.iterations; i++ {
				_, err := service.ProcessPayment(ctx, 100.0, "USD")
				if err != nil {
					failures++
				}
			}

			if failures < tt.minFailures {
				t.Errorf("Expected at least %d failures, got %d", tt.minFailures, failures)
			}
		})
	}
}
