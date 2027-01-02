package contracts

import "strings"

// Bearer accepts exactly one credential. Never fall back to another
// authentication mechanism when a malformed header was supplied.
func Bearer(values []string) string {
	if len(values) != 1 {
		return ""
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) > 100 || strings.ContainsAny(token, " \t,") {
		return ""
	}
	return token
}
