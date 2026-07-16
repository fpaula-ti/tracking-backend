// Package handler exposes module 20 HTTP routes (audit read + export).
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	auditapp "github.com/FlavioVilaca/tracking/internal/audit/application"
	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

const auditLogType = "audit_log"
const auditExportType = "audit_log_export"
const auditExportJobType = "audit_log_export_job"

// Handler wires audit HTTP API.
type Handler struct {
	listUC   *auditapp.ListAuditLogsUseCase
	getUC    *auditapp.GetAuditLogUseCase
	exportUC *auditapp.RequestAuditExportUseCase
}

func New(
	listUC *auditapp.ListAuditLogsUseCase,
	getUC *auditapp.GetAuditLogUseCase,
	exportUC *auditapp.RequestAuditExportUseCase,
) *Handler {
	return &Handler{listUC: listUC, getUC: getUC, exportUC: exportUC}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.listUC == nil {
		apierror.InternalServerError(w)
		return
	}
	role := middleware.UserRoleFromContext(r.Context())
	f := auditdomain.ListFilter{}
	if strings.HasPrefix(role, "platform_") {
		if v := r.URL.Query().Get("tenant_id"); v != "" {
			tid, err := uuid.Parse(v)
			if err != nil {
				apierror.BadRequest(w, "invalid tenant_id", nil)
				return
			}
			f.FilterTenantID = &tid
		}
	} else {
		tid, ok := middleware.TenantIDFromContextOK(r.Context())
		if !ok {
			apierror.Forbidden(w, "tenant scope required")
			return
		}
		f.ScopeTenantID = &tid
	}
	if v := r.URL.Query().Get("entity_type"); v != "" {
		f.EntityType = &v
	}
	if v := r.URL.Query().Get("action"); v != "" {
		f.Action = &v
	}
	if v := r.URL.Query().Get("actor_user_id"); v != "" {
		aid, err := uuid.Parse(v)
		if err != nil {
			apierror.BadRequest(w, "invalid actor_user_id", nil)
			return
		}
		f.ActorUserID = &aid
	}
	if v := r.URL.Query().Get("from_ts"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			t, err = time.Parse(time.RFC3339, v)
		}
		if err != nil {
			apierror.BadRequest(w, "from_ts must be RFC3339", nil)
			return
		}
		f.FromTS = &t
	}
	if v := r.URL.Query().Get("to_ts"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			t, err = time.Parse(time.RFC3339, v)
		}
		if err != nil {
			apierror.BadRequest(w, "to_ts must be RFC3339", nil)
			return
		}
		f.ToTS = &t
	}
	p := pagination.ParseParams(r)
	items, total, err := h.listUC.Execute(r.Context(), f, p.Page, p.PerPage)
	if err != nil {
		apierror.Handle(w, err)
		return
	}
	data := make([]map[string]any, 0, len(items))
	for _, al := range items {
		data = append(data, auditLogItem(al))
	}
	out := pagination.NewResult(data, int(total), p)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.getUC == nil {
		apierror.InternalServerError(w)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "auditLogId"))
	if err != nil {
		apierror.BadRequest(w, "invalid audit log id", nil)
		return
	}
	al, err := h.getUC.Execute(r.Context(), id)
	if err != nil {
		if errors.Is(err, auditdomain.ErrAuditLogNotFound) {
			apierror.NotFound(w, "audit log not found")
			return
		}
		apierror.Handle(w, err)
		return
	}
	if !canAccessAuditLog(r.Context(), al) {
		apierror.NotFound(w, "audit log not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": auditLogItemFull(al)})
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.exportUC == nil {
		apierror.InternalServerError(w)
		return
	}
	var body struct {
		Data struct {
			Type       string          `json:"type"`
			Attributes json.RawMessage `json:"attributes"`
		} `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != auditExportType {
		apierror.BadRequest(w, "data.type must be audit_log_export", nil)
		return
	}
	var attrs struct {
		Format     string  `json:"format"`
		FromTS     *string `json:"from_ts"`
		ToTS       *string `json:"to_ts"`
		EntityType *string `json:"entity_type"`
		TenantID   *string `json:"tenant_id"`
	}
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil {
		apierror.BadRequest(w, "invalid attributes", nil)
		return
	}
	role := middleware.UserRoleFromContext(r.Context())
	uid := middleware.UserIDFromContext(r.Context())
	in := auditapp.RequestAuditExportInput{
		ActorUserID: uid,
		ActorRole:   role,
		Format:      attrs.Format,
		FromTS:      attrs.FromTS,
		ToTS:        attrs.ToTS,
		EntityType:  attrs.EntityType,
	}
	if strings.HasPrefix(role, "platform_") {
		if attrs.TenantID != nil && strings.TrimSpace(*attrs.TenantID) != "" {
			tid, err := uuid.Parse(strings.TrimSpace(*attrs.TenantID))
			if err != nil {
				apierror.BadRequest(w, "invalid tenant_id in attributes", nil)
				return
			}
			in.FilterTenant = &tid
			in.TenantID = &tid
		}
	} else {
		tid, ok := middleware.TenantIDFromContextOK(r.Context())
		if !ok {
			apierror.Forbidden(w, "tenant scope required")
			return
		}
		in.TenantID = &tid
	}
	out, err := h.exportUC.Execute(r.Context(), in)
	if err != nil {
		var v *auditapp.ValidationError
		if errors.As(err, &v) {
			apierror.BadRequest(w, v.Error(), nil)
			return
		}
		apierror.Handle(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": map[string]any{
			"type": auditExportJobType,
			"attributes": map[string]any{
				"export_request_id": out.ExportRequestID.String(),
				"audit_event_id":    out.AuditEventID.String(),
			},
		},
	})
}

func canAccessAuditLog(ctx context.Context, al auditdomain.AuditLog) bool {
	role := middleware.UserRoleFromContext(ctx)
	if strings.HasPrefix(role, "platform_") {
		return true
	}
	tid, ok := middleware.TenantIDFromContextOK(ctx)
	if !ok {
		return false
	}
	if al.TenantID == nil {
		return false
	}
	return *al.TenantID == tid
}

// auditLogItem maps to list item shape {type, attributes}.
func auditLogItem(al auditdomain.AuditLog) map[string]any {
	return map[string]any{
		"type":       auditLogType,
		"attributes": auditLogAttrs(al),
	}
}

func auditLogItemFull(al auditdomain.AuditLog) map[string]any {
	return map[string]any{
		"type":       auditLogType,
		"attributes": auditLogAttrs(al),
	}
}

func auditLogAttrs(al auditdomain.AuditLog) map[string]any {
	var diff any
	_ = json.Unmarshal(al.DiffJSON, &diff)
	if diff == nil {
		diff = map[string]any{}
	}
	m := map[string]any{
		"id":            al.ID.String(),
		"ts":            al.TS.UTC().Format(time.RFC3339Nano),
		"actor_user_id": al.ActorUserID.String(),
		"actor_role":    al.ActorRole,
		"action":        al.Action,
		"entity_type":   al.EntityType,
		"diff_json":     diff,
	}
	if al.TenantID != nil {
		m["tenant_id"] = al.TenantID.String()
	}
	if al.EntityID != nil {
		m["entity_id"] = al.EntityID.String()
	}
	if al.CorrelationID != nil {
		m["correlation_id"] = *al.CorrelationID
	}
	if al.IPUA != nil {
		m["ip_ua"] = *al.IPUA
	}
	if al.TraceID != nil {
		m["trace_id"] = *al.TraceID
	}
	return m
}
