package billing

import "strings"

// NormalizePhone keeps the digits of a Brazilian phone number (10 or 11 digits, with or without the
// +55 country code). An empty number is valid because the phone is optional.
func NormalizePhone(s string) (string, bool) {
	if strings.TrimSpace(s) == "" {
		return "", true
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' || r == ' ' || r == '(' || r == ')' || r == '-' || r == '.':
		default:
			return "", false
		}
	}
	digits := b.String()
	if (len(digits) == 12 || len(digits) == 13) && strings.HasPrefix(digits, "55") {
		digits = digits[2:]
	}
	if len(digits) != 10 && len(digits) != 11 {
		return "", false
	}
	return digits, true
}

// customerKey stores a provider customer id together with the environment that created it, so an id
// from the sandbox is never used against production (or the other way around).
func customerKey(env, id string) string { return env + ":" + id }

// providerCustomerID returns the provider customer id when it was created in env, "" otherwise.
func providerCustomerID(env, stored string) string {
	prefix := env + ":"
	if env != "" && strings.HasPrefix(stored, prefix) {
		return strings.TrimPrefix(stored, prefix)
	}
	return ""
}
