package handler

import (
	"time"

	"github.com/google/uuid"
)

type createRequest struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Severity    string     `json:"severity"`
	Category    string     `json:"category"`
	VehicleID   *uuid.UUID `json:"vehicle_id"`
	DriverID    *uuid.UUID `json:"driver_id"`
	ReportedAt  time.Time  `json:"reported_at"`
}

type updateRequest struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Severity    string     `json:"severity"`
	Category    string     `json:"category"`
	VehicleID   *uuid.UUID `json:"vehicle_id"`
	DriverID    *uuid.UUID `json:"driver_id"`
}

type changeStatusRequest struct {
	Status string  `json:"status"`
	Reason *string `json:"reason"`
}

type addEvidenceRequest struct {
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	S3Key       *string `json:"s3_key"`
	URL         *string `json:"url"`
}

type closeRequest struct {
	FinalReport string `json:"final_report"`
}
