package utils

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"unicode"
	"wealth-warden/internal/config"
	"wealth-warden/internal/models"

	"golang.org/x/crypto/bcrypt"
)

func HashAndSaltPassword(password string) (string, error) {
	// Generate a hashed and salted password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashedPassword), nil
}

// NormalizeEmail returns the form in which new emails are stored.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func DetermineServiceSource(userAgent string) string {
	ua := strings.ToLower(userAgent)

	switch {
	case strings.Contains(ua, "postman"):
		return "Postman"
	case strings.Contains(ua, "curl"):
		return "cURL"
	case strings.Contains(ua, "python-requests"):
		return "Python Script"
	case strings.Contains(ua, "node-fetch"), strings.Contains(ua, "axios"):
		return "Node.js Client"
	case strings.Contains(ua, "mozilla"):
		return "Web Client"
	case strings.Contains(ua, "mobile") && strings.Contains(ua, "safari"):
		return "Mobile Browser"
	case strings.Contains(ua, "android"):
		return "Android App"
	case strings.Contains(ua, "iphone"), strings.Contains(ua, "ipad"):
		return "iOS App"
	default:
		return "Unknown"
	}
}

func DeviceFromUserAgent(ua string) string {
	browser := "Unknown browser"
	switch {
	case strings.Contains(ua, "Edg/"), strings.Contains(ua, "Edge/"):
		browser = "Edge"
	case strings.Contains(ua, "OPR/"), strings.Contains(ua, "Opera"):
		browser = "Opera"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}

	os := ""
	switch {
	// order matters: iOS UAs contain "like Mac OS X", Android UAs contain "Linux"
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		os = "iOS"
	case strings.Contains(ua, "Mac OS X"):
		os = "macOS"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}

	if os == "" {
		return browser
	}
	return browser + " on " + os
}

func cleanString(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !unicode.IsControl(r) && !unicode.IsSpace(r) || r == ' ' {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func SanitizeStruct(s interface{}) error {
	v := reflect.ValueOf(s)

	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return errors.New("SanitizeStruct expects a pointer to a struct")
	}

	v = v.Elem()

	for i := range v.NumField() {
		field := v.Field(i)

		if !field.CanSet() {
			continue
		}

		switch field.Kind() {
		case reflect.String:
			trimmed := cleanString(field.String())
			field.SetString(trimmed)

		case reflect.Pointer:
			if field.Type().Elem().Kind() == reflect.String && !field.IsNil() {
				trimmed := cleanString(field.Elem().String())
				field.Elem().SetString(trimmed)
			}
		}
	}

	return nil
}

func GenerateSecureToken(nBytes int) (string, error) {
	bytes := make([]byte, nBytes)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func GenerateHttpReleaseLink(cfg *config.Config) string {
	domain := cfg.WebClient.Domain
	port := cfg.Server.Port
	production := cfg.Release
	prefix := "http://"

	if production {
		prefix = "https://"
		port = ""
	}

	base := fmt.Sprintf("%s%s", prefix, domain)
	if port != "" {
		base += ":" + port
	}

	return base + "/api/"
}

func GenerateWebClientReleaseLink(cfg *config.Config, subdomain string) string {
	domain := cfg.WebClient.Domain
	port := cfg.WebClient.Port
	production := cfg.Release
	prefix := "http://"

	if production {
		prefix = "https://"
		port = ""
	}

	if subdomain != "" {
		subdomain += "/"
	}

	return fmt.Sprintf("%s%s:%s/%s", prefix, domain, port, subdomain)
}

func ValidatePasswordStrength(password string) (string, error) {
	const minLength = 8
	const maxBytes = 72 // bcrypt rejects more
	var (
		hasUpper   bool
		hasNumber  bool
		hasSpecial bool
	)

	sanitized := strings.TrimSpace(password)

	if len(sanitized) < minLength {
		return "", fmt.Errorf("password must be at least %d characters long", minLength)
	}
	if len(sanitized) > maxBytes {
		return "", fmt.Errorf("password must be at most %d bytes long", maxBytes)
	}

	for _, char := range sanitized {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char), unicode.IsSymbol(char):
			hasSpecial = true
		}
	}

	var missing []string

	if !hasUpper {
		missing = append(missing, "uppercase letter")
	}
	if !hasNumber {
		missing = append(missing, "number")
	}
	if !hasSpecial {
		missing = append(missing, "special character")
	}

	if len(missing) > 0 {
		return "", errors.New("password must contain: " + strings.Join(missing, ", "))
	}

	return sanitized, nil
}

func GenerateRandomToken(length int) (string, error) {
	if length > 32 {
		return "", errors.New("max supported length is 32 characters")
	}
	randomBytes := make([]byte, length*2)
	_, err := rand.Read(randomBytes)
	if err != nil {
		return "", err
	}

	// Encode the random bytes to base64
	token := base64.URLEncoding.EncodeToString(randomBytes)

	// Trim padding characters '=' from the end
	token = strings.TrimRight(token, "=")

	// Trim to the desired length
	return token[:length], nil
}

func UnwrapToken(token *models.Token, key string) (interface{}, error) {
	if token.Data == nil {
		return nil, errors.New("token data is nil")
	}
	val, ok := token.Data[key]
	if !ok {
		return nil, fmt.Errorf("missing key %q in token data", key)
	}
	return val, nil
}

func capitalize(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func EmailToName(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) == 0 {
		return ""
	}
	local := parts[0]

	// cut off at the first digit
	re := regexp.MustCompile(`[0-9].*`)
	local = re.ReplaceAllString(local, "")

	// split by . or - and take the first token
	separators := regexp.MustCompile(`[.\-]`)
	tokens := separators.Split(local, -1)
	if len(tokens) > 0 {
		local = tokens[0]
	}

	return capitalize(local)
}
