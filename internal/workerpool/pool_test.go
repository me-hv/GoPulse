package workerpool

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gopulse/internal/models"
)

func TestPool_ConcurrencyLimits(t *testing.T) {
	var activeConnections int32
	var maxConnections int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&activeConnections, 1)
		defer atomic.AddInt32(&activeConnections, -1)

		for {
			max := atomic.LoadInt32(&maxConnections)
			if current > max {
				if atomic.CompareAndSwapInt32(&maxConnections, max, current) {
					break
				}
			} else {
				break
			}
		}

		time.Sleep(20 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	urls := make([]string, 15)
	for i := 0; i < 15; i++ {
		urls[i] = server.URL
	}

	// Create pool with 3 workers
	pool := New(3, 1*time.Second)
	resChan := pool.Start(context.Background(), urls)

	resultsCount := 0
	for r := range resChan {
		resultsCount++
		if r.Status != models.StatusUP {
			t.Errorf("Expected UP status, got %s", r.Status)
		}
	}

	if resultsCount != 15 {
		t.Errorf("Expected 15 results, got %d", resultsCount)
	}

	maxC := atomic.LoadInt32(&maxConnections)
	if maxC > 3 {
		t.Errorf("Concurrency exceeded worker limit. Max observed: %d, limit: 3", maxC)
	}
}

func TestPool_Cancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	urls := make([]string, 10)
	for i := 0; i < 10; i++ {
		urls[i] = server.URL
	}

	// Start pool and cancel after a short duration
	pool := New(2, 5*time.Second)
	resChan := pool.Start(context.Background(), urls)

	time.Sleep(10 * time.Millisecond)
	pool.Stop() // Cancel context

	resultsCount := 0
	for range resChan {
		resultsCount++
	}

	if resultsCount >= 10 {
		t.Errorf("Expected pool execution to stop early, but got all %d results", resultsCount)
	}
}
