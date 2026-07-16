package domain

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ManifestStatus tracks archive job progress in S3.
type ManifestStatus string

const (
	ManifestUploading ManifestStatus = "uploading"
	ManifestCompleted ManifestStatus = "completed"
)

// Manifest is persisted at telemetry/manifests/{tenant}/{y}/{m}/{d}.json
type Manifest struct {
	TenantID    uuid.UUID      `json:"tenant_id"`
	Day         string         `json:"day"`
	Status      ManifestStatus `json:"status"`
	RowCount    int64          `json:"row_count"`
	ObjectKeys  []string       `json:"object_keys"`
	Checksum    string         `json:"checksum"`
	ETags       []string       `json:"etags,omitempty"`
	CompletedAt *time.Time     `json:"completed_at,omitempty"`
}

func DayLabel(day time.Time) string {
	d := day.UTC()
	return fmt.Sprintf("%04d-%02d-%02d", d.Year(), int(d.Month()), d.Day())
}

func ManifestObjectKey(tenantID uuid.UUID, day time.Time) string {
	d := day.UTC()
	return fmt.Sprintf("telemetry/manifests/%s/%04d/%02d/%02d.json",
		tenantID.String(), d.Year(), int(d.Month()), d.Day())
}

func ParquetObjectKeyPrefix(tenantID uuid.UUID, day time.Time) string {
	d := day.UTC()
	return fmt.Sprintf("telemetry/%s/%04d/%02d/%02d/",
		tenantID.String(), d.Year(), int(d.Month()), d.Day())
}

func (m *Manifest) JSON() ([]byte, error) {
	return json.Marshal(m)
}

func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	return &m, nil
}

func (m *Manifest) IsCompleted() bool {
	return m != nil && m.Status == ManifestCompleted
}
