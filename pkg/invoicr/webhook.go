package invoicr

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// WebhookChannel is the id of the channel in invoicr's channels.yaml.
	WebhookChannel  = "ww"
	MaxWebhookBytes = maxResponseBytes

	webhookTolerance = 5 * time.Minute
)

type webhookMessage struct {
	JobID string `json:"job_id"`
}

var ErrBadSignature = errors.New("the webhook signature is not valid")

func ParseWebhookSecret(value string) ([]byte, error) {
	secret, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "whsec_"))
	if err != nil || len(secret) < 24 || len(secret) > 64 {
		return nil, errors.New("the webhook secret must be whsec_ and 24 to 64 bytes in base64")
	}
	return secret, nil
}

func ReadWebhook(secret string, header http.Header, body []byte) (string, error) {
	key, err := ParseWebhookSecret(secret)
	if err != nil {
		return "", err
	}
	timestamp := header.Get("Webhook-Timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)).Abs() > webhookTolerance {
		return "", fmt.Errorf("%w: the timestamp is missing or too far from the time of this server", ErrBadSignature)
	}

	h := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(h, "%s.%s.", header.Get("Webhook-Id"), timestamp)
	_, _ = h.Write(body)
	if !signedWith(header.Get("Webhook-Signature"), h.Sum(nil)) {
		return "", ErrBadSignature
	}

	// The signature does not cover the Invoicr-Job-Id header, so only the id in the body is safe.
	var message webhookMessage
	if err := json.Unmarshal(body, &message); err != nil {
		return "", fmt.Errorf("invoicr sent an invalid webhook: %w", err)
	}
	if message.JobID == "" {
		return "", errors.New("invoicr sent a webhook without a job id")
	}
	return message.JobID, nil
}

func signedWith(header string, want []byte) bool {
	for signature := range strings.FieldsSeq(header) {
		encoded, ok := strings.CutPrefix(signature, "v1,")
		if !ok {
			continue
		}
		if got, err := base64.StdEncoding.DecodeString(encoded); err == nil && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}
