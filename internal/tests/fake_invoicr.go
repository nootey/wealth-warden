package tests

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	FakeInvoicrKey    = "test-key"
	FakeWebhookSecret = "whsec_a2tra2tra2tra2tra2tra2tra2tra2tr" //nolint:gosec // only for tests
)

// FakeInvoicr follows the parts of the invoicr contract that the app depends on: a repeated
// idempotency key returns the first job, and is refused if the request changed.
type FakeInvoicr struct {
	*httptest.Server

	mu         sync.Mutex
	jobs       map[string]string // idempotency key -> request
	order      []string
	Submits    int
	Deleted    []string
	Categories []string
	Channels   string
	NoChannel  bool

	// Pending is how many result requests answer "not finished" first.
	Pending int
	Result  string
	// SubmitStatus and ResultStatus replace the normal answer if they are set.
	SubmitStatus int
	ResultStatus int
}

func NewFakeInvoicr() *FakeInvoicr {
	f := &FakeInvoicr{jobs: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/extract", f.extract)
	mux.HandleFunc("GET /v1/channels", func(w http.ResponseWriter, _ *http.Request) {
		if f.NoChannel {
			_, _ = w.Write([]byte(`{"channels":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"channels":[{"id":"ww","type":"webhook","default":false}]}`))
	})
	mux.HandleFunc("GET /v1/jobs/{id}/result", f.result)
	mux.HandleFunc("DELETE /v1/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.Deleted = append(f.Deleted, r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+FakeInvoicrKey {
			f.fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		mux.ServeHTTP(w, r)
	}))
	return f
}

func SignedWebhook(secret, jobID string, sent time.Time) (http.Header, []byte) {
	body := fmt.Appendf(nil, `{"job_id":%q,"status":"ok"}`, jobID)
	key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	h := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(h, "dlv-1.%d.%s", sent.Unix(), body)
	header := http.Header{}
	header.Set("Webhook-Id", "dlv-1")
	header.Set("Webhook-Timestamp", strconv.FormatInt(sent.Unix(), 10))
	header.Set("Webhook-Signature", "v1,"+base64.StdEncoding.EncodeToString(h.Sum(nil)))
	return header, body
}

func (f *FakeInvoicr) Jobs() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.order)
}

func (f *FakeInvoicr) fail(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":{"code":%q,"message":%q}}`, code, code)
}

func (f *FakeInvoicr) extract(w http.ResponseWriter, r *http.Request) {
	f.Submits++
	if f.SubmitStatus != 0 {
		f.fail(w, f.SubmitStatus, "refused")
		return
	}

	form, err := r.MultipartReader()
	if err != nil {
		f.fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var request bytes.Buffer
	for {
		part, err := form.NextPart()
		if err != nil {
			break
		}
		data, _ := io.ReadAll(part)
		_, _ = fmt.Fprintf(&request, "%s %s %s\n", part.FormName(), part.Header.Get("Content-Type"), data)
		if part.FormName() == "channels" {
			f.Channels = string(data)
		}
		if part.FormName() == "classify" {
			var classify struct {
				Taxonomy struct {
					Categories []struct{ ID, Path string }
				}
			}
			_ = json.Unmarshal(data, &classify)
			f.Categories = nil
			for _, c := range classify.Taxonomy.Categories {
				f.Categories = append(f.Categories, c.Path)
			}
		}
	}

	key := r.Header.Get("Idempotency-Key")
	if first, ok := f.jobs[key]; !ok {
		f.jobs[key] = request.String()
		f.order = append(f.order, key)
	} else if first != request.String() {
		f.fail(w, http.StatusConflict, "idempotency_conflict")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"job_id": "job-" + strings.Split(key, "-")[0]})
}

func (f *FakeInvoicr) result(w http.ResponseWriter, _ *http.Request) {
	switch {
	case f.ResultStatus != 0:
		f.fail(w, f.ResultStatus, "refused")
	case f.Pending > 0:
		f.Pending--
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"state":"running"}`))
	default:
		_, _ = w.Write([]byte(f.Result))
	}
}
