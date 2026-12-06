package reports

import (
	"net/http"

	"github.com/avent_erp/internal/modules/ledger"
	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

func requireFiscalYear(w http.ResponseWriter, r *http.Request) (string, bool) {
	fyID := r.URL.Query().Get("fiscal_year_id")
	if fyID == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "MISSING_FISCAL_YEAR",
			"fiscal_year_id is required",
			"شناسه سال مالی الزامی است",
		)
		return "", false
	}
	return fyID, true
}

// JournalBook godoc
// @Summary      Journal book (دفتر روزنامه)
// @Description  Posted journal entries with lines for a fiscal year
// @Tags         reports
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/reports/journal-book [get]
func (h *Handler) journalBook(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID, ok := requireFiscalYear(w, r)
	if !ok {
		return
	}
	out, err := h.service.JournalBook(r.Context(), uid, chi.URLParam(r, "orgID"), fyID)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"journal book retrieved",
		"دفتر روزنامه دریافت شد",
	)
}

// GeneralLedger godoc
// @Summary      General ledger (دفتر کل)
// @Description  Opening/period/closing per postable account
// @Tags         reports
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/reports/general-ledger [get]
func (h *Handler) generalLedger(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID, ok := requireFiscalYear(w, r)
	if !ok {
		return
	}
	out, err := h.service.GeneralLedger(r.Context(), uid, chi.URLParam(r, "orgID"), fyID)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"general ledger retrieved",
		"دفتر کل دریافت شد",
	)
}

// TrialBalance godoc
// @Summary      Trial balance (تراز آزمایشی)
// @Description  Debit/credit columns with balanced totals
// @Tags         reports
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Param        from_date       query  string  false "Range start YYYY-MM-DD (default: fiscal year start)"
// @Param        to_date         query  string  false "Range end YYYY-MM-DD (default: fiscal year end)"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/reports/trial-balance [get]
func (h *Handler) trialBalance(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID, ok := requireFiscalYear(w, r)
	if !ok {
		return
	}
	out, err := h.service.TrialBalance(r.Context(), uid, chi.URLParam(r, "orgID"), fyID, ledger.RangeFromQuery(r))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"trial balance retrieved",
		"تراز آزمایشی دریافت شد",
	)
}

// IncomeStatement godoc
// @Summary      Income statement (سود و زیان)
// @Description  Period revenue − expense = net income
// @Tags         reports
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/reports/income-statement [get]
func (h *Handler) incomeStatement(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID, ok := requireFiscalYear(w, r)
	if !ok {
		return
	}
	out, err := h.service.IncomeStatement(r.Context(), uid, chi.URLParam(r, "orgID"), fyID)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"income statement retrieved",
		"سود و زیان دریافت شد",
	)
}

// BalanceSheet godoc
// @Summary      Balance sheet (ترازنامه)
// @Description  Assets = Liabilities + Equity + Net Income
// @Tags         reports
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/reports/balance-sheet [get]
func (h *Handler) balanceSheet(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID, ok := requireFiscalYear(w, r)
	if !ok {
		return
	}
	out, err := h.service.BalanceSheet(r.Context(), uid, chi.URLParam(r, "orgID"), fyID)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"balance sheet retrieved",
		"ترازنامه دریافت شد",
	)
}
