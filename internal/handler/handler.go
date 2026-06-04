// Package handler exposes the loan service over HTTP (JSON), mapping requests to
// LoanService calls and results/errors to responses.
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"amartha/loan-service/internal/entity"
	"amartha/loan-service/internal/usecase"
)

// DefaultMaxBodyBytes caps request bodies when no explicit limit is configured.
const DefaultMaxBodyBytes = 1 << 20 // 1 MiB

// Handler serves the loan lifecycle REST API over a *usecase.LoanService.
type Handler struct {
	loans        *usecase.LoanService
	maxBodyBytes int64
}

// NewHandler builds the routed HTTP handler. Routes are versioned under /v1.
func NewHandler(loans *usecase.LoanService, maxBodyBytes int64) http.Handler {
	if maxBodyBytes <= 0 {
		maxBodyBytes = DefaultMaxBodyBytes
	}
	h := &Handler{loans: loans, maxBodyBytes: maxBodyBytes}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("POST /v1/loans", h.createLoan)
	mux.HandleFunc("GET /v1/loans/{id}", h.getLoan)
	mux.HandleFunc("POST /v1/loans/{id}/approval", h.approve)
	mux.HandleFunc("POST /v1/loans/{id}/investments", h.addInvestment)
	mux.HandleFunc("POST /v1/loans/{id}/disbursement", h.disburse)
	return mux
}

// --- DTOs (the JSON boundary) ---

type createLoanRequest struct {
	ID         string          `json:"id"`
	BorrowerID string          `json:"borrower_id"`
	Principal  decimal.Decimal `json:"principal"`
	Rate       decimal.Decimal `json:"rate"`
	ROI        decimal.Decimal `json:"roi"`
}

type approvalRequest struct {
	ValidatorEmployeeID string    `json:"validator_employee_id"`
	ProofPictureURL     string    `json:"proof_picture_url"`
	Date                time.Time `json:"date"`
}

type investmentRequest struct {
	InvestorID string          `json:"investor_id"`
	Amount     decimal.Decimal `json:"amount"`
}

type disbursementRequest struct {
	SignedAgreementURL     string    `json:"signed_agreement_url"`
	FieldOfficerEmployeeID string    `json:"field_officer_employee_id"`
	Date                   time.Time `json:"date"`
}

type investmentView struct {
	InvestorID string          `json:"investor_id"`
	Amount     decimal.Decimal `json:"amount"`
}

// loanResponse is the canonical JSON representation of a loan resource.
type loanResponse struct {
	LoanID        string           `json:"loan_id"`
	BorrowerID    string           `json:"borrower_id"`
	Principal     decimal.Decimal  `json:"principal"`
	Rate          decimal.Decimal  `json:"rate"`
	ROI           decimal.Decimal  `json:"roi"`
	Status        string           `json:"status"`
	TotalInvested decimal.Decimal  `json:"total_invested"`
	Investments   []investmentView `json:"investments"`
	AgreementLink string           `json:"agreement_link,omitempty"`
}

func toLoanResponse(v usecase.LoanView) loanResponse {
	invs := make([]investmentView, len(v.Investments))
	for i, inv := range v.Investments {
		invs[i] = investmentView{InvestorID: inv.InvestorID, Amount: inv.Amount.Decimal()}
	}
	return loanResponse{
		LoanID:        string(v.ID),
		BorrowerID:    v.BorrowerID,
		Principal:     v.Principal.Decimal(),
		Rate:          v.Rate,
		ROI:           v.ROI,
		Status:        string(v.Status),
		TotalInvested: v.TotalInvested.Decimal(),
		Investments:   invs,
		AgreementLink: v.AgreementLink,
	}
}

