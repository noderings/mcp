package observability

import "regexp"

var (
	bearerRE = regexp.MustCompile(`(?i)(bearer\s+)\S+`)
	authzRE  = regexp.MustCompile(`(?i)(authorization\s*[:=]\s*)\S+`)
	cookieRE = regexp.MustCompile(`(?i)(cookie\s*[:=]\s*)\S+`)
	tokenRE  = regexp.MustCompile(`(?i)(\bTOKEN\s*[=:]\s*)\S+`)
	jwtRE    = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)
)

// Redact strips bearer tokens, Authorization values, cookies, TOKEN= values,
// and JWT-shaped strings from log text.
func Redact(s string) string {
	if s == "" {
		return s
	}
	s = bearerRE.ReplaceAllString(s, "${1}REDACTED")
	s = authzRE.ReplaceAllString(s, "${1}REDACTED")
	s = cookieRE.ReplaceAllString(s, "${1}REDACTED")
	s = tokenRE.ReplaceAllString(s, "${1}REDACTED")
	s = jwtRE.ReplaceAllString(s, "REDACTED")
	return s
}
