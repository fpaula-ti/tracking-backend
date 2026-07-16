package application

import (
	"encoding/json"
	"strings"
)

var piiKeys = map[string]struct{}{
	"cpf": {}, "email": {}, "phone": {}, "address": {}, "document": {},
}

// MaskPIIInDiff masks known PII keys at the top level of a JSON object (RN-20.3).
func MaskPIIInDiff(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	for k, v := range m {
		lk := strings.ToLower(k)
		if _, ok := piiKeys[lk]; ok {
			m[k] = "***"
			continue
		}
		// shallow: mask nested maps with same keys one level
		if sub, ok := v.(map[string]any); ok {
			for sk, sv := range sub {
				slk := strings.ToLower(sk)
				if _, ok := piiKeys[slk]; ok {
					sub[sk] = "***"
				} else {
					sub[sk] = sv
				}
			}
			m[k] = sub
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}
