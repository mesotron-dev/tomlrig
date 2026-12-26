// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Section reads typed values from a single TOML table within a [Document],
// marking accessed keys consumed and recording [*ValidationError] entries for
// [Document.VerifyExhausted]. Like [Document], a Section is not safe for
// concurrent use across goroutines.
type Section struct {
	doc  *Document
	tbl  *table
	name string
}

// Has reports whether key is present in s without marking it consumed.
func (s Section) Has(key string) bool {
	if s.tbl == nil {
		return false
	}
	_, ok := s.tbl.entries[key]
	return ok
}

func (s Section) lookup(key string, want kind, typeLabel string) (*entry, bool) {
	if s.tbl == nil {
		return nil, false
	}
	ent, ok := s.tbl.entries[key]
	if !ok {
		return nil, false
	}
	ent.consumed = true
	if ent.kind != want {
		s.doc.recordErr(ent.line, key, s.name, KindTypeMismatch, "expected "+typeLabel, ErrTypeMismatch)
		return nil, false
	}
	return ent, true
}

// Str returns the string value for key, or fallback if key is omitted.
// If key holds a non-string value, Str records an [ErrTypeMismatch] validation
// error and returns fallback.
func (s Section) Str(key, fallback string) string {
	val, _ := s.str(key, fallback)
	return val
}

func (s Section) str(key, fallback string) (string, int) {
	if ent, ok := s.lookup(key, kindStr, "string"); ok {
		return ent.strVal, ent.line
	}
	return fallback, 0
}

// RequiredStr returns the non-empty string value for key. If key is missing,
// not a string, or contains only whitespace, RequiredStr records a validation
// error ([ErrMissingRequired] or [ErrTypeMismatch]) and returns "".
func (s Section) RequiredStr(key string) string {
	val, _ := s.requiredStr(key)
	return val
}

func (s Section) requiredStr(key string) (string, int) {
	var ent *entry
	if s.tbl != nil {
		ent = s.tbl.entries[key]
	}
	if ent == nil {
		s.doc.recordErr(0, key, s.name, KindMissingRequired, "required non-empty string missing", ErrMissingRequired)
		return "", 0
	}
	ent.consumed = true
	if ent.kind != kindStr {
		s.doc.recordErr(ent.line, key, s.name, KindTypeMismatch, "expected string", ErrTypeMismatch)
		return "", 0
	}
	if strings.TrimSpace(ent.strVal) == "" {
		s.doc.recordErr(ent.line, key, s.name, KindEmptyRequired, "required non-empty string is empty", ErrMissingRequired)
		return "", 0
	}
	return ent.strVal, ent.line
}

// Path reads key via [Section.Str] using fallback, expands a leading "~" or
// "~/", and cleans the result with [filepath.Clean]. An empty value returns ""
// without cleaning. If home-directory resolution fails, Path records an
// [ErrHomeDir] validation error and returns "".
func (s Section) Path(key, fallback string) string {
	val, line := s.str(key, fallback)
	if val == "" {
		return ""
	}
	return s.expandPath(line, key, val)
}

// RequiredPath reads key via [Section.RequiredStr], expands a leading "~" or
// "~/", and cleans the result with [filepath.Clean].
func (s Section) RequiredPath(key string) string {
	val, line := s.requiredStr(key)
	if val == "" {
		return ""
	}
	return s.expandPath(line, key, val)
}

func (s Section) expandPath(line int, key, val string) string {
	rest, hasSlash := strings.CutPrefix(val, "~/")
	if val != "~" && !hasSlash {
		return filepath.Clean(val)
	}
	home := s.doc.home
	if s.doc.homeFn != nil {
		var err error
		home, err = s.doc.homeFn()
		if err != nil {
			s.doc.recordErr(
				line,
				key,
				s.name,
				KindHomeDir,
				fmt.Sprintf("resolve home dir: %v", err),
				fmt.Errorf("%w: %w", ErrHomeDir, err),
			)
			return ""
		}
	}
	if !hasSlash {
		return filepath.Clean(home)
	}
	return filepath.Clean(filepath.Join(home, rest))
}

// Bool returns the boolean value for key, or fallback if key is omitted.
// If key holds a non-boolean value, Bool records an [ErrTypeMismatch]
// validation error and returns fallback.
func (s Section) Bool(key string, fallback bool) bool {
	if ent, ok := s.lookup(key, kindBool, "boolean"); ok {
		return ent.boolVal
	}
	return fallback
}

// Int returns the int64 value for key, or fallback if key is omitted.
// If key holds a non-integer value, Int records an [ErrTypeMismatch]
// validation error and returns fallback.
func (s Section) Int(key string, fallback int64) int64 {
	if ent, ok := s.lookup(key, kindInt, "integer"); ok {
		return ent.intVal
	}
	return fallback
}

// StrSlice returns a copy of the string slice for key, or a copy of fallback
// if key is omitted. If key holds a non-array value, StrSlice records an
// [ErrTypeMismatch] validation error and returns a copy of fallback.
func (s Section) StrSlice(key string, fallback []string) []string {
	if ent, ok := s.lookup(key, kindStrSlice, "string array"); ok {
		return slices.Clone(ent.sliceVal)
	}
	return slices.Clone(fallback)
}
