package workerpool

import (
	"context"
	"sync"
	"time"

	"gopulse/internal/checker"
	"gopulse/internal/models"
)

// Pool manages concurrency for URL checks.
type Pool struct {
	workers    int
	timeout    time.Duration
	mu         sync.Mutex
	cancelFunc context.CancelFunc
	ctx        context.Context
}

// New creates a new worker pool.
func New(workers int, timeout time.Duration) *Pool {
	return &Pool{
		workers: workers,
		timeout: timeout,
	}
}

// Start schedules URLs to be checked across workers and outputs results on the returned channel.
func (p *Pool) Start(ctx context.Context, urls []string) <-chan models.CheckResult {
	out := make(chan models.CheckResult, len(urls))

	p.mu.Lock()
	p.ctx, p.cancelFunc = context.WithCancel(ctx)
	p.mu.Unlock()

	go func() {
		defer close(out)

		urlChan := make(chan string, len(urls))
		for _, u := range urls {
			urlChan <- u
		}
		close(urlChan)

		var wg sync.WaitGroup
		numWorkers := p.workers
		if numWorkers > len(urls) {
			numWorkers = len(urls)
		}
		if numWorkers <= 0 {
			numWorkers = 1
		}

		for i := 0; i < numWorkers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					p.mu.Lock()
					select {
					case <-p.ctx.Done():
						p.mu.Unlock()
						return
					default:
						p.mu.Unlock()
					}

					select {
					case <-p.ctx.Done():
						return
					case u, ok := <-urlChan:
						if !ok {
							return
						}
						// Process URL
						res := checker.CheckURL(p.ctx, u, p.timeout)
						out <- res
					}
				}
			}()
		}
		wg.Wait()
	}()

	return out
}

// Stop cancels the running workers.
func (p *Pool) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancelFunc != nil {
		p.cancelFunc()
	}
}
