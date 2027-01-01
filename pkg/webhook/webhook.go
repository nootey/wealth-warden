// Package webhook reads webhooks that are signed as in https://www.standardwebhooks.com.
package webhook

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
	MaxBytes = 5 << 20

	tolerance = 5 * time.Minute
)

type message struct {
	JobID string `json:"job_id"`
}

var ErrBadSignature = errors.New("the webhook signature is not valid")

func ParseSecret(value string) ([]byte, error) {
	secret, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "whsec_"))
	if err != nil || len(secret) < 24 || len(secret) > 64 {
		return nil, errors.New("the webhook secret must be whsec_ and 24 to 64 bytes in base64")
	}
	return secret, nil
}

// ReadJobID checks the signature and returns the job that the webhook is about.
func ReadJobID(secret string, header http.Header, body []byte) (string, error) {
	key, err := ParseSecret(secret)
	if err != nil {
		return "", err
	}
	timestamp := header.Get("Webhook-Timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)).Abs() > tolerance {
		return "", fmt.Errorf("%w: the timestamp is missing or too far from the time of this server", ErrBadSignature)
	}

	h := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(h, "%s.%s.", header.Get("Webhook-Id"), timestamp)
	_, _ = h.Write(body)
	if !signedWith(header.Get("Webhook-Signature"), h.Sum(nil)) {
		return "", ErrBadSignature
	}

	// The signature does not cover other headers, so only the id in the body is safe.
	var m message
	if err := json.Unmarshal(body, &m); err != nil {
		return "", fmt.Errorf("the webhook body is not valid: %w", err)
	}
	if m.JobID == "" {
		return "", errors.New("the webhook has no job id")
	}
	return m.JobID, nil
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
