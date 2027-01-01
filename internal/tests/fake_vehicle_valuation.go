package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

const FakeVehicleValuationKey = "test-key"

// FakeVehicleValuation follows the parts of the car-price-estimator contract that the app depends on: a repeated
// idempotency key returns the first job, and is refused if the car changed.
type FakeVehicleValuation struct {
	*httptest.Server

	mu   sync.Mutex
	jobs map[string]string // idempotency key -> request
	Cars []map[string]any

	// Status, Price and Currency are the answer for every job.
	Status    string
	ErrorCode string
	Price     string
	Currency  string
	// NoCreate is a key without the create scope.
	NoCreate  bool
	NoChannel bool
	// SubmitStatus replaces the normal answer if it is set.
	SubmitStatus int
}

func NewFakeVehicleValuation() *FakeVehicleValuation {
	f := &FakeVehicleValuation{jobs: map[string]string{}, Status: "done", Price: "14250", Currency: "EUR"}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/valuations", f.submit)
	mux.HandleFunc("GET /api/v1/valuations", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items":[],"next_before":""}`))
	})
	mux.HandleFunc("GET /api/v1/jobs/{id}", f.job)
	mux.HandleFunc("GET /api/v1/valuations/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"fair_price":%s,"listing_price":15000,"currency":%q,"estimate":{"confidence":"high"}}`, f.Price, f.Currency)
	})
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/readyz" {
			channel := `"channel-ww":"running",`
			if f.NoChannel {
				channel = ""
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprintf(w, `{"status":"not_ready","services":{%s"http":"running"}}`, channel)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+FakeVehicleValuationKey {
			f.fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		mux.ServeHTTP(w, r)
	}))
	return f
}

func (f *FakeVehicleValuation) fail(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":{"code":%q,"message":%q}}`, code, code)
}

func (f *FakeVehicleValuation) submit(w http.ResponseWriter, r *http.Request) {
	if f.NoCreate {
		f.fail(w, http.StatusForbidden, "forbidden")
		return
	}
	body, _ := io.ReadAll(r.Body)
	var car map[string]any
	if err := json.Unmarshal(body, &car); err != nil || car["make"] == nil {
		f.fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if f.SubmitStatus != 0 {
		f.fail(w, f.SubmitStatus, "refused")
		return
	}

	key := r.Header.Get("Idempotency-Key")
	if first, ok := f.jobs[key]; !ok {
		f.jobs[key] = string(body)
		f.Cars = append(f.Cars, car)
	} else if first != string(body) {
		f.fail(w, http.StatusConflict, "idempotency_conflict")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"id": "job-" + strings.Split(key, "-")[0], "status": "queued"})
}

func (f *FakeVehicleValuation) job(w http.ResponseWriter, r *http.Request) {
	job := map[string]any{"id": r.PathValue("id"), "status": f.Status, "valuation_id": "", "error": nil}
	switch f.Status {
	case "done":
		job["valuation_id"] = "valuation-1"
	case "failed":
		job["error"] = map[string]string{"code": f.ErrorCode, "message": "No comparable cars were found."}
	}
	_ = json.NewEncoder(w).Encode(job)
}
