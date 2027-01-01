// Package invoicr is a client for the invoicr receipt service in lite mode.
package invoicr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// WebhookChannel is the id of the channel in invoicr's channels.yaml.
	WebhookChannel = "ww"

	StatusOK     = "ok"
	StatusFailed = "failed"

	// ReceiptID is the classification id for the whole receipt; the others are line ids.
	ReceiptID = "receipt"

	// The server's limits in lite mode.
	MaxCategories = 50
	MaxPhotoBytes = 15 << 20

	requestTimeout    = 30 * time.Second
	maxResponseBytes  = 5 << 20
	defaultRetryAfter = 5 * time.Second
)

var (
	ErrNotFinished = errors.New("the job is not finished")
	ErrNoChannel   = fmt.Errorf("invoicr has no webhook channel %q", WebhookChannel)
)

type Category struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type channel struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type channelList struct {
	Channels []channel `json:"channels"`
}

type Photo struct {
	Name        string
	ContentType string
	Data        []byte
}

type Result struct {
	Status  string `json:"status"`
	Invoice *struct {
		IssueDate *string `json:"issue_date"`
		Currency  *string `json:"currency"`
		Seller    struct {
			Name *string `json:"name"`
		} `json:"seller"`
		Totals struct {
			WithVAT *decimal.Decimal `json:"with_vat"`
		} `json:"totals"`
		Lines []struct {
			ID            string           `json:"id"`
			Name          string           `json:"name"`
			AmountWithVAT *decimal.Decimal `json:"amount_with_vat"`
		} `json:"lines"`
	} `json:"invoice"`
	Checks *struct {
		LineAmountsMatch *bool `json:"line_amounts_match"`
	} `json:"checks"`
	Classification []struct {
		ID       string    `json:"id"`
		Category *Category `json:"category"`
	} `json:"classification"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("invoicr answered %d %s: %s", e.Status, e.Code, e.Message)
}

// ErrorMessage explains an error to the user.
func ErrorMessage(err error) string {
	if errors.Is(err, ErrNoChannel) {
		return ErrNoChannel.Error() + " in channels.yaml"
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		return "invoicr does not answer at the configured URL"
	}
	switch apiErr.Status {
	case http.StatusUnauthorized:
		return "invoicr does not accept the API key"
	case http.StatusForbidden:
		return "The API key does not have the permission to extract receipts"
	}
	if apiErr.Message == "" {
		return fmt.Sprintf("invoicr gave an unexpected answer (HTTP %d)", apiErr.Status)
	}
	return "invoicr refused the request: " + apiErr.Message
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
			// A redirect could take the photo to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
	}
}

// Check tests the URL, the key and that invoicr has the channel for the results.
func (c *Client) Check(ctx context.Context) error {
	resp, body, err := c.do(ctx, http.MethodGet, "/v1/channels", nil, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return newError(resp, body)
	}

	var list channelList
	if err := json.Unmarshal(body, &list); err != nil {
		return fmt.Errorf("invoicr returned an invalid list of channels: %w", err)
	}
	for _, ch := range list.Channels {
		if ch.ID == WebhookChannel && ch.Type == "webhook" {
			return nil
		}
	}
	return ErrNoChannel
}

// Submit returns the job id. The same idempotency key with the same photo and categories returns
// the first job again.
func (c *Client) Submit(ctx context.Context, idempotencyKey string, photo Photo, categories []Category) (string, error) {
	var form bytes.Buffer
	w := multipart.NewWriter(&form)

	file, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {multipart.FileContentDisposition("files", photo.Name)},
		"Content-Type":        {photo.ContentType},
	})
	if err != nil {
		return "", err
	}
	if _, err := file.Write(photo.Data); err != nil {
		return "", err
	}

	if len(categories) > 0 {
		classify, err := w.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="classify"`},
			"Content-Type":        {"application/json"},
		})
		if err != nil {
			return "", err
		}
		if err := json.NewEncoder(classify).Encode(map[string]any{
			"taxonomy": map[string]any{"type": "custom", "categories": categories},
		}); err != nil {
			return "", err
		}
	}
	if err := w.WriteField("channels", `[{"id":"`+WebhookChannel+`"}]`); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}

	resp, body, err := c.do(ctx, http.MethodPost, "/v1/extract", &form, map[string]string{
		"Content-Type":    w.FormDataContentType(),
		"Idempotency-Key": idempotencyKey,
	})
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusAccepted {
		return "", newError(resp, body)
	}

	var job struct {
		ID string `json:"job_id"`
	}
	if err := json.Unmarshal(body, &job); err != nil {
		return "", fmt.Errorf("invoicr returned an invalid job: %w", err)
	}
	if job.ID == "" {
		return "", errors.New("invoicr returned no job id")
	}
	return job.ID, nil
}

// Result returns ErrNotFinished while the job runs.
func (c *Client) Result(ctx context.Context, jobID string) (*Result, json.RawMessage, error) {
	resp, body, err := c.do(ctx, http.MethodGet, "/v1/jobs/"+url.PathEscape(jobID)+"/result", nil, nil)
	if err != nil {
		return nil, nil, err
	}
	switch resp.StatusCode {
	case http.StatusAccepted:
		return nil, nil, ErrNotFinished
	case http.StatusOK:
	default:
		return nil, nil, newError(resp, body)
	}

	var result Result
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, nil, fmt.Errorf("invoicr returned an invalid result: %w", err)
	}
	return &result, body, nil
}

// Delete also succeeds if the job is already gone.
func (c *Client) Delete(ctx context.Context, jobID string) error {
	resp, body, err := c.do(ctx, http.MethodDelete, "/v1/jobs/"+url.PathEscape(jobID), nil, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return newError(resp, body)
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, headers map[string]string) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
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
	return &Error{
		Status:     resp.StatusCode,
		Code:       parsed.Error.Code,
		Message:    parsed.Error.Message,
		RetryAfter: retryAfter(resp),
	}
}

func retryAfter(resp *http.Response) time.Duration {
	seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || seconds < 1 {
		return defaultRetryAfter
	}
	return time.Duration(seconds) * time.Second
}
