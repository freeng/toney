package service

import "user_persona/internal/platform/phone"

func normalizePhone(raw string) (string, error) {
	return phone.Normalize(raw)
}
