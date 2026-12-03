package collector

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// StatusError описывает ошибочный HTTP-ответ внешнего API.
type StatusError struct {
	Status     int
	RetryAfter time.Duration
	Body       string
}

func (e *StatusError) Error() string {
	if e.Status == 0 {
		return "network error: " + e.Body
	}
	return fmt.Sprintf("http %d: %s", e.Status, e.Body)
}

// Retryable сообщает, имеет ли смысл повторить запрос.
func (e *StatusError) Retryable() bool {
	return e.Status == 0 || e.Status == http.StatusTooManyRequests || e.Status >= 500
}

// RetryPolicy — повторные попытки с экспоненциальной задержкой и jitter.
type RetryPolicy struct {
	Attempts  int
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

// DefaultRetryPolicy возвращает политику, рассчитанную на API Steam:
// 3 попытки, 1s → 2s → 4s, но не дольше 15 секунд.
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{Attempts: 3, BaseDelay: time.Second, MaxDelay: 15 * time.Second}
}

// Do выполняет операцию, повторяя её при временных ошибках.
func (p RetryPolicy) Do(ctx context.Context, operation func(context.Context) error) error {
	attempts := p.Attempts
	if attempts <= 0 {
		attempts = 1
	}
	base := p.BaseDelay
	if base <= 0 {
		base = time.Second
	}
	maxDelay := p.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 15 * time.Second
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		err := operation(ctx)
		if err == nil {
			return nil
		}
		lastErr = err

		var statusErr *StatusError
		if !errors.As(err, &statusErr) || !statusErr.Retryable() || attempt == attempts {
			return err
		}

		delay := base * time.Duration(1<<(attempt-1))
		if statusErr.RetryAfter > 0 {
			// Retry-After — нижняя граница, её нельзя уменьшать jitter'ом.
			delay = statusErr.RetryAfter
		} else {
			// jitter ±20%, чтобы несколько воркеров не били API синхронно
			delay = time.Duration(float64(delay) * (0.8 + rand.Float64()*0.4))
		}
		if delay > maxDelay {
			delay = maxDelay
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

// newHTTPClient создаёт клиент с таймаутами и ограничением на соединения.
func newHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 20
	transport.MaxIdleConnsPerHost = 4
	transport.IdleConnTimeout = 60 * time.Second
	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}

// readStatusError превращает не-200 ответ в StatusError с телом (обрезанным).
func readStatusError(res *http.Response) *StatusError {
	body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	statusErr := &StatusError{
		Status: res.StatusCode,
		Body:   string(body),
	}
	if res.StatusCode == http.StatusTooManyRequests {
		statusErr.RetryAfter = parseRetryAfter(res.Header.Get("Retry-After"))
	}
	return statusErr
}

// parseRetryAfter поддерживает оба формата заголовка: секунды и HTTP-дату.
func parseRetryAfter(value string) time.Duration {
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		if delay := time.Until(at); delay > 0 {
			return delay
		}
	}
	return 0
}
