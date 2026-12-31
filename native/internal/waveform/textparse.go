package waveform

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// MaxRemainder is the maximum number of UTF-16 code units a line may carry
// over without a terminator before it is dropped. A device stuck in a loop
// that prints without a newline would otherwise grow carryover without bound
// and glue later valid lines onto the malformed one. The unit matches the old
// TypeScript implementation (String.length).
const MaxRemainder = 8192

// ParseOptions selects loose or marker mode. An empty LinePrefix is loose mode:
// every line is parsed and invalid tokens are skipped individually. A non-empty
// LinePrefix is marker mode: only lines whose first printable content is the
// prefix carry data, and every token on such a line must be valid or the whole
// line is rejected.
type ParseOptions struct {
	LinePrefix string
}

// ParseResult is the outcome of parsing one batch of bytes.
type ParseResult struct {
	// PerChannel[c] holds the samples of channel c in arrival order. Missing
	// values are NaN. It always has at least one (possibly empty) channel.
	PerChannel [][]float64
	// Remainder is the unterminated tail carried to the next call.
	Remainder string
	// Rejected lists marked lines (trimmed) that were discarded because of an
	// invalid token. It is always empty in loose mode.
	Rejected []string
	// UnmarkedLines counts non-empty lines skipped as text in marker mode.
	UnmarkedLines int
	// RemainderTruncated reports that the unterminated line exceeded
	// MaxRemainder and was dropped.
	RemainderTruncated bool
}

// ParseTextSamples turns a batch of text bytes into per-channel values.
//
// labelIndex maps label names to channel indices and is updated in place; it
// is enabled when non-nil (an empty map means labels are recognised and
// assigned indices). A nil labelIndex makes every token positional, which is
// the historical no-label path. carryover is the previous call's Remainder.
func ParseTextSamples(bytes []byte, carryover string, labelIndex map[string]int, opts ParseOptions) ParseResult {
	prefix := opts.LinePrefix
	decoded := carryover + string(bytes)
	lines, remainder := splitLines(decoded)

	perChannel := [][]float64{{}}
	var rejected []string
	unmarkedLines := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		payload := trimmed
		if prefix != "" {
			at := markerIndex(line, prefix)
			if at < 0 {
				unmarkedLines++
				continue
			}
			payload = strings.TrimSpace(line[at+len(prefix):])
			bodyTokens := splitTokens(payload)
			allValid := len(bodyTokens) > 0
			for _, token := range bodyTokens {
				if !parseToken(token).valid {
					allValid = false
					break
				}
			}
			if !allValid {
				rejected = append(rejected, trimmed)
				continue
			}
		}

		tokens := splitTokens(payload)
		values := make(map[int]float64, len(tokens))
		posCounter := 0
		for _, token := range tokens {
			tv := parseToken(token)
			if !tv.valid {
				if prefix != "" {
					// Marker mode already validated every token; this is a
					// defensive path that cannot trigger for a valid line.
					values = nil
					break
				}
				continue
			}
			channel := 0
			if tv.hasLabel && labelIndex != nil {
				existing, ok := labelIndex[tv.label]
				if ok {
					channel = existing
				} else {
					channel = len(labelIndex)
					labelIndex[tv.label] = channel
				}
			} else {
				channel = posCounter
				posCounter++
			}
			for len(perChannel) <= channel {
				perChannel = append(perChannel, []float64{})
			}
			values[channel] = tv.value
		}
		if len(values) == 0 {
			continue
		}
		channelCount := len(perChannel)
		if channelCount < 1 {
			channelCount = 1
		}
		for c := 0; c < channelCount; c++ {
			value, ok := values[c]
			if !ok {
				value = math.NaN()
			}
			perChannel[c] = append(perChannel[c], value)
		}
	}

	remainderTruncated := false
	if utf16Length(remainder) > MaxRemainder {
		remainder = ""
		remainderTruncated = true
	}

	return ParseResult{
		PerChannel:         perChannel,
		Remainder:          remainder,
		Rejected:           rejected,
		UnmarkedLines:      unmarkedLines,
		RemainderTruncated: remainderTruncated,
	}
}

// splitLines splits on \r\n, \n or \r and returns the complete lines plus the
// unterminated tail.
func splitLines(s string) ([]string, string) {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			lines = append(lines, s[start:i])
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n':
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	return lines, s[start:]
}

