package application

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMaskPIIInDiff_emptyBecomesEmptyObject(t *testing.T) {
	t.Parallel()
	out := MaskPIIInDiff(nil)
	require.JSONEq(t, `{}`, string(out))
}

func TestMaskPIIInDiff_topLevelPII(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"name":"x","email":"secret@x.com","CPF":"123","other":1}`)
	out := MaskPIIInDiff(raw)
	var m map[string]any
	require.NoError(t, json.Unmarshal(out, &m))
	require.Equal(t, "***", m["email"])
	require.Equal(t, "***", m["CPF"])
	require.Equal(t, "x", m["name"])
	require.EqualValues(t, 1, m["other"])
}

func TestMaskPIIInDiff_nestedMap(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"profile":{"phone":"551199999","city":"SP"}}`)
	out := MaskPIIInDiff(raw)
	var m map[string]any
	require.NoError(t, json.Unmarshal(out, &m))
	prof := m["profile"].(map[string]any)
	require.Equal(t, "***", prof["phone"])
	require.Equal(t, "SP", prof["city"])
}

func TestMaskPIIInDiff_invalidJSONPassthrough(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`not-json`)
	out := MaskPIIInDiff(raw)
	require.Equal(t, raw, out)
}
