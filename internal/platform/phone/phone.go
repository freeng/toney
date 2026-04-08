package phone

import (
	"errors"
	"regexp"
	"strings"
)

var mainlandPhonePattern = regexp.MustCompile(`^1\d{10}$`)

func Normalize(raw string) (string, error) {
	normalized := strings.TrimSpace(raw)
	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.TrimPrefix(normalized, "+86")
	normalized = strings.TrimPrefix(normalized, "86")

	if !mainlandPhonePattern.MatchString(normalized) {
		return "", errors.New("invalid mainland china phone")
	}

	return normalized, nil
}

func Mask(raw string) string {
	if len(raw) != 11 {
		return raw
	}

	return raw[:3] + "****" + raw[7:]
}
