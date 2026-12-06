package invoicing

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// GetInvoiceSettings godoc
// @Summary      Get invoice settings (code links of products, customers, suppliers and postings)
// @Tags         invoicing
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope{data=Settings}
// @Router       /api/v1/organizations/{orgID}/invoice-settings [get]
func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.GetSettings(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"invoice settings retrieved",
		"تنظیمات فاکتور دریافت شد",
	)
}

// UpdateInvoiceSettings godoc
// @Summary      Replace invoice settings
// @Tags         invoicing
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string    true  "Organization ID"
// @Param        body   body      Settings  true  "Settings"
// @Success      200    {object}  httpx.Envelope{data=Settings}
// @Router       /api/v1/organizations/{orgID}/invoice-settings [put]
func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in Settings
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.UpdateSettings(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"invoice settings saved",
		"تنظیمات فاکتور ذخیره شد",
	)
}

// CreateInvoice godoc
// @Summary      Create a sale or purchase invoice and post its journal entry
// @Tags         invoicing
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string       true  "Organization ID"
// @Param        body   body      UpsertInput  true  "Invoice"
// @Success      201    {object}  httpx.Envelope{data=Invoice}
// @Router       /api/v1/organizations/{orgID}/invoices [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UpsertInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Create(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"invoice created",
		"فاکتور ثبت شد",
	)
}

// ListInvoices godoc
// @Summary      List invoices of a kind in a fiscal year
// @Tags         invoicing
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Param        kind            query  string  true  "sale or purchase"
// @Success      200  {object}  httpx.Envelope{data=[]Invoice}
// @Router       /api/v1/organizations/{orgID}/invoices [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	out, err := h.service.List(r.Context(), uid, chi.URLParam(r, "orgID"), q.Get("fiscal_year_id"), Kind(q.Get("kind")))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"invoices listed",
		"فهرست فاکتورها دریافت شد",
	)
}

// GetInvoice godoc
// @Summary      Get invoice
// @Tags         invoicing
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Invoice ID"
// @Success      200  {object}  httpx.Envelope{data=Invoice}
// @Router       /api/v1/invoices/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.Get(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"invoice retrieved",
		"فاکتور دریافت شد",
	)
}

// UpdateInvoice godoc
// @Summary      Update invoice and rewrite its journal entry
// @Tags         invoicing
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string       true  "Invoice ID"
// @Param        body  body      UpsertInput  true  "Invoice (kind is kept)"
// @Success      200   {object}  httpx.Envelope{data=Invoice}
// @Router       /api/v1/invoices/{id} [put]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UpsertInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Update(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"invoice updated",
		"فاکتور به‌روزرسانی شد",
	)
}

// DeleteInvoice godoc
// @Summary      Delete invoice and its journal entry
// @Tags         invoicing
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Invoice ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/invoices/{id} [delete]
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.service.Delete(r.Context(), uid, chi.URLParam(r, "id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil,
		"invoice deleted",
		"فاکتور و سند حسابداری آن حذف شد",
	)
}

