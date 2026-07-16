package domain

// BrazilTimezoneOption is one IANA zone used in Brazil, for API dropdowns (RN-01.8, product: só Brasil).
type BrazilTimezoneOption struct {
	ID      string `json:"id"`
	LabelPT string `json:"label_pt"`
}

// brazilTimezoneEntries is the single source of truth for allowed zones (IANA tzdb, America/* used in Brazil).
var brazilTimezoneEntries = []BrazilTimezoneOption{
	{"America/Noronha", "Fernando de Noronha (UTC−2)"},
	{"America/Belem", "Belém / Amapá (UTC−3)"},
	{"America/Fortaleza", "Fortaleza / Ceará / Maranhão / … (UTC−3)"},
	{"America/Recife", "Recife / Pernambuco (UTC−3)"},
	{"America/Maceio", "Maceió / Alagoas (UTC−3)"},
	{"America/Bahia", "Salvador / Bahia (UTC−3)"},
	{"America/Araguaina", "Tocantins (UTC−3)"},
	{"America/Santarem", "Santarém / Pará oeste (UTC−3)"},
	{"America/Manaus", "Manaus / Amazonas centro (UTC−4)"},
	{"America/Cuiaba", "Cuiabá / Mato Grosso (UTC−4)"},
	{"America/Campo_Grande", "Campo Grande / Mato Grosso do Sul (UTC−4)"},
	{"America/Porto_Velho", "Porto Velho / Rondônia oeste (UTC−4)"},
	{"America/Boa_Vista", "Boa Vista / Roraima (UTC−4)"},
	{"America/Eirunepe", "Eirunepé / Amazonas sudoeste (UTC−5)"},
	{"America/Rio_Branco", "Rio Branco / Acre (UTC−5)"},
	{"America/Sao_Paulo", "Brasília legal / Sudeste e Sul (UTC−3)"},
}

var brazilTimezoneAllowlist map[string]struct{}

func init() {
	brazilTimezoneAllowlist = make(map[string]struct{}, len(brazilTimezoneEntries))
	for _, e := range brazilTimezoneEntries {
		brazilTimezoneAllowlist[e.ID] = struct{}{}
	}
}

// BrazilTimezonesForAPI returns the curated list for GET /meta/brazil-timezones (same set used on write validation).
func BrazilTimezonesForAPI() []BrazilTimezoneOption {
	out := make([]BrazilTimezoneOption, len(brazilTimezoneEntries))
	copy(out, brazilTimezoneEntries)
	return out
}

// IsAllowedBrazilTimezone reports whether id is in the curated Brazil-only allowlist.
func IsAllowedBrazilTimezone(id string) bool {
	_, ok := brazilTimezoneAllowlist[id]
	return ok
}
