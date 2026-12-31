// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"errors"
	"strings"
)

type kind uint8

const (
	kindStr kind = iota + 1
	kindBool
	kindInt
	kindStrSlice
)

type entry struct {
	key      string
	strVal   string
	sliceVal []string
	line     int
	intVal   int64
	kind     kind
	boolVal  bool
	consumed bool
}

type tableSlot struct {
	name     string
	entries  []entry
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
	tables []tableSlot // tables[0] is root (""); tables[1:] are explicit, sorted by name
	errs   []error
	source string
}

// Source returns the configuration source name supplied to [Open], [OpenFS],
// or [Parse] (or [DefaultSource] when [Parse] was given a blank source).
func (d *Document) Source() string {
	return d.source
}

// Root returns the [Table] for top-level keys outside any [header].
func (d *Document) Root() Table {
	if len(d.tables) == 0 {
		return Table{doc: d}
	}
	return Table{doc: d, tbl: &d.tables[0]}
}

// Table returns the [Table] for the named explicit [header] and marks it
// consumed. The boolean result reports whether an explicit [name] header exists
// in d; defining [parent.child] does not implicitly create [parent], and
// Table("") reports false without marking the root table consumed.
//
// When the table is absent, the returned Table is empty and bound to d:
// optional accessors return their fallbacks, and Required* accessors record
// [ErrMissingRequired] scoped to name.
func (d *Document) Table(name string) (Table, bool) {
	tbl, ok := d.findExplicit(name)
	if !ok {
		return Table{name: name, doc: d}, false
	}
	tbl.consumed = true
	return Table{name: tbl.name, doc: d, tbl: tbl}, true
}

// Tables returns the sorted names of all explicit [header] tables in d without
// marking them consumed.
func (d *Document) Tables() []string {
	explicit := d.explicitTables()
	if len(explicit) == 0 {
		return nil
	}
	names := make([]string, len(explicit))
	for i := range explicit {
		names[i] = explicit[i].name
	}
	return names
}

// Subtables returns the sorted names of direct explicit child tables under
// prefix (for example, "profiles" yields ["local", "oss"]), whether or not an
// explicit [prefix] table exists. When prefix is "", Subtables returns sorted
// top-level explicit table names (those without a '.' separator).
//
// If an explicit [prefix] table exists, it is marked consumed; child tables
// remain unconsumed until accessed via [Document.Table].
func (d *Document) Subtables(prefix string) []string {
	explicit := d.explicitTables()
	if len(explicit) == 0 {
		return nil
	}
	if prefix == "" {
		var names []string
		for i := range explicit {
			if !strings.Contains(explicit[i].name, ".") {
				names = append(names, explicit[i].name)
			}
		}
		return names
	}

	if parent, ok := d.findExplicit(prefix); ok {
		parent.consumed = true
	}
	want := prefix + "."
	start, hi := 0, len(explicit)
	for start < hi {
		mid := int(uint(start+hi) >> 1)
		if explicit[mid].name < want {
			start = mid + 1
		} else {
			hi = mid
		}
	}
	var names []string
	for i := start; i < len(explicit); i++ {
		sub, hasPrefix := strings.CutPrefix(explicit[i].name, want)
		if !hasPrefix {
			break
		}
		if !strings.Contains(sub, ".") {
			names = append(names, sub)
		}
	}
	return names
}

// VerifyExhausted returns all [*ValidationError] failures recorded by [Table]
// accessors along with errors for any unconsumed explicit tables or unconsumed
// keys, ordered deterministically and combined with [errors.Join].
func (d *Document) VerifyExhausted() error {
	errs := d.errs[:len(d.errs):len(d.errs)]
	for i := range d.tables {
		tbl := &d.tables[i]
		if tbl.explicit && !tbl.consumed {
			errs = append(errs, &ValidationError{
				Source:  d.source,
				Scope:   tbl.name,
				Message: "unknown configuration table",
				Err:     ErrUnknownTable,
				Line:    tbl.line,
				Kind:    KindUnknownTable,
			})
			continue
		}
		for j := range tbl.entries {
			ent := &tbl.entries[j]
			if !ent.consumed {
				scope := ent.key
				if tbl.name != "" {
					scope = tbl.name + "." + ent.key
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

func (d *Document) explicitTables() []tableSlot {
	if len(d.tables) <= 1 {
		return nil
	}
	return d.tables[1:]
}

func (d *Document) findExplicit(name string) (*tableSlot, bool) {
	explicit := d.explicitTables()
	lo, hi := 0, len(explicit)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		n := explicit[mid].name
		if n == name {
			return &explicit[mid], true
		}
		if n < name {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return nil, false
}

func searchEntries(entries []entry, key string) *entry {
	lo, hi := 0, len(entries)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		k := entries[mid].key
		if k == key {
			return &entries[mid]
		}
		if k < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return nil
}

func (d *Document) recordErr(line int, scope string, vKind ValidationKind, msg string, err error) {
	d.errs = append(d.errs, &ValidationError{
		Source:  d.source,
		Scope:   scope,
		Message: msg,
		Err:     err,
		Line:    line,
		Kind:    vKind,
	})
}
