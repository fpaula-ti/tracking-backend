package infrastructure

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

type parquetRow struct {
	ID               string   `parquet:"id"`
	TenantID         string   `parquet:"tenant_id"`
	VehicleID        string   `parquet:"vehicle_id"`
	JourneyID        string   `parquet:"journey_id"`
	RouteExecutionID *string  `parquet:"route_execution_id,optional"`
	RecordedAt       int64    `parquet:"recorded_at"`
	ReceivedAt       int64    `parquet:"received_at"`
	Lat              float64  `parquet:"lat"`
	Lng              float64  `parquet:"lng"`
	AccuracyM        *float64 `parquet:"accuracy_m,optional"`
	SpeedKmh         *float64 `parquet:"speed_kmh,optional"`
	Heading          *float64 `parquet:"heading,optional"`
}

// ParquetEncoderImpl writes trail rows to Parquet objects.
type ParquetEncoderImpl struct{}

func NewParquetEncoder() *ParquetEncoderImpl {
	return &ParquetEncoderImpl{}
}

var _ domain.ParquetEncoder = (*ParquetEncoderImpl)(nil)

func (e *ParquetEncoderImpl) EncodeParts(rows []domain.ArchiveRow, maxRowsPerPart int, keyPrefix string) ([]domain.ParquetPart, string, error) {
	if maxRowsPerPart < 1 {
		maxRowsPerPart = 50_000
	}
	if len(rows) == 0 {
		return nil, "", nil
	}

	parts := make([]domain.ParquetPart, 0)
	hasher := sha256.New()

	for start := 0; start < len(rows); start += maxRowsPerPart {
		end := start + maxRowsPerPart
		if end > len(rows) {
			end = len(rows)
		}
		chunk := rows[start:end]
		body, err := encodeParquetChunk(chunk)
		if err != nil {
			return nil, "", err
		}
		hasher.Write(body)
		key := fmt.Sprintf("%spart-%s.parquet", keyPrefix, uuid.New().String())
		parts = append(parts, domain.ParquetPart{Key: key, Body: body})
	}

	return parts, hex.EncodeToString(hasher.Sum(nil)), nil
}

func encodeParquetChunk(rows []domain.ArchiveRow) ([]byte, error) {
	pRows := make([]parquetRow, len(rows))
	for i, r := range rows {
		pRows[i] = toParquetRow(r)
	}

	var buf bytes.Buffer
	w := parquet.NewGenericWriter[parquetRow](&buf)
	if _, err := w.Write(pRows); err != nil {
		return nil, fmt.Errorf("parquet write: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("parquet close: %w", err)
	}
	return buf.Bytes(), nil
}

func toParquetRow(r domain.ArchiveRow) parquetRow {
	out := parquetRow{
		ID:         r.ID.String(),
		TenantID:   r.TenantID.String(),
		VehicleID:  r.VehicleID.String(),
		JourneyID:  r.JourneyID.String(),
		RecordedAt: r.RecordedAt.UTC().UnixMilli(),
		ReceivedAt: r.ReceivedAt.UTC().UnixMilli(),
		Lat:        r.Lat,
		Lng:        r.Lng,
		AccuracyM:  r.AccuracyM,
		SpeedKmh:   r.SpeedKmh,
		Heading:    r.Heading,
	}
	if r.RouteExecutionID != nil {
		s := r.RouteExecutionID.String()
		out.RouteExecutionID = &s
	}
	return out
}
