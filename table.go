// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"slices"
	"strings"
)

// Table reads typed values from a single TOML table within a [Document],
// marking accessed keys consumed and recording [*ValidationError] entries for
// [Document.VerifyExhausted]. Like [Document], a Table is not safe for
// concurrent use across goroutines.
type Table struct {
	name string
	doc  *Document
	tbl  *tableSlot
}

// Name returns "" for [Document.Root] or the normalized header name for a
// named table.
func (t Table) Name() string {
	return t.name
}

// Len returns the number of key-value entries in t.
func (t Table) Len() int {
	if t.tbl == nil {
		return 0
	}
	return len(t.tbl.entries)
}

// Has reports whether key is present in t without marking it consumed.
func (t Table) Has(key string) bool {
	return t.findEntry(key) != nil
}

// Keys returns the sorted bare keys in t without marking them consumed.
func (t Table) Keys() []string {
	if t.tbl == nil || len(t.tbl.entries) == 0 {
		return nil
	}
	keys := make([]string, len(t.tbl.entries))
	for i := range t.tbl.entries {
		keys[i] = t.tbl.entries[i].key
	}
	return keys
}

func (t Table) findEntry(key string) *entry {
	if t.tbl == nil {
		return nil
	}
	return searchEntries(t.tbl.entries, key)
}

func (t Table) lookup(key string, want kind, typeLabel string) (*entry, bool) {
	ent := t.findEntry(key)
	if ent == nil {
		return nil, false
	}
	ent.consumed = true
	if ent.kind != want {
		t.recordErr(ent.line, key, KindTypeMismatch, "expected "+typeLabel, ErrTypeMismatch)
		return nil, false
	}
	return ent, true
}

func (t Table) requireLookup(key string, want kind, typeLabel string) (*entry, bool) {
	ent := t.findEntry(key)
	if ent == nil {
		t.recordErr(0, key, KindMissingRequired, "required "+typeLabel+" missing", ErrMissingRequired)
		return nil, false
	}
	ent.consumed = true
	if ent.kind != want {
		t.recordErr(ent.line, key, KindTypeMismatch, "expected "+typeLabel, ErrTypeMismatch)
		return nil, false
	}
	return ent, true
}

func (t Table) recordErr(line int, key string, vKind ValidationKind, msg string, err error) {
	if t.doc == nil {
		return
	}
	scope := key
	if t.name != "" {
		scope = t.name + "." + key
	}
	t.doc.recordErr(line, scope, vKind, msg, err)
}

// Str returns the string value for key, or fallback if key is omitted.
// If key holds a non-string value, Str records an [ErrTypeMismatch] validation
// error and returns fallback.
func (t Table) Str(key, fallback string) string {
	if ent, ok := t.lookup(key, kindStr, "string"); ok {
		return ent.strVal
	}
	return fallback
}

// RequiredStr returns the non-empty string value for key. If key is missing,
// not a string, or contains only whitespace, RequiredStr records a validation
// error ([ErrMissingRequired] or [ErrTypeMismatch]) and returns "".
func (t Table) RequiredStr(key string) string {
	ent := t.findEntry(key)
	if ent == nil {
		t.recordErr(0, key, KindMissingRequired, "required non-empty string missing", ErrMissingRequired)
		return ""
	}
	ent.consumed = true
	if ent.kind != kindStr {
		t.recordErr(ent.line, key, KindTypeMismatch, "expected string", ErrTypeMismatch)
		return ""
	}
	if strings.TrimSpace(ent.strVal) == "" {
		t.recordErr(ent.line, key, KindEmptyRequired, "required non-empty string is empty", ErrMissingRequired)
		return ""
	}
	return ent.strVal
}

// Bool returns the boolean value for key, or fallback if key is omitted.
// If key holds a non-boolean value, Bool records an [ErrTypeMismatch]
// validation error and returns fallback.
func (t Table) Bool(key string, fallback bool) bool {
	if ent, ok := t.lookup(key, kindBool, "boolean"); ok {
		return ent.boolVal
	}
	return fallback
}

// RequiredBool returns the boolean value for key. If key is missing or not a
// boolean, RequiredBool records a validation error ([ErrMissingRequired] or
// [ErrTypeMismatch]) and returns false.
func (t Table) RequiredBool(key string) bool {
	if ent, ok := t.requireLookup(key, kindBool, "boolean"); ok {
		return ent.boolVal
	}
	return false
}

// Int returns the int64 value for key, or fallback if key is omitted.
// If key holds a non-integer value, Int records an [ErrTypeMismatch]
// validation error and returns fallback.
func (t Table) Int(key string, fallback int64) int64 {
	if ent, ok := t.lookup(key, kindInt, "integer"); ok {
		return ent.intVal
	}
	return fallback
}

// RequiredInt returns the int64 value for key. If key is missing or not an
// integer, RequiredInt records a validation error ([ErrMissingRequired] or
// [ErrTypeMismatch]) and returns 0.
func (t Table) RequiredInt(key string) int64 {
	if ent, ok := t.requireLookup(key, kindInt, "integer"); ok {
		return ent.intVal
	}
	return 0
}

// StrSlice returns a copy of the string slice for key, or a copy of fallback
// if key is omitted. If key holds a non-array value, StrSlice records an
// [ErrTypeMismatch] validation error and returns a copy of fallback.
func (t Table) StrSlice(key string, fallback []string) []string {
	if ent, ok := t.lookup(key, kindStrSlice, "string array"); ok {
		return slices.Clone(ent.sliceVal)
	}
	return slices.Clone(fallback)
}

// RequiredStrSlice returns a copy of the string slice for key (including an
// explicit empty array []). If key is missing or not a string array,
// RequiredStrSlice records a validation error ([ErrMissingRequired] or
// [ErrTypeMismatch]) and returns nil.
func (t Table) RequiredStrSlice(key string) []string {
	if ent, ok := t.requireLookup(key, kindStrSlice, "string array"); ok {
		return slices.Clone(ent.sliceVal)
	}
	return nil
}
