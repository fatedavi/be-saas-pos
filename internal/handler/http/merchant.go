package http_handler

import (
	"net/http"
	"strconv"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// CreateMerchant: POST /api/v1/platform/merchants
func (h *handler) CreateMerchant(w http.ResponseWriter, r *http.Request) {
	var req entity.CreateMerchantReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.usecase.CreateMerchant(r.Context(), claimsFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusCreated, codePlatformOK, "Merchant created", result)
}

// ListMerchants: GET /api/v1/platform/merchants
func (h *handler) ListMerchants(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := entity.ListMerchantsReq{
		Search: q.Get("search"), Status: q.Get("status"), Sort: q.Get("sort"),
	}
	var errs []util.FieldError
	intParam := func(name string, dst *int) {
		if v := q.Get(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				errs = append(errs, util.FieldError{Field: name, Message: "must be a number"})
				return
			}
			*dst = n
		}
	}
	intParam("page", &req.Page)
	intParam("perPage", &req.PerPage)
	if v := q.Get("planId"); v != "" {
		var n int
		intParam("planId", &n)
		req.PlanID = &n
	}
	if v := q.Get("isActive"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, util.FieldError{Field: "isActive", Message: "must be true or false"})
		} else {
			req.IsActive = &b
		}
	}
	if v := q.Get("includeInactive"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, util.FieldError{Field: "includeInactive", Message: "must be true or false"})
		}
		req.IncludeInactive = b
	}
	if len(errs) > 0 {
		writeError(w, &util.ValidationError{Errors: errs})
		return
	}
	page, err := h.usecase.ListMerchants(r.Context(), claimsFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codePlatformOK, "Merchants retrieved", page)
}

// GetMerchant: GET /api/v1/platform/merchants/{merchantId}
func (h *handler) GetMerchant(w http.ResponseWriter, r *http.Request) {
	m, err := h.usecase.GetMerchant(r.Context(), claimsFrom(r), r.PathValue("merchantId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codePlatformOK, "Merchant retrieved", m)
}

// UpdateMerchant: PUT /api/v1/platform/merchants/{merchantId}
func (h *handler) UpdateMerchant(w http.ResponseWriter, r *http.Request) {
	var req entity.UpdateMerchantReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	m, err := h.usecase.UpdateMerchant(r.Context(), claimsFrom(r), r.PathValue("merchantId"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codePlatformOK, "Merchant updated", m)
}

// DeactivateMerchant: DELETE /api/v1/platform/merchants/{merchantId} (soft: is_active = N)
func (h *handler) DeactivateMerchant(w http.ResponseWriter, r *http.Request) {
	if err := h.usecase.DeactivateMerchant(r.Context(), claimsFrom(r), r.PathValue("merchantId")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codePlatformOK, "Merchant deactivated", nil)
}

// ListMerchantStatuses: GET /api/v1/platform/merchant-statuses
func (h *handler) ListMerchantStatuses(w http.ResponseWriter, r *http.Request) {
	list, err := h.usecase.ListMerchantStatuses(r.Context(), claimsFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codePlatformOK, "Merchant statuses retrieved", list)
}

// GetMerchantInfo: GET /api/v1/merchant/info
// Tidak menerima merchantId dari client; merchant diambil dari token.
func (h *handler) GetMerchantInfo(w http.ResponseWriter, r *http.Request) {
	info, err := h.usecase.GetMerchantInfo(r.Context(), claimsFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codeMerchantOK, "Merchant info retrieved", info)
}
