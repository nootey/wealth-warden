// Package vehiclevaluation is a client for the car-price-estimator service.
package vehiclevaluation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// WebhookChannel is the id of the channel in the channels.yaml of car-price-estimator.
	WebhookChannel = "ww"

	apiPath           = "/api/v1"
	requestTimeout    = 30 * time.Second
	maxResponseBytes  = 5 << 20
	defaultRetryAfter = time.Minute

	statusDone   = "done"
	statusFailed = "failed"
)

var (
	ErrNotFinished = errors.New("the job is not finished")
	ErrNoChannel   = fmt.Errorf("car-price-estimator has no webhook channel %q", WebhookChannel)
)

type Car struct {
	Make    string `json:"make"`
	Model   string `json:"model"`
	Year    int    `json:"year"`
	Km      int    `json:"km"`
	Fuel    string `json:"fuel"`
	Gearbox string `json:"gearbox"`
	HP      int    `json:"hp,omitempty"`
	Notes   string `json:"notes,omitempty"`
}

type Valuation struct {
	FairPrice decimal.Decimal `json:"fair_price"`
	Currency  string          `json:"currency"`
	Estimate  struct {
		Confidence string `json:"confidence"`
	} `json:"estimate"`
}

// FailedError is a job that ended without a price.
type FailedError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *FailedError) Error() string {
	return fmt.Sprintf("the valuation failed with %s: %s", e.Code, e.Message)
}

type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("car-price-estimator answered %d %s: %s", e.Status, e.Code, e.Message)
}

// ErrorMessage explains an error to the user.
func ErrorMessage(err error) string {
	if errors.Is(err, ErrNoChannel) {
		return ErrNoChannel.Error() + " in channels.yaml"
	}
	var failed *FailedError
	if errors.As(err, &failed) && failed.Message != "" {
		return failed.Message
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		return "car-price-estimator does not answer at the configured URL"
	}
	switch apiErr.Status {
	case http.StatusUnauthorized:
		return "car-price-estimator does not accept the API key"
	case http.StatusForbidden:
		return "The API key needs the create and read scopes"
	}
	if apiErr.Message == "" {
		return fmt.Sprintf("car-price-estimator gave an unexpected answer (HTTP %d)", apiErr.Status)
	}
	return "car-price-estimator refused the request: " + apiErr.Message
}

type Client struct {
	http    *http.Client
	baseURL string
	apiKey  string
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		http: &http.Client{
			Timeout: requestTimeout,
			// A redirect could take the key to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
	}
}

// Check tests the URL, both scopes of the key and that there is a channel for the results.
func (c *Client) Check(ctx context.Context) error {
	resp, body, err := c.do(ctx, http.MethodGet, apiPath+"/valuations?limit=1", nil, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return newError(resp, body)
	}

	// A request without a car starts nothing: a key with the create scope gets HTTP 400.
	resp, body, err = c.do(ctx, http.MethodPost, apiPath+"/valuations", []byte(`{}`), nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusBadRequest {
		return newError(resp, body)
	}

	// The answer is HTTP 503 if any part is down, and it still lists the channels.
	_, body, err = c.do(ctx, http.MethodGet, "/readyz", nil, nil)
	if err != nil {
		return err
	}
	var ready struct {
		Services map[string]string `json:"services"`
	}
	if err := json.Unmarshal(body, &ready); err != nil {
		return fmt.Errorf("car-price-estimator returned an invalid status: %w", err)
	}
	if _, ok := ready.Services["channel-"+WebhookChannel]; !ok {
		return ErrNoChannel
	}
	return nil
}

// Submit returns the job id. The same idempotency key with the same car returns the first job again.
func (c *Client) Submit(ctx context.Context, idempotencyKey string, car Car) (string, error) {
	request, err := json.Marshal(struct {
		Car
		Channels []string `json:"channels"`
	}{car, []string{WebhookChannel}})
	if err != nil {
		return "", err
	}

	resp, body, err := c.do(ctx, http.MethodPost, apiPath+"/valuations", request, map[string]string{
		"Idempotency-Key": idempotencyKey,
	})
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusAccepted {
		return "", newError(resp, body)
	}

	var job struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &job); err != nil {
		return "", fmt.Errorf("car-price-estimator returned an invalid job: %w", err)
	}
	if job.ID == "" {
		return "", errors.New("car-price-estimator returned no job id")
	}
	return job.ID, nil
}

// Result returns ErrNotFinished while the job runs, and a FailedError if it ended without a price.
func (c *Client) Result(ctx context.Context, jobID string) (*Valuation, error) {
	var job struct {
		Status      string       `json:"status"`
		ValuationID string       `json:"valuation_id"`
		Error       *FailedError `json:"error"`
	}
	if err := c.get(ctx, apiPath+"/jobs/"+url.PathEscape(jobID), &job); err != nil {
		return nil, err
	}
	switch job.Status {
	case statusDone:
	case statusFailed:
		if job.Error == nil {
			return nil, &FailedError{Message: "The valuation failed"}
		}
		return nil, job.Error
	default:
		return nil, ErrNotFinished
	}

	var valuation Valuation
	if err := c.get(ctx, apiPath+"/valuations/"+url.PathEscape(job.ValuationID), &valuation); err != nil {
		return nil, err
	}
	return &valuation, nil
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	resp, body, err := c.do(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return newError(resp, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("car-price-estimator returned an invalid answer: %w", err)
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, headers map[string]string) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, nil, err
	}
	return resp, data, nil
}

func newError(resp *http.Response, body []byte) *Error {
	var parsed struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)

	retryAfter := defaultRetryAfter
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		retryAfter = time.Duration(seconds) * time.Second
	}
	return &Error{
		Status:     resp.StatusCode,
		Code:       parsed.Error.Code,
		Message:    parsed.Error.Message,
		RetryAfter: retryAfter,
	}
}
