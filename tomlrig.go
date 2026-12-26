// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"errors"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// MaxConfigBytes is the maximum configuration size (1 MiB) accepted by
// [Open], [Parse], and [ParseWithHomeFunc].
const MaxConfigBytes = 1 << 20

type kind uint8

const (
	kindStr kind = iota + 1
	kindBool
	kindInt
	kindStrSlice
)

type entry struct {
	strVal   string
	sliceVal []string
	line     int
	intVal   int64
	kind     kind
	boolVal  bool
	consumed bool
}

type table struct {
	entries  map[string]*entry
	line     int
	explicit bool
	consumed bool
}

// Document represents a parsed TOML configuration and tracks which tables and
// keys have been accessed.
//
// A Document mutates internal consumption and error state as tables and keys
// are read; it is not safe for concurrent use across goroutines without
// external synchronization.
type Document struct {
	source string
	home   string
	homeFn func() (string, error)
	tables map[string]*table // "" is the root table
	errs   []error
}

// Open reads and parses the TOML file at path without directory confinement.
// Use Open only for paths explicitly trusted by the caller (such as a CLI flag
// or fixed system path); when opening relative or untrusted filenames within a
// directory tree, open the file through [os.Root] and pass it to [Parse].
//
// Filesystem open errors are returned directly, and read errors are wrapped
// with path; neither matches [ErrSyntax] or [ErrTooLarge]. Syntax and
// size-limit errors return [*ParseError]. Home directory resolution via
// [os.UserHomeDir] is deferred until a path value beginning with "~" or "~/"
// is accessed.
func Open(path string) (*Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	// Read-only file descriptor; close error does not affect already-read bytes.
	defer f.Close()
	return parse(path, "", os.UserHomeDir, f)
}

// Parse reads and parses TOML configuration from r, using source in error
// messages and home to expand leading "~" or "~/" path segments. If home is
// empty, [os.UserHomeDir] is called lazily when needed.
//
// Syntax and size-limit failures return [*ParseError]; underlying read errors
// from r are wrapped with source and do not match [ErrSyntax] or [ErrTooLarge].
func Parse(source, home string, r io.Reader) (*Document, error) {
	var fn func() (string, error)
	if home == "" {
		fn = os.UserHomeDir
	}
	return parse(source, home, fn, r)
}

// ParseWithHomeFunc is like [Parse] but uses homeFn to resolve leading "~" or
// "~/" path segments. If homeFn is nil, [os.UserHomeDir] is used.
func ParseWithHomeFunc(source string, homeFn func() (string, error), r io.Reader) (*Document, error) {
	if homeFn == nil {
		homeFn = os.UserHomeDir
	}
	return parse(source, "", homeFn, r)
}

// Root returns the [Section] for top-level keys outside any table header.
func (d *Document) Root() Section {
	return Section{doc: d, tbl: d.tables[""], name: ""}
}

// Table returns the [Section] for the named table and marks it consumed.
// The boolean result reports whether an explicit [name] header exists in d;
// defining [parent.child] does not implicitly create [parent].
func (d *Document) Table(name string) (Section, bool) {
	tbl, ok := d.tables[name]
	if !ok {
		return Section{doc: d, name: name}, false
	}
	tbl.consumed = true
	return Section{doc: d, tbl: tbl, name: name}, true
}

// Subtables returns the sorted names of direct child tables under prefix
// (for example, "profiles" yields ["local", "oss"]), whether or not an
// explicit [prefix] table exists. If [prefix] exists, it is marked consumed;
// child tables remain unconsumed until accessed via [Document.Table].
func (d *Document) Subtables(prefix string) []string {
	if parent, ok := d.tables[prefix]; ok {
		parent.consumed = true
	}
	want := prefix + "."
	var names []string
	for k := range d.tables {
		if sub, ok := strings.CutPrefix(k, want); ok && !strings.Contains(sub, ".") {
			names = append(names, sub)
		}
	}
	slices.Sort(names)
	return names
}

// VerifyExhausted returns all [*ValidationError] failures recorded by
// [Section] accessors along with errors for any unconsumed explicit tables or
// unconsumed keys, ordered deterministically and combined with [errors.Join].
func (d *Document) VerifyExhausted() error {
	if !d.hasUnconsumed() {
		return errors.Join(d.errs...)
	}
	errs := d.errs[:len(d.errs):len(d.errs)]
	for _, tblName := range slices.Sorted(maps.Keys(d.tables)) {
		tbl := d.tables[tblName]
		if tbl.explicit && !tbl.consumed {
			errs = append(errs, &ValidationError{
				Source:  d.source,
				Scope:   tblName,
				Message: "unknown configuration table",
				Err:     ErrUnknownTable,
				Line:    tbl.line,
				Kind:    KindUnknownTable,
			})
			continue
		}
		for _, key := range slices.Sorted(maps.Keys(tbl.entries)) {
			ent := tbl.entries[key]
			if !ent.consumed {
				scope := key
				if tblName != "" {
					scope = tblName + "." + key
				}
				errs = append(errs, &ValidationError{
					Source:  d.source,
					Scope:   scope,
					Message: "unknown configuration key",
					Err:     ErrUnknownKey,
					Line:    ent.line,
					Kind:    KindUnknownKey,
				})
			}
		}
	}
	return errors.Join(errs...)
}

func (d *Document) hasUnconsumed() bool {
	for _, tbl := range d.tables {
		if tbl.explicit && !tbl.consumed {
			return true
		}
		for _, ent := range tbl.entries {
			if !ent.consumed {
				return true
			}
		}
	}
	return false
}

func (d *Document) recordErr(line int, key, tbl string, vKind ValidationKind, msg string, err error) {
	scope := key
	if tbl != "" {
		scope = tbl + "." + key
	}
	d.errs = append(d.errs, &ValidationError{
		Source:  d.source,
		Scope:   scope,
		Message: msg,
		Err:     err,
		Line:    line,
		Kind:    vKind,
	})
}
