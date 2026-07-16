package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRevenueContractModality_Valid(t *testing.T) {
	assert.True(t, ModalityClosedContract.Valid())
	assert.True(t, ModalityFixedRoute.Valid())
	assert.True(t, ModalityPerPassenger.Valid())
	assert.True(t, ModalityPerKm.Valid())
	assert.False(t, RevenueContractModality("unknown").Valid())
}

func TestValidateModalityValue_ClosedContract(t *testing.T) {
	global := 10.0
	unit := 1.0
	require.NoError(t, ValidateModalityValue(ModalityClosedContract, nil, &global))
	require.Error(t, ValidateModalityValue(ModalityClosedContract, &unit, &global))
	require.Error(t, ValidateModalityValue(ModalityClosedContract, nil, nil))
}

func TestValidateModalityValue_FixedRoute(t *testing.T) {
	unit := 5.0
	global := 10.0
	require.NoError(t, ValidateModalityValue(ModalityFixedRoute, &unit, nil))
	require.Error(t, ValidateModalityValue(ModalityFixedRoute, nil, &global))
	require.Error(t, ValidateModalityValue(ModalityFixedRoute, &unit, &global))
}

func TestValidateContractCode(t *testing.T) {
	code, err := ValidateContractCode("  c-factory-a-0001  ")
	require.NoError(t, err)
	assert.Equal(t, "C-FACTORY-A-0001", code)

	_, err = ValidateContractCode("")
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)

	long := "C-" + strings.Repeat("A", MaxContractCodeLength)
	_, err = ValidateContractCode(long)
	require.ErrorAs(t, err, &ve)

	_, err = ValidateContractCode("/bad")
	require.ErrorAs(t, err, &ve)
}

func TestNewRevenueContract_RejectsUnsupportedModality(t *testing.T) {
	_, err := NewRevenueContract(
		uuid.New(), uuid.New(), uuid.New(),
		ModalityPerKm, "C-001", "BRL", time.Now(),
	)
	var mns *ModalityNotSupportedError
	require.ErrorAs(t, err, &mns)
}

func TestNewRevenueContract_RejectsInvalidModality(t *testing.T) {
	_, err := NewRevenueContract(
		uuid.New(), uuid.New(), uuid.New(),
		RevenueContractModality("nope"), "C-001", "BRL", time.Now(),
	)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestNewRevenueContractVersion_ValidationBranches(t *testing.T) {
	tid := uuid.New()
	cid := uuid.New()
	uid := uuid.New()
	rid := uuid.New()
	global := 10.0
	unit := 1.0
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	v, err := NewRevenueContractVersion(
		tid, cid, uid, 1, ChangeTypeInitial, when,
		ModalityClosedContract, nil, &global, nil, "initial",
	)
	require.NoError(t, err)
	assert.Equal(t, ChangeTypeInitial, v.ChangeType)

	_, err = NewRevenueContractVersion(
		tid, cid, uid, 0, ChangeTypeInitial, when,
		ModalityClosedContract, nil, &global, nil, "",
	)
	require.Error(t, err)

	_, err = NewRevenueContractVersion(
		tid, cid, uid, 2, ChangeTypeRouteAdded, when,
		ModalityClosedContract, nil, &global, nil, "",
	)
	var scope *AddendumChangeTypeScopeError
	require.ErrorAs(t, err, &scope)

	_, err = NewRevenueContractVersion(
		tid, cid, uid, 2, ChangeTypeValueChange, when,
		ModalityClosedContract, nil, &global, &rid, "",
	)
	require.ErrorAs(t, err, &scope)

	_, err = NewRevenueContractVersion(
		tid, cid, uid, 2, ChangeTypeValueChange, when,
		ModalityClosedContract, nil, nil, nil, "",
	)
	var avr *AddendumValueRequiredError
	require.ErrorAs(t, err, &avr)

	_, err = NewRevenueContractVersion(
		tid, cid, uid, 2, ChangeTypeValueChange, when,
		ModalityClosedContract, &unit, &global, nil, "",
	)
	var icv *InvalidContractValuesError
	require.ErrorAs(t, err, &icv)

	_, err = NewRevenueContractVersion(
		tid, cid, uid, 2, ContractChangeType("bogus"), when,
		ModalityClosedContract, nil, &global, nil, "",
	)
	var invalidChange *ValidationError
	require.ErrorAs(t, err, &invalidChange)
}

func TestRouteOperationalStatus_Valid(t *testing.T) {
	assert.True(t, RouteOperationalStatusActive.Valid())
	assert.True(t, RouteOperationalStatusInactivePending.Valid())
	assert.True(t, RouteOperationalStatusInactive.Valid())
	assert.False(t, RouteOperationalStatus("paused").Valid())
}

func TestDomainErrors_ErrorStrings(t *testing.T) {
	assert.NotEmpty(t, (&RevenueContractNotFoundError{}).Error())
	assert.NotEmpty(t, (&DuplicateClientSlugError{Slug: "x"}).Error())
	assert.NotEmpty(t, (&InvalidCNPJError{Value: "bad"}).Error())
	assert.NotEmpty(t, (&AddendumEffectiveFromInvalidError{Reason: "after latest"}).Error())
	assert.NotEmpty(t, (&RouteNotCoveredByContractError{
		ContractID: uuid.New(),
		RouteID:    uuid.New(),
	}).Error())
	assert.NotEmpty(t, (&ClientTenantInvalidError{}).Error())
	assert.NotEmpty(t, (&DuplicateContractCodeError{Code: "C-1"}).Error())
}
