package application

import "github.com/google/uuid"

type PreviewRow struct {
	RowIndex            int      `json:"row_index"`
	Blocking            bool     `json:"blocking"`
	DuplicateOfRowIndex *int     `json:"duplicate_of_row_index"`
	Errors              []string `json:"errors"`
}

type PreviewOutput struct {
	Rows      []PreviewRow   `json:"rows"`
	CanCommit bool           `json:"can_commit"`
	Summary   map[string]any `json:"summary,omitempty"`
}

type CarrierImportRow struct {
	Name                string
	LegalName           string
	Document            string
	ContactName         string
	Phone               string
	Email               *string
	ContractedVehicles  *int
	SeatsPerVehicle     *int
	ContractRoutesCount *int
	ContractClosedValue string
	Currency            *string
	Notes               *string
	BaseAddress         string
	BaseLat             *float64
	BaseLng             *float64
}

type CarrierImportInput struct {
	TenantID uuid.UUID
	Rows     []CarrierImportRow
}

type CarrierImportExecuteOutput struct {
	CreatedCarrierIDs []uuid.UUID
	UpdatedCarrierIDs []uuid.UUID
}

type VehicleImportRow struct {
	CarrierDocument   *string
	LicensePlate      string
	Description       *string
	PassengerCapacity *int
}

type VehicleImportInput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Rows     []VehicleImportRow
}

type VehicleImportExecuteOutput struct {
	CreatedVehicleIDs []uuid.UUID
	UpdatedVehicleIDs []uuid.UUID
}

type DriverImportRow struct {
	Name     string
	Document *string
	Phone    *string
	Email    *string
}

type DriverImportInput struct {
	TenantID uuid.UUID
	Rows     []DriverImportRow
}

type DriverImportExecuteOutput struct {
	CreatedDriverIDs []uuid.UUID
	UpdatedDriverIDs []uuid.UUID
}

type PassengerImportRow struct {
	Name                    string
	Document                *string
	EmployeeNumber          *string
	ResidentialStreet       *string
	ResidentialNumber       *string
	ResidentialNeighborhood *string
	ResidentialCity         *string
	ResidentialState        *string
	ResidentialZip          *string
}

type PassengerImportInput struct {
	TenantID uuid.UUID
	Rows     []PassengerImportRow
}

type PassengerImportExecuteOutput struct {
	CreatedPassengerIDs []uuid.UUID
	UpdatedPassengerIDs []uuid.UUID
}

type RouteImportRow struct {
	RouteCode               string
	RouteName               string
	CarrierDocument         *string
	VehicleLicensePlate     *string
	DriverDocument          *string
	ArrivalDeadline         *string
	PassengerName           string
	PassengerDocument       *string
	EmployeeNumber          *string
	ResidentialStreet       *string
	ResidentialCity         *string
	ResidentialState        *string
	ResidentialNumber       *string
	ResidentialNeighborhood *string
	ResidentialZip          *string
}

type RouteImportInput struct {
	TenantID uuid.UUID
	Rows     []RouteImportRow
}

type RouteImportExecuteOutput struct {
	CreatedRouteIDs     []uuid.UUID
	UpdatedRouteIDs     []uuid.UUID
	CreatedPassengerIDs []uuid.UUID
	UpdatedPassengerIDs []uuid.UUID
}

type GeocodeSelectedPassengersInput struct {
	TenantID     uuid.UUID
	PassengerIDs []uuid.UUID
}

type GeocodeSelectedPassengersResult struct {
	PassengerID    uuid.UUID `json:"passenger_id"`
	Success        bool      `json:"success"`
	GeocodeQuality string    `json:"geocode_quality,omitempty"`
	Error          *string   `json:"error,omitempty"`
}

type GeocodeSelectedPassengersOutput struct {
	Results []GeocodeSelectedPassengersResult `json:"results"`
}
