// Package validate centralises input sanitisation and validation for data
// crossing the API boundary. All user-supplied strings are trimmed, stripped
// of NUL/control noise, validated as UTF-8, and length-capped before use.
package validate

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNameLen  = 200
	MaxEmailLen = 320
	MaxTextLen  = 5000
	MaxShortLen = 255
)

// CleanString trims, removes NUL/control runes, ensures valid UTF-8, and caps length.
func CleanString(s string, max int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	s = strings.TrimSpace(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == 0 {
			continue
		}
		// strip other control runes except tab/newline/carriage return in free text
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if max > 0 && len(out) > max {
		// cap by bytes without splitting a UTF-8 sequence
		out = out[:max]
		for !utf8.ValidString(out) && len(out) > 0 {
			out = out[:len(out)-1]
		}
		out = strings.TrimSpace(out)
	}
	return out
}

// Name is a trimmed, control-stripped, length-capped display name.
func Name(s string) string { return CleanString(s, MaxNameLen) }

// Email canonicalises a basic email address (lowercase, trim, length cap).
func Email(s string) string {
	s = strings.ToLower(CleanString(s, MaxEmailLen))
	return s
}

func ValidEmail(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > MaxEmailLen || strings.Contains(s, "..") {
		return false
	}
	at := strings.LastIndex(s, "@")
	if at <= 0 || at == len(s)-1 {
		return false
	}
	local, domain := s[:at], s[at+1:]
	if local == "" || domain == "" || !strings.Contains(domain, ".") {
		return false
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	return true
}

// ClampInt bounds an integer to [min, max].
func ClampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// ClampFloat bounds a float to [min, max]; NaN/Inf -> min.
func ClampFloat(v, min, max float64) float64 {
	if math.IsNaN(v) {
		return min
	}
	if math.IsInf(v, 1) {
		return max
	}
	if math.IsInf(v, -1) {
		return min
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// SafeSlug keeps only [a-z0-9-_], lowercases; used for ids/kinds where safe.
func SafeSlug(s string) string {
	s = strings.ToLower(CleanString(s, MaxShortLen))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
