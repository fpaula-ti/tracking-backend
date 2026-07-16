package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/application"
	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

type Handler struct {
	createUC *application.CreateOccurrenceUseCase
	updateUC *application.UpdateOccurrenceUseCase
	statusUC *application.ChangeStatusUseCase
	readUC   *application.ReadOccurrenceUseCase
	evidUC   *application.EvidenceUseCase
	closeUC  *application.CloseOccurrenceUseCase
	perm     middleware.PermissionCache
}

func New(
	createUC *application.CreateOccurrenceUseCase,
	updateUC *application.UpdateOccurrenceUseCase,
	statusUC *application.ChangeStatusUseCase,
	readUC *application.ReadOccurrenceUseCase,
	evidUC *application.EvidenceUseCase,
	closeUC *application.CloseOccurrenceUseCase,
	perm middleware.PermissionCache,
) *Handler {
	return &Handler{createUC: createUC, updateUC: updateUC, statusUC: statusUC, readUC: readUC, evidUC: evidUC, closeUC: closeUC, perm: perm}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	pRead := middleware.RequirePermission("occurrence.read", h.perm)
	pManage := middleware.RequirePermission("occurrence.manage", h.perm)
	r.With(pRead).Get("/", h.list)
	r.With(pManage).Post("/", h.create)
	r.With(pRead).Get("/{id}", h.get)
	r.With(pManage).Put("/{id}", h.update)
	r.With(pManage).Post("/{id}/status", h.changeStatus)
	r.With(pRead).Get("/{id}/evidences", h.listEvidences)
	r.With(pManage).Post("/{id}/evidences", h.addEvidence)
	r.With(pManage).Post("/{id}/close", h.close)
	return r
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.createUC.Execute(r.Context(), application.CreateOccurrenceInput{
		TenantID:    tenantID,
		UserID:      userID,
		Title:       req.Title,
		Description: req.Description,
		Severity:    domain.Severity(req.Severity),
		Category:    req.Category,
		VehicleID:   req.VehicleID,
		DriverID:    req.DriverID,
		ReportedAt:  req.ReportedAt,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, toOccurrence(out))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)
	var status *domain.Status
	var severity *domain.Severity
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		st := domain.Status(s)
		status = &st
	}
	if s := strings.TrimSpace(r.URL.Query().Get("severity")); s != "" {
		sv := domain.Severity(s)
		severity = &sv
	}
	rows, total, err := h.readUC.List(r.Context(), tenantID, domain.ListFilter{
		Status:   status,
		Severity: severity,
		Query:    r.URL.Query().Get("q"),
		Page:     p.Page,
		PerPage:  p.PerPage,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	data := make([]any, 0, len(rows))
	for i := range rows {
		data = append(data, toOccurrence(&rows[i]))
	}
	apierror.JSON(w, http.StatusOK, pagination.NewResult(data, int(total), p))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	out, err := h.readUC.GetByID(r.Context(), tenantID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toOccurrence(out))
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	var req updateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.updateUC.Execute(r.Context(), application.UpdateOccurrenceInput{
		TenantID:    tenantID,
		UserID:      userID,
		ID:          id,
		Title:       req.Title,
		Description: req.Description,
		Severity:    domain.Severity(req.Severity),
		Category:    req.Category,
		VehicleID:   req.VehicleID,
		DriverID:    req.DriverID,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toOccurrence(out))
}

func (h *Handler) changeStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	var req changeStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.statusUC.Execute(r.Context(), application.ChangeStatusInput{
		TenantID: tenantID,
		UserID:   userID,
		ID:       id,
		Status:   domain.Status(req.Status),
		Reason:   req.Reason,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toOccurrence(out))
}

func (h *Handler) addEvidence(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	var req addEvidenceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.evidUC.Add(r.Context(), application.AddEvidenceInput{
		TenantID:     tenantID,
		UserID:       userID,
		OccurrenceID: id,
		Kind:         req.Kind,
		Title:        req.Title,
		Description:  req.Description,
		S3Key:        req.S3Key,
		URL:          req.URL,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, toEvidence(out))
}

func (h *Handler) listEvidences(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	rows, err := h.evidUC.List(r.Context(), tenantID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	data := make([]any, 0, len(rows))
	for i := range rows {
		data = append(data, toEvidence(&rows[i]))
	}
	apierror.JSONData(w, http.StatusOK, data)
}

func (h *Handler) close(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	var req closeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.closeUC.Execute(r.Context(), tenantID, userID, id, req.FinalReport)
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toOccurrence(out))
}

func (h *Handler) financialSummary(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid occurrence id", nil)
		return
	}
	out, err := h.readUC.FinancialSummary(r.Context(), tenantID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func toOccurrence(o *domain.Occurrence) map[string]any {
	m := map[string]any{
		"id":          o.ID.String(),
		"code":        o.Code,
		"title":       o.Title,
		"description": o.Description,
		"severity":    string(o.Severity),
		"category":    o.Category,
		"status":      string(o.Status),
		"reported_at": o.ReportedAt.UTC().Format(time.RFC3339Nano),
		"created_at":  o.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":  o.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if o.VehicleID != nil {
		m["vehicle_id"] = o.VehicleID.String()
	}
	if o.DriverID != nil {
		m["driver_id"] = o.DriverID.String()
	}
	if o.FinalReport != nil {
		m["final_report"] = *o.FinalReport
	}
	if o.ClosedAt != nil {
		m["closed_at"] = o.ClosedAt.UTC().Format(time.RFC3339Nano)
	}
	return m
}

func toEvidence(e *domain.OccurrenceEvidence) map[string]any {
	m := map[string]any{
		"id":            e.ID.String(),
		"occurrence_id": e.OccurrenceID.String(),
		"kind":          e.Kind,
		"title":         e.Title,
		"uploaded_by":   e.UploadedBy.String(),
		"created_at":    e.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if e.Description != nil {
		m["description"] = *e.Description
	}
	if e.S3Key != nil {
		m["s3_key"] = *e.S3Key
	}
	if e.URL != nil {
		m["url"] = *e.URL
	}
	return m
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrOccurrenceNotFound):
		apierror.NotFound(w, "occurrence not found")
	case errors.Is(err, domain.ErrInvalidOccurrenceLevel), errors.Is(err, domain.ErrInvalidOccurrenceStatus), errors.Is(err, domain.ErrInvalidTransition):
		apierror.UnprocessableEntity(w, err.Error())
	case errors.Is(err, domain.ErrOccurrenceClosed), errors.Is(err, domain.ErrOccurrenceNotOpen):
		apierror.UnprocessableEntity(w, err.Error())
	case errors.Is(err, domain.ErrFinalReportRequired):
		apierror.BadRequest(w, err.Error(), nil)
	default:
		apierror.Handle(w, err)
	}
}
