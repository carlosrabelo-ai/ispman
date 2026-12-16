package domain

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net"
	"strings"
)

const passwordAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// NormalizeUsername trims spaces, lowercases, and normalizes separators as in legacy ispman.
func NormalizeUsername(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.Join(strings.Fields(s), ".")
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", ".")
	}
	return strings.Trim(s, ".")
}

// NormalizeContract zero-pads a non-empty contract number to 8 characters.
func NormalizeContract(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if len(s) >= 8 {
		return s[len(s)-8:]
	}
	return strings.Repeat("0", 8-len(s)) + s
}

// ValidateStaticIP checks that a non-empty static IP is a valid IPv4/IPv6 address.
func ValidateStaticIP(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", fmt.Errorf("invalid IP address: %q", raw)
	}
	return ip.String(), nil
}

// FormatRadiusUsername builds the globally unique RADIUS User-Name from provider rules.
func FormatRadiusUsername(mode, prefix, realm, username string) (string, error) {
	user := NormalizeUsername(username)
	if user == "" {
		return "", fmt.Errorf("username cannot be empty")
	}

	switch mode {
	case "", RadiusModePlain:
		return user, nil
	case RadiusModePrefix:
		p := strings.TrimSpace(prefix)
		if p == "" {
			return "", fmt.Errorf("radius_prefix is required when mode is prefix")
		}
		return p + user, nil
	case RadiusModeRealm:
		r := strings.TrimPrefix(strings.TrimSpace(realm), "@")
		if r == "" {
			return "", fmt.Errorf("radius_realm is required when mode is realm")
		}
		return user + "@" + r, nil
	default:
		return "", fmt.Errorf("unsupported radius_username_mode %q", mode)
	}
}

// GeneratePassword creates a cryptographically random alphanumeric password.
func GeneratePassword(length int) (string, error) {
	if length <= 0 {
		length = 8
	}
	out := make([]byte, length)
	max := big.NewInt(int64(len(passwordAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generate random password: %w", err)
		}
		out[i] = passwordAlphabet[n.Int64()]
	}
	return string(out), nil
}

// RoleLevel maps operator role names to numeric precedence matching legacy levels.
func RoleLevel(role string) int {
	switch role {
	case RoleViewer:
		return 5
	case RoleAttendant:
		return 10
	case RoleManager:
		return 20
	case RoleAdmin:
		return 30
	case RoleSuperAdmin:
		return 100
	default:
		return 0
	}
}

func CanEditSubscribers(role string) bool      { return RoleLevel(role) >= 10 }
func CanViewReports(role string) bool          { return RoleLevel(role) >= 10 }
func CanChangePlan(role string) bool           { return RoleLevel(role) >= 20 }
func CanDeleteSubscribers(role string) bool    { return RoleLevel(role) >= 20 }
func CanViewFinancialReports(role string) bool { return RoleLevel(role) >= 20 }
func CanManageLifecycle(role string) bool      { return RoleLevel(role) >= 30 }
func CanAssignStaticIP(role string) bool       { return RoleLevel(role) >= 30 }
func CanManageProvider(role string) bool       { return RoleLevel(role) >= 30 }
func CanManageAllProviders(role string) bool   { return RoleLevel(role) >= 100 }
