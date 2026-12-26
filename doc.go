// SPDX-License-Identifier: Apache-2.0

// Package tomlrig parses a strict subset of TOML v1.0.0 for application
// configuration without external dependencies or struct-tag reflection.
//
// Supported constructs are comments (#), [table] and dotted [parent.child]
// headers, bare keys (ASCII letters, digits, '_', and '-'), basic ("...") and
// literal ('...') single-line strings, booleans, 64-bit signed decimal
// integers with optional '_' digit separators, and single- or multi-line
// string arrays. Duplicate keys, duplicate table headers, and key/table name
// collisions are rejected.
//
// Callers read typed values through [Document] and [Section] accessors and
// finish by calling [Document.VerifyExhausted] to report any type mismatches,
// missing required values, home-directory expansion errors, or unconsumed
// tables and keys. Syntax and size-limit failures return [*ParseError] values
// matching [ErrSyntax] or [ErrTooLarge] via [errors.Is] (and inspectable via
// [errors.As] or [errors.AsType]), while underlying filesystem or [io.Reader]
// I/O errors are returned without [*ParseError]. Validation failures return
// joined [*ValidationError] values matching [ErrTypeMismatch],
// [ErrMissingRequired], [ErrHomeDir], [ErrUnknownTable], or [ErrUnknownKey].
//
// Defining a dotted table such as [profiles.prod] does not implicitly create
// its parent [profiles] for [Document.Table], though [Document.Subtables]
// still discovers "prod" under "profiles". Neither [Document] nor [Section] is
// safe for concurrent use across goroutines without external synchronization.
package tomlrig
