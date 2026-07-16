package application

// BusinessRuleViolation is returned by cost use cases for stable HTTP codes in the handler.
type BusinessRuleViolation struct {
	Code    string
	Message string
}

func (e *BusinessRuleViolation) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}
