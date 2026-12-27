// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"errors"
	"fmt"
)

var (
	// ErrConfig matches any configuration option, [Decode] argument,
	// [*ParseError], or [*ValidationError] failure returned by tomlrig via
	// [errors.Is], distinguishing configuration failures from underlying I/O
	// or filesystem errors.
	ErrConfig = errors.New("configuration error")

	// ErrTooLarge indicates that a configuration input exceeds [DefaultMaxBytes]
	// or the limit configured via [WithMaxBytes].
	ErrTooLarge = errors.New("configuration exceeds maximum size")

	// ErrSyntax indicates invalid UTF-8 or invalid/unsupported TOML v1.0.0 syntax.
	ErrSyntax = errors.New("invalid TOML syntax")

	// ErrTypeMismatch indicates that a key's TOML value does not match the requested Go type.
	ErrTypeMismatch = errors.New("configuration value type mismatch")

	// ErrMissingRequired indicates that a required key is absent or, for strings, whitespace-only.
	ErrMissingRequired = errors.New("missing required configuration value")

	// ErrUnknownTable indicates an explicit [table] header that was never consumed.
	ErrUnknownTable = errors.New("unknown configuration table")

	// ErrUnknownKey indicates a configuration key that was never consumed.
	ErrUnknownKey = errors.New("unknown configuration key")
)

// ParseError describes a syntax or size-limit error encountered while parsing
// a TOML configuration stream. Callers can match [ErrConfig], [ErrSyntax], or
// [ErrTooLarge] with [errors.Is] or inspect location fields with [errors.As]
// or [errors.AsType].
//
// Underlying filesystem or [io.Reader] I/O errors are returned directly (or
// wrapped with the source name) rather than as a *ParseError.
type ParseError struct {
	Source  string // Effective source name from [Open], [OpenFS], or [Parse] ([DefaultSource] if blank).
	Key     string // Bare key name when parsing a key's value failed, or "".
	Message string // Human-readable failure detail.
	Err     error  // Wrapped sentinel ([ErrSyntax] or [ErrTooLarge]).
	Line    int    // 1-based line number, or 0 for document-level errors.
}

// Error formats the parse failure with its source name and optional line and key.
func (e *ParseError) Error() string {
	if e.Line == 0 {
		return fmt.Sprintf("%s: %s", e.Source, e.Message)
	}
	if e.Key != "" {
		return fmt.Sprintf("%s:%d (%s): %s", e.Source, e.Line, e.Key, e.Message)
	}
	return fmt.Sprintf("%s:%d: %s", e.Source, e.Line, e.Message)
}

// Is reports whether target is [ErrConfig].
func (e *ParseError) Is(target error) bool {
	return target == ErrConfig
}

// Unwrap returns the underlying sentinel error ([ErrSyntax] or [ErrTooLarge]).
func (e *ParseError) Unwrap() error {
	return e.Err
}

// ValidationKind classifies a configuration validation or consumption failure
// reported by [Document.VerifyExhausted].
type ValidationKind uint8

const (
	// KindTypeMismatch indicates a key whose value does not match the requested type.
	KindTypeMismatch ValidationKind = iota + 1
	// KindMissingRequired indicates a required key that is absent.
	KindMissingRequired
	// KindEmptyRequired indicates a required string key that is empty or whitespace-only.
	KindEmptyRequired
	// KindUnknownTable indicates an explicit [table] header that was never consumed.
	KindUnknownTable
	// KindUnknownKey indicates a key that was never consumed.
	KindUnknownKey
)

var validationKindNames = [...]string{
	KindTypeMismatch:    "type_mismatch",
	KindMissingRequired: "missing_required",
	KindEmptyRequired:   "empty_required",
	KindUnknownTable:    "unknown_table",
	KindUnknownKey:      "unknown_key",
}

// String returns a machine-readable label for k.
func (k ValidationKind) String() string {
	if int(k) < len(validationKindNames) && validationKindNames[k] != "" {
		return validationKindNames[k]
	}
	return fmt.Sprintf("ValidationKind(%d)", k)
}

// ValidationError describes a single validation or consumption failure within
// a [Document]. [Document.VerifyExhausted] joins all ValidationError values in
// deterministic order via [errors.Join]; callers can match [ErrConfig] or
// category sentinels with [errors.Is], or extract structured fields with
// [errors.As] or [errors.AsType].
type ValidationError struct {
	Source  string         // Effective source name from [Open], [OpenFS], or [Parse] ([DefaultSource] if blank).
	Scope   string         // Key, table, or "table.key" identifier.
	Message string         // Human-readable failure detail.
	Err     error          // Wrapped sentinel.
	Line    int            // 1-based line number, or 0 when reporting an absent required key.
	Kind    ValidationKind // Programmatic failure category.
}

// Error formats the validation failure with its source name, scope, and optional line number.
func (e *ValidationError) Error() string {
	switch e.Kind {
	case KindUnknownTable:
		return fmt.Sprintf("%s:%d: unknown configuration table [%s]", e.Source, e.Line, e.Scope)
	case KindUnknownKey:
		return fmt.Sprintf("%s:%d: unknown configuration key %q", e.Source, e.Line, e.Scope)
	default:
		if e.Line > 0 {
			return fmt.Sprintf("%s:%d (%s): %s", e.Source, e.Line, e.Scope, e.Message)
		}
		return fmt.Sprintf("%s (%s): %s", e.Source, e.Scope, e.Message)
	}
}

// Is reports whether target is [ErrConfig].
func (e *ValidationError) Is(target error) bool {
	return target == ErrConfig
}

// Unwrap returns the wrapped sentinel error.
func (e *ValidationError) Unwrap() error {
	return e.Err
}
