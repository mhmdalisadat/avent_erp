package ledger

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// RangeFromQuery reads the optional from_date / to_date query parameters.
func RangeFromQuery(r *http.Request) DateRange {
	q := r.URL.Query()
	return DateRange{From: q.Get("from_date"), To: q.Get("to_date")}
}

// LedgerSummary godoc
// @Summary      Ledger summary for fiscal year
// @Description  Opening/period/closing balances per postable account (computed from journal)
// @Tags         ledger
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/ledger/summary [get]
func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID := r.URL.Query().Get("fiscal_year_id")
	if fyID == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "MISSING_FISCAL_YEAR",
			"fiscal_year_id is required",
			"شناسه سال مالی الزامی است",
		)
		return
	}
	out, err := h.service.Summary(r.Context(), uid, chi.URLParam(r, "orgID"), fyID)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"ledger summary retrieved",
		"خلاصه دفتر کل دریافت شد",
	)
}

// AccountLedger godoc
// @Summary      Account ledger (statement)
// @Description  Movements and running balance for one account in a fiscal year
// @Tags         ledger
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        accountID       path   string  true  "Account ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Param        tafzili_id      query  string  false "Only lines of this تفصیلی/شناور ID, or 'none' for lines without تفصیلی"
// @Param        from_date       query  string  false "Range start YYYY-MM-DD (default: fiscal year start)"
// @Param        to_date         query  string  false "Range end YYYY-MM-DD (default: fiscal year end)"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/ledger/accounts/{accountID} [get]
func (h *Handler) accountLedger(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID := r.URL.Query().Get("fiscal_year_id")
	if fyID == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "MISSING_FISCAL_YEAR",
			"fiscal_year_id is required",
			"شناسه سال مالی الزامی است",
		)
		return
	}
	out, err := h.service.AccountLedger(
		r.Context(),
		uid,
		chi.URLParam(r, "orgID"),
		chi.URLParam(r, "accountID"),
		fyID,
		r.URL.Query().Get("tafzili_id"),
		RangeFromQuery(r),
	)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"account ledger retrieved",
		"گردش حساب دریافت شد",
	)
}

// TafziliLedger godoc
// @Summary      Tafzili ledger (statement of a تفصیلی/شناور)
// @Description  Movements and running balance of one تفصیلی/شناور across every ledger it was posted on
// @Tags         ledger
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        tafziliID       path   string  true  "Tafzili ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Param        from_date       query  string  false "Range start YYYY-MM-DD (default: fiscal year start)"
// @Param        to_date         query  string  false "Range end YYYY-MM-DD (default: fiscal year end)"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/ledger/tafzili/{tafziliID} [get]
func (h *Handler) tafziliLedger(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID := r.URL.Query().Get("fiscal_year_id")
	if fyID == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "MISSING_FISCAL_YEAR",
			"fiscal_year_id is required",
			"شناسه سال مالی الزامی است",
		)
		return
	}
	out, err := h.service.TafziliLedger(
		r.Context(),
		uid,
		chi.URLParam(r, "orgID"),
		chi.URLParam(r, "tafziliID"),
		fyID,
		RangeFromQuery(r),
	)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"tafzili ledger retrieved",
		"گردش تفصیلی دریافت شد",
	)
}
