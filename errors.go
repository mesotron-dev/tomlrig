// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"errors"
	"fmt"
)

var (
	// ErrTooLarge indicates that a configuration input exceeds [MaxConfigBytes].
	ErrTooLarge = errors.New("configuration exceeds maximum size")

	// ErrSyntax indicates invalid UTF-8 or invalid/unsupported TOML v1.0.0 syntax.
	ErrSyntax = errors.New("invalid TOML syntax")

	// ErrTypeMismatch indicates that a key's TOML value does not match the requested Go type.
	ErrTypeMismatch = errors.New("configuration value type mismatch")

	// ErrMissingRequired indicates that a required key is absent or whitespace-only.
	ErrMissingRequired = errors.New("missing required configuration value")

	// ErrHomeDir indicates that expanding a leading "~" or "~/" path failed to resolve the home directory.
	ErrHomeDir = errors.New("resolve home directory")

	// ErrUnknownTable indicates an explicit [table] header that was never consumed.
	ErrUnknownTable = errors.New("unknown configuration table")

	// ErrUnknownKey indicates a configuration key that was never consumed.
	ErrUnknownKey = errors.New("unknown configuration key")
)

// ParseError describes a syntax or size-limit error encountered while parsing
// a TOML configuration stream. Callers can match [ErrSyntax] or [ErrTooLarge]
// with [errors.Is] or inspect location fields with [errors.As] or
// [errors.AsType].
//
// Underlying filesystem or [io.Reader] I/O errors are returned directly (or
// wrapped with the source name) rather than as a *ParseError.
type ParseError struct {
	Source  string // Configuration source name passed to [Open], [Parse], or [ParseWithHomeFunc].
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
	// KindHomeDir indicates a failure resolving "~" or "~/" via the home-directory function.
	KindHomeDir
	// KindUnknownTable indicates an explicit [table] header that was never consumed.
	KindUnknownTable
	// KindUnknownKey indicates a key that was never consumed.
	KindUnknownKey
)

// ValidationError describes a single validation or consumption failure within
// a [Document]. [Document.VerifyExhausted] joins all ValidationError values in
// deterministic order via [errors.Join]; callers can match categories with
// [errors.Is] or extract structured fields with [errors.As] or [errors.AsType].
type ValidationError struct {
	Source  string         // Configuration source name passed to [Open], [Parse], or [ParseWithHomeFunc].
	Scope   string         // Key, table, or "table.key" identifier.
	Message string         // Human-readable failure detail.
	Err     error          // Wrapped sentinel (and underlying cause for [KindHomeDir]).
	Line    int            // 1-based line number, or 0 when expanding a fallback path or reporting an absent required key.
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

// Unwrap returns the wrapped sentinel error (and underlying cause for [KindHomeDir]).
func (e *ValidationError) Unwrap() error {
	return e.Err
}
