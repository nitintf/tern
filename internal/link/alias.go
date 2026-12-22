package link

import (
	"fmt"
	"strings"

	"github.com/nitintf/tern/internal/shortcode"
)

// Alias length limits.
const (
	MinAliasLength = 3
	MaxAliasLength = 50
)

// reserved are paths Tern uses or may use, so no alias can take them.
// Compared in lowercase.
var reserved = map[string]bool{
	"api": true, "app": true, "admin": true, "dashboard": true, "settings": true,
	"login": true, "logout": true, "signup": true, "account": true,
	"health": true, "ready": true, "metrics": true, "status": true,
	"static": true, "assets": true, "docs": true, "help": true,
	"about": true, "terms": true, "privacy": true, "www": true,
}

// ParseAlias checks that alias is a custom code Tern accepts.
//
// An alias may use letters, digits, - and _, and must start and end with
// a letter or digit. A 7-character alias must contain - or _: every
// generated code is exactly 7 letters and digits, so the two sets never
// overlap. Aliases are case-sensitive, like generated codes.
func ParseAlias(alias string) (string, error) {
	if len(alias) < MinAliasLength || len(alias) > MaxAliasLength {
		return "", fmt.Errorf("%w: must be %d to %d characters", ErrInvalidAlias, MinAliasLength, MaxAliasLength)
	}

	hasSeparator := false
	for i := 0; i < len(alias); i++ {
		switch c := alias[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			// allowed
		case c == '-' || c == '_':
			hasSeparator = true
		default:
			return "", fmt.Errorf("%w: only letters, digits, - and _ are allowed", ErrInvalidAlias)
		}
	}

	if isSeparator(alias[0]) || isSeparator(alias[len(alias)-1]) {
		return "", fmt.Errorf("%w: must start and end with a letter or digit", ErrInvalidAlias)
	}
	if len(alias) == shortcode.Length && !hasSeparator {
		return "", fmt.Errorf("%w: a %d-character alias needs a - or _ so it cannot clash with generated codes",
			ErrInvalidAlias, shortcode.Length)
	}
	if reserved[strings.ToLower(alias)] {
		return "", fmt.Errorf("%w: %q is reserved", ErrInvalidAlias, alias)
	}

	return alias, nil
}

func isSeparator(c byte) bool { return c == '-' || c == '_' }
