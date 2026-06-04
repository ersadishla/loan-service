package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"amartha/loan-service/internal/agreement"
	"amartha/loan-service/internal/entity"
	"amartha/loan-service/internal/notifier"
	"amartha/loan-service/internal/repository/inmemory"
	"amartha/loan-service/internal/usecase"
)

func newTestServer() http.Handler {
	svc := usecase.NewLoanService(inmemory.New(), agreement.New(""), notifier.New())
	return NewHandler(svc, DefaultMaxBodyBytes)
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// doRaw sends a request with an explicit Content-Type (or none when ct == "").
func doRaw(t *testing.T, h http.Handler, method, path, ct, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func decodeLoan(t *testing.T, w *httptest.ResponseRecorder) loanResponse {
	t.Helper()
	var resp loanResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (body: %s)", err, w.Body)
	}
	return resp
}

const validLoan = `{"id":"L-1","borrower_id":"B-1","principal":5000000,"rate":"0.10","roi":"0.05"}`
const validApproval = `{"validator_employee_id":"EMP-1","proof_picture_url":"https://x/p.jpg","date":"2026-01-15T00:00:00Z"}`

func createLoan(t *testing.T, h http.Handler) {
	t.Helper()
	if w := do(t, h, "POST", "/v1/loans", validLoan); w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body: %s)", w.Code, w.Body)
	}
}

func approve(t *testing.T, h http.Handler) {
	t.Helper()
	if w := do(t, h, "POST", "/v1/loans/L-1/approval", validApproval); w.Code != http.StatusOK {
		t.Fatalf("approve status = %d, want 200 (body: %s)", w.Code, w.Body)
	}
}

func TestCreateReturnsResourceWithLocation(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/v1/loans", validLoan)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/v1/loans/L-1" {
		t.Fatalf("Location = %q", loc)
	}
	if resp := decodeLoan(t, w); resp.Status != string(entity.StatusProposed) {
		t.Fatalf("status = %q, want proposed", resp.Status)
	}
}

func TestCreateInvalidReturns400(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/v1/loans", `{"id":"L-1","borrower_id":"B","principal":-1,"rate":"0.1","roi":"0.05"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestDuplicateReturns409(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	if w := do(t, h, "POST", "/v1/loans", validLoan); w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", w.Code)
	}
}

func TestApproveTransition(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	approve(t, h)
	w := do(t, h, "GET", "/v1/loans/L-1", "")
	if resp := decodeLoan(t, w); resp.Status != string(entity.StatusApproved) {
		t.Fatalf("status = %q, want approved", resp.Status)
	}
}

func TestApproveIncompleteReturns400(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	w := do(t, h, "POST", "/v1/loans/L-1/approval", `{"validator_employee_id":"E"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestInvestBeforeApproveReturns409(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	w := do(t, h, "POST", "/v1/loans/L-1/investments", `{"investor_id":"I-1","amount":1000000}`)
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (invalid transition)", w.Code)
	}
}

func TestFullyInvestedSetsAgreementLink(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	approve(t, h)
	w := do(t, h, "POST", "/v1/loans/L-1/investments", `{"investor_id":"I-1","amount":5000000}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body)
	}
	resp := decodeLoan(t, w)
	if resp.Status != string(entity.StatusInvested) {
		t.Fatalf("status = %q, want invested", resp.Status)
	}
	if resp.AgreementLink == "" {
		t.Fatal("agreement_link empty after fully invested")
	}
}

func TestInvestExceedsPrincipalReturns422(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	approve(t, h)
	w := do(t, h, "POST", "/v1/loans/L-1/investments", `{"investor_id":"I-1","amount":6000000}`)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", w.Code)
	}
}

func TestDisburseFlow(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	approve(t, h)
	do(t, h, "POST", "/v1/loans/L-1/investments", `{"investor_id":"I-1","amount":5000000}`)
	w := do(t, h, "POST", "/v1/loans/L-1/disbursement",
		`{"signed_agreement_url":"https://x/s.pdf","field_officer_employee_id":"OFF-1","date":"2026-01-20T00:00:00Z"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body)
	}
	if resp := decodeLoan(t, w); resp.Status != string(entity.StatusDisbursed) {
		t.Fatalf("status = %q, want disbursed", resp.Status)
	}
}

func TestDisburseBeforeInvestedReturns409(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	approve(t, h)
	w := do(t, h, "POST", "/v1/loans/L-1/disbursement",
		`{"signed_agreement_url":"https://x/s.pdf","field_officer_employee_id":"OFF-1","date":"2026-01-20T00:00:00Z"}`)
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", w.Code)
	}
}

func TestUnknownLoanReturns404(t *testing.T) {
	h := newTestServer()
	if w := do(t, h, "GET", "/v1/loans/missing", ""); w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestBadJSONReturns400(t *testing.T) {
	h := newTestServer()
	if w := do(t, h, "POST", "/v1/loans", `{nope`); w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestMissingContentTypeReturns415(t *testing.T) {
	h := newTestServer()
	w := doRaw(t, h, "POST", "/v1/loans", "", validLoan)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("no content-type: status = %d, want 415", w.Code)
	}
	w = doRaw(t, h, "POST", "/v1/loans", "text/plain", validLoan)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: status = %d, want 415", w.Code)
	}
}

func TestTrailingDataReturns400(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/v1/loans", validLoan+`{"id":"L-2"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (trailing data must be rejected)", w.Code)
	}
}

func TestInvalidIdReturns400(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/v1/loans",
		`{"id":"L/1","borrower_id":"B-1","principal":5000000,"rate":"0.10","roi":"0.05"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (id with '/' must be rejected)", w.Code)
	}
}

func TestFractionalInvestmentReturns400(t *testing.T) {
	h := newTestServer()
	createLoan(t, h)
	approve(t, h)
	w := do(t, h, "POST", "/v1/loans/L-1/investments", `{"investor_id":"I-1","amount":1000000.5}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (fractional rupiah rejected)", w.Code)
	}
}

func TestHealthCheck(t *testing.T) {
	h := newTestServer()
	if w := do(t, h, "GET", "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestWrongMethodReturns405(t *testing.T) {
	h := newTestServer()
	if w := do(t, h, "DELETE", "/v1/loans/L-1/approval", ""); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", w.Code)
	}
}