// InventoryStock godoc
// @Summary      Stock summary per product (opening, in, out, balance under the costing method)
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path   string  true   "Organization ID"
// @Param        from   query  string  false  "From date (YYYY-MM-DD)"
// @Param        to     query  string  false  "To date (YYYY-MM-DD)"
// @Success      200  {object}  httpx.Envelope{data=[]StockRow}
// @Router       /api/v1/organizations/{orgID}/inventory/stock [get]
func (h *Handler) stock(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	out, err := h.service.Stock(r.Context(), uid, chi.URLParam(r, "orgID"), q.Get("from"), q.Get("to"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"stock summary",
		"موجودی کالاها دریافت شد",
	)
}

// InventoryKardex godoc
// @Summary      Kardex of one product
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        orgID       path   string  true   "Organization ID"
// @Param        product_id  query  string  true   "Product ID"
// @Param        from        query  string  false  "From date (YYYY-MM-DD)"
// @Param        to          query  string  false  "To date (YYYY-MM-DD)"
// @Success      200  {object}  httpx.Envelope{data=Kardex}
// @Router       /api/v1/organizations/{orgID}/inventory/kardex [get]
func (h *Handler) kardex(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	out, err := h.service.Kardex(r.Context(), uid, chi.URLParam(r, "orgID"), q.Get("product_id"), q.Get("from"), q.Get("to"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"kardex",
		"کاردکس کالا دریافت شد",
	)
}

// ListProducts godoc
// @Summary      List warehouse products
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope{data=[]Product}
// @Router       /api/v1/organizations/{orgID}/products [get]
func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListProducts(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"products listed",
		"فهرست کالاها دریافت شد",
	)
}

// CreateProduct godoc
// @Summary      Define a product (code, unit and its link to the chart of accounts)
// @Tags         inventory
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string        true  "Organization ID"
// @Param        body   body      ProductInput  true  "Product"
// @Success      201    {object}  httpx.Envelope{data=Product}
// @Router       /api/v1/organizations/{orgID}/products [post]
func (h *Handler) createProduct(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in ProductInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.CreateProduct(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"product created",
		"کالا تعریف شد",
	)
}

// UpdateProduct godoc
// @Summary      Update a product
// @Tags         inventory
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string        true  "Product ID"
// @Param        body  body      ProductInput  true  "Product"
// @Success      200   {object}  httpx.Envelope{data=Product}
// @Router       /api/v1/products/{id} [put]
func (h *Handler) updateProduct(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in ProductInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.UpdateProduct(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"product updated",
		"کالا به‌روزرسانی شد",
	)
}

// DeleteProduct godoc
// @Summary      Delete a product that has no invoice lines
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Product ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/products/{id} [delete]
func (h *Handler) deleteProduct(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteProduct(r.Context(), uid, chi.URLParam(r, "id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil,
		"product deleted",
		"کالا حذف شد",
	)
}

// ListUnits godoc
// @Summary      List units of measure (default units are added on first use)
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope{data=[]Unit}
// @Router       /api/v1/organizations/{orgID}/units [get]
func (h *Handler) listUnits(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListUnits(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"units listed",
		"فهرست واحدها دریافت شد",
	)
}

// CreateUnit godoc
// @Summary      Define a unit of measure
// @Tags         inventory
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string     true  "Organization ID"
// @Param        body   body      UnitInput  true  "Unit"
// @Success      201    {object}  httpx.Envelope{data=Unit}
// @Router       /api/v1/organizations/{orgID}/units [post]
func (h *Handler) createUnit(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UnitInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.CreateUnit(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"unit created",
		"واحد تعریف شد",
	)
}

// RenameUnit godoc
// @Summary      Rename a unit of measure
// @Tags         inventory
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string     true  "Unit ID"
// @Param        body  body      UnitInput  true  "Unit"
// @Success      200   {object}  httpx.Envelope{data=Unit}
// @Router       /api/v1/units/{id} [put]
func (h *Handler) renameUnit(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UnitInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.RenameUnit(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"unit renamed",
		"نام واحد تغییر کرد",
	)
}

// DeleteUnit godoc
// @Summary      Delete a unit no product uses
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Unit ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/units/{id} [delete]
func (h *Handler) deleteUnit(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteUnit(r.Context(), uid, chi.URLParam(r, "id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil,
		"unit deleted",
		"واحد حذف شد",
	)
}

// ListConversions godoc
// @Summary      List stock conversions of a fiscal year
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope{data=[]Conversion}
// @Router       /api/v1/organizations/{orgID}/stock-conversions [get]
func (h *Handler) listConversions(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListConversions(r.Context(), uid, chi.URLParam(r, "orgID"), r.URL.Query().Get("fiscal_year_id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"stock conversions listed",
		"فهرست اسناد تبدیل دریافت شد",
	)
}

// CreateConversion godoc
// @Summary      Convert products into other products (moves their cost) and post the journal entry
// @Tags         inventory
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string           true  "Organization ID"
// @Param        body   body      ConversionInput  true  "Conversion"
// @Success      201    {object}  httpx.Envelope{data=Conversion}
// @Router       /api/v1/organizations/{orgID}/stock-conversions [post]
func (h *Handler) createConversion(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in ConversionInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.CreateConversion(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"stock conversion created",
		"سند تبدیل ثبت شد",
	)
}

// GetConversion godoc
// @Summary      Get a stock conversion
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Conversion ID"
// @Success      200  {object}  httpx.Envelope{data=Conversion}
// @Router       /api/v1/stock-conversions/{id} [get]
func (h *Handler) getConversion(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.GetConversion(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"stock conversion retrieved",
		"سند تبدیل دریافت شد",
	)
}

// UpdateConversion godoc
// @Summary      Update a stock conversion and rewrite its journal entry
// @Tags         inventory
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string           true  "Conversion ID"
// @Param        body  body      ConversionInput  true  "Conversion"
// @Success      200   {object}  httpx.Envelope{data=Conversion}
// @Router       /api/v1/stock-conversions/{id} [put]
func (h *Handler) updateConversion(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in ConversionInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.UpdateConversion(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"stock conversion updated",
		"سند تبدیل به‌روزرسانی شد",
	)
}

// DeleteConversion godoc
// @Summary      Delete a stock conversion and its journal entry
// @Tags         inventory
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Conversion ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/stock-conversions/{id} [delete]
func (h *Handler) deleteConversion(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteConversion(r.Context(), uid, chi.URLParam(r, "id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil,
		"stock conversion deleted",
		"سند تبدیل و سند حسابداری آن حذف شد",
	)
}
