package mcp

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// tokenHash returns the fixed-size digest used for constant-time comparison.
// Comparing digests means the comparison time does not depend on the length or
// content of the presented credential.
func tokenHash(token string) [sha256.Size]byte {
	return sha256.Sum256([]byte(token))
}

// tokenMatches reports whether candidate equals the configured token. Both
// sides are hashed and compared with crypto/subtle.ConstantTimeCompare, the
// hook the P1 bearer auth will reuse.
func (s *Server) tokenMatches(candidate string) bool {
	sum := tokenHash(candidate)
	return subtle.ConstantTimeCompare(sum[:], s.tokenHash[:]) == 1
}

// bearerCredential extracts the credential from an Authorization header using
// the RFC 6750 "Bearer" scheme (scheme name compared case-insensitively).
func bearerCredential(header string) (string, bool) {
	const scheme = "Bearer "
	if len(header) <= len(scheme) || !strings.EqualFold(header[:len(scheme)], scheme) {
		return "", false
	}
	cred := header[len(scheme):]
	// A credential must not contain whitespace; padding around the whole
	// header is tolerated, padding inside is not.
	cred = strings.TrimSpace(cred)
	if cred == "" || strings.ContainsAny(cred, " \t\r\n") {
		return "", false
	}
	return cred, true
}

// withAuth is the single authentication seam for every route and method,
// including GET, OPTIONS and DELETE. It returns 401 before any MCP handling.
// The log record carries only method, path and a coarse reason: never the
// Authorization header, the credential, or the configured token.
func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cred, present := bearerCredential(r.Header.Get("Authorization"))
		if !present || !s.tokenMatches(cred) {
			reason := "missing_or_malformed"
			if present {
				reason = "invalid"
			}
			s.logger.Warn("mcp auth rejected",
				"method", r.Method,
				"path", r.URL.Path,
				"reason", reason)
			w.Header().Set("WWW-Authenticate", `Bearer realm="kart-mcp"`)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}` + "\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
