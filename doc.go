// SPDX-License-Identifier: Apache-2.0

// Package tomlrig parses a strict subset of TOML v1.0.0 for application
// configuration without external dependencies or struct-tag reflection.
//
// Supported constructs are comments (#), [table] and dotted [parent.child]
// headers, bare keys (ASCII letters, digits, '_', and '-'), basic ("...") and
// literal ('...') single-line strings, booleans, 64-bit signed decimal
// integers with optional '_' digit separators, and single- or multi-line
// string arrays. Duplicate keys, duplicate table headers, and key/table name
// collisions are rejected. Input streams are capped at [DefaultMaxBytes]
// (1 MiB) unless overridden with [WithMaxBytes].
//
// Callers load configurations through [Open], [OpenFS] (supporting confined
// (*[os.Root]).FS() trees and [embed.FS]), or [Parse] (which assigns
// [DefaultSource] when given a blank source label). Typed values are read via
// [Document] and [Table] accessors, and callers finish with [Decode] or
// [Document.VerifyExhausted] to report any type mismatches, missing required
// values, or unconsumed tables and keys.
//
// Option errors, [Decode] nil-argument errors, [*ParseError], and
// [*ValidationError] match [ErrConfig] via [errors.Is], distinguishing
// configuration failures from underlying [io/fs.FS], filesystem, or
// [io.Reader] I/O errors. Specific failure categories match [ErrSyntax],
// [ErrTooLarge], [ErrTypeMismatch], [ErrMissingRequired], [ErrUnknownTable],
// or [ErrUnknownKey] and can be inspected via [errors.As] or [errors.AsType].
//
// Defining a dotted table such as [profiles.prod] does not implicitly create
// its parent [profiles] for [Document.Table], though [Document.Subtables]
// still discovers "prod" under "profiles". Neither [Document] nor [Table] is
// safe for concurrent use across goroutines without external synchronization.
package tomlrig
