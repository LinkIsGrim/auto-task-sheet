package util

import (
	"encoding/base64"
	"net/url"
	"strings"
)

func IsValidURL(input string) bool {
	// Trim whitespace
	input = strings.TrimSpace(input)
	if input == "" {
		return false
	}

	// Parse the URL
	u, err := url.Parse(input)
	if err != nil {
		return false
	}

	// Check for required components
	if u.Scheme == "" || u.Host == "" {
		return false
	}

	// Optionally restrict schemes (not required, but practical)
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ftp":
		return true
	default:
		return false
	}
}

func IsValidJWT(token string) bool {
	// JWT must have exactly 3 parts separated by dots
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}

	// Check if any part is empty
	for _, part := range parts {
		if len(part) == 0 {
			return false
		}
	}

	// Check if each part is valid Base64-URL encoded
	for i, part := range parts {
		// JWT uses Base64-URL encoding, which might need padding for decoding
		decoded, err := base64.URLEncoding.WithPadding(base64.NoPadding).DecodeString(part)
		if err != nil {
			// For header and payload, try with padding if no-padding fails
			if i < 2 { // Only for Header and Payload (not Signature)
				decoded, err = base64.URLEncoding.DecodeString(addBase64Padding(part))
				if err != nil {
					return false
				}
			} else {
				return false
			}
		}
		// For Header and Payload, check if they produce non-empty decoded content
		if i < 2 && len(decoded) == 0 {
			return false
		}
	}

	return true
}

// addBase64Padding adds padding to make the string Base64 decodable if needed
func addBase64Padding(input string) string {
	if len(input)%4 == 0 {
		return input
	}
	padding := 4 - (len(input) % 4)
	return input + strings.Repeat("=", padding)
}
