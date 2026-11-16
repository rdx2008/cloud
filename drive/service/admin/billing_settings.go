package admin

// secretMask replaces secret billing settings in responses. A write of exactly this value
// means "unchanged" and is dropped.
const secretMask = "********"

var billingSecretKeys = map[string]struct{}{
	"asaas_api_key":       {},
	"asaas_webhook_token": {},
}

// maskSettings returns a copy of settings where non-empty secrets are replaced by secretMask.
func maskSettings(settings map[string]string) map[string]string {
	out := make(map[string]string, len(settings))
	for k, v := range settings {
		if _, secret := billingSecretKeys[k]; secret && v != "" {
			out[k] = secretMask
			continue
		}
		out[k] = v
	}
	return out
}

// filterMaskedWrites drops secret entries whose value is the mask, so saving the form
// without retyping a secret does not overwrite it.
func filterMaskedWrites(settings map[string]string) map[string]string {
	out := make(map[string]string, len(settings))
	for k, v := range settings {
		if _, secret := billingSecretKeys[k]; secret && v == secretMask {
			continue
		}
		out[k] = v
	}
	return out
}