// splitTokens splits on runs of comma, semicolon or unicode whitespace,
// matching the old /[,\s;]+/ split with empty tokens filtered out.
func splitTokens(s string) []string {
	var out []string
	start := -1
	for i, r := range s {
		if r == ',' || r == ';' || unicode.IsSpace(r) {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// isNoiseByte reports a non-printable control byte other than tab. Tab is a
// whitespace character a human types for indentation, so it is not frame
// residue; every other control byte may precede a marker in a binary stream.
func isNoiseByte(b byte) bool {
	return (b < 0x20 && b != 0x09) || b == 0x7f
}

// markerIndex finds the marker only when it is the line's first printable
// content: at the start of the line, or right after non-printable residue.
func markerIndex(line, prefix string) int {
	search := 0
	for search <= len(line) {
		rel := strings.Index(line[search:], prefix)
		if rel < 0 {
			return -1
		}
		at := search + rel
		if at == 0 || isNoiseByte(line[at-1]) {
			return at
		}
		search = at + 1
	}
	return -1
}

type tokenValue struct {
	value    float64
	valid    bool
	label    string
	hasLabel bool
}

// parseToken recognises "Label:value" and plain numeric tokens. A label with
// an invalid value makes the whole token invalid (it is not retried as a
// positional number).
func parseToken(token string) tokenValue {
	trimmed := strings.TrimSpace(token)
	if label, valueText, ok := splitLabel(trimmed); ok {
		value, valid := parseFiniteNumber(valueText)
		if !valid {
			return tokenValue{}
		}
		return tokenValue{value: value, valid: true, label: label, hasLabel: true}
	}
	if value, ok := parseFiniteNumber(token); ok {
		return tokenValue{value: value, valid: true}
	}
	return tokenValue{}
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// splitLabel mirrors ^([a-zA-Z_]\w*)\s*:\s*(\S.*)$.
func splitLabel(trimmed string) (label, value string, ok bool) {
	if trimmed == "" {
		return "", "", false
	}
	if !isASCIILetter(trimmed[0]) && trimmed[0] != '_' {
		return "", "", false
	}
	i := 1
	for i < len(trimmed) && isWordByte(trimmed[i]) {
		i++
	}
	label = trimmed[:i]
	// Skip unicode whitespace before the colon.
	for i < len(trimmed) {
		r, size := rune(trimmed[i]), 1
		if r >= 0x80 {
			r, size = decodeRuneAt(trimmed, i)
		}
		if !unicode.IsSpace(r) {
			break
		}
		i += size
	}
	if i >= len(trimmed) || trimmed[i] != ':' {
		return "", "", false
	}
	i++
	for i < len(trimmed) {
		r, size := rune(trimmed[i]), 1
		if r >= 0x80 {
			r, size = decodeRuneAt(trimmed, i)
		}
		if !unicode.IsSpace(r) {
			break
		}
		i += size
	}
	if i >= len(trimmed) {
		return "", "", false
	}
	return label, trimmed[i:], true
}

func decodeRuneAt(s string, i int) (rune, int) {
	for _, r := range s[i:] {
		return r, len(string(r))
	}
	return 0, 1
}

// parseFiniteNumber is a hand-written finite decimal grammar: optional sign,
// digits with optional decimal point, optional exponent; the whole string must
// be consumed. It rejects 12abc, 1.2.3, NaN and Infinity, and accepts the same
// forms as the old TS Number() path (including "1." and ".25").
func parseFiniteNumber(token string) (float64, bool) {
	text := strings.ToLower(strings.TrimSpace(token))
	if text == "" {
		return 0, false
	}
	i := 0
	if text[i] == '+' || text[i] == '-' {
		i++
	}
	digits := 0
	for i < len(text) && text[i] >= '0' && text[i] <= '9' {
		digits++
		i++
	}
	if i < len(text) && text[i] == '.' {
		i++
		for i < len(text) && text[i] >= '0' && text[i] <= '9' {
			digits++
			i++
		}
	}
	if digits == 0 {
		return 0, false
	}
	if i < len(text) && text[i] == 'e' {
		i++
		if i < len(text) && (text[i] == '+' || text[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(text) && text[i] >= '0' && text[i] <= '9' {
			expDigits++
			i++
		}
		if expDigits == 0 {
			return 0, false
		}
	}
	if i != len(text) {
		return 0, false
	}
	value, err := strconv.ParseFloat(text, 64)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	if err != nil {
		// ParseFloat reports underflow as ErrRange with a finite zero;
		// Number() in the old implementation produced zero there too.
		if value == 0 {
			return value, true
		}
		return 0, false
	}
	return value, true
}

// utf16Length counts UTF-16 code units, matching JavaScript String.length.
func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}