// --- handlers ---

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) createLoan(w http.ResponseWriter, r *http.Request) {
	var req createLoanRequest
	if !h.bind(w, r, &req) {
		return
	}
	id := entity.LoanID(req.ID)
	if err := h.loans.CreateLoan(r.Context(), id, req.BorrowerID, entity.NewMoney(req.Principal), req.Rate, req.ROI); err != nil {
		writeServiceError(w, err)
		return
	}
	// load before setting headers so a load error still yields a clean response
	view, err := h.loans.GetLoan(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/v1/loans/"+url.PathEscape(req.ID))
	writeJSON(w, http.StatusCreated, toLoanResponse(view))
}

func (h *Handler) getLoan(w http.ResponseWriter, r *http.Request) {
	h.respondWithLoan(w, r, entity.LoanID(r.PathValue("id")), http.StatusOK)
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	id := entity.LoanID(r.PathValue("id"))
	var req approvalRequest
	if !h.bind(w, r, &req) {
		return
	}
	approval := entity.Approval{
		ValidatorEmployeeID: req.ValidatorEmployeeID,
		ProofPictureURL:     req.ProofPictureURL,
		Date:                req.Date,
	}
	if err := h.loans.Approve(r.Context(), id, approval); err != nil {
		writeServiceError(w, err)
		return
	}
	h.respondWithLoan(w, r, id, http.StatusOK)
}

func (h *Handler) addInvestment(w http.ResponseWriter, r *http.Request) {
	id := entity.LoanID(r.PathValue("id"))
	var req investmentRequest
	if !h.bind(w, r, &req) {
		return
	}
	inv := entity.Investment{InvestorID: req.InvestorID, Amount: entity.NewMoney(req.Amount)}
	if err := h.loans.AddInvestment(r.Context(), id, inv); err != nil {
		writeServiceError(w, err)
		return
	}
	h.respondWithLoan(w, r, id, http.StatusOK)
}

func (h *Handler) disburse(w http.ResponseWriter, r *http.Request) {
	id := entity.LoanID(r.PathValue("id"))
	var req disbursementRequest
	if !h.bind(w, r, &req) {
		return
	}
	d := entity.Disbursement{
		SignedAgreementURL:     req.SignedAgreementURL,
		FieldOfficerEmployeeID: req.FieldOfficerEmployeeID,
		Date:                   req.Date,
	}
	if err := h.loans.Disburse(r.Context(), id, d); err != nil {
		writeServiceError(w, err)
		return
	}
	h.respondWithLoan(w, r, id, http.StatusOK)
}

// respondWithLoan loads the loan view and writes it with the given status.
func (h *Handler) respondWithLoan(w http.ResponseWriter, r *http.Request, id entity.LoanID, status int) {
	view, err := h.loans.GetLoan(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, status, toLoanResponse(view))
}

// --- helpers ---

// bind checks Content-Type, applies the body-size limit, and decodes one JSON
// object into dst. On failure it writes the error response and returns false.
func (h *Handler) bind(w http.ResponseWriter, r *http.Request, dst any) bool {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid JSON request body")
		}
		return false
	}
	// reject trailing data after the object
	if dec.More() {
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON object")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// writeServiceError maps domain/service errors to status codes. 5xx errors are
// logged and not leaked to the client.
func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, entity.ErrLoanNotFound):
		writeError(w, http.StatusNotFound, "loan not found")
	case errors.Is(err, entity.ErrLoanExists):
		writeError(w, http.StatusConflict, "loan already exists")
	case errors.Is(err, entity.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "invalid loan state transition")
	case errors.Is(err, entity.ErrInvestmentExceedsPrincipal):
		writeError(w, http.StatusUnprocessableEntity, "total investment exceeds principal")
	case errors.Is(err, entity.ErrInvalidLoan),
		errors.Is(err, entity.ErrIncompleteApproval),
		errors.Is(err, entity.ErrIncompleteDisbursement),
		errors.Is(err, entity.ErrInvalidInvestment):
		writeError(w, http.StatusBadRequest, cleanMessage(err))
	default:
		slog.Error("unhandled service error", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

// cleanMessage drops the internal "pkg: " prefix from an error message.
func cleanMessage(err error) string {
	if _, after, found := strings.Cut(err.Error(), ": "); found {
		return after
	}
	return err.Error()
}
