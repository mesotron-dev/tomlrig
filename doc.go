// SPDX-License-Identifier: Apache-2.0

// Package tomlrig parses a deliberately small, fail-closed subset of TOML
// v1.0.0 into typed values without struct-tag reflection.
//
// Any construct outside the supported subset, unknown key, or type mismatch is
// reported as an error rather than ignored.
//
// Supported: comments, [section] and dotted bare-key tables, basic and literal
// strings (with optional lazy '~' home expansion via [Section.Path] and
// [Section.RequiredPath]), decimal int64 values with '_' digit separators,
// booleans, and one-dimensional arrays of strings.
//
// Everything else is rejected: arrays of tables, inline tables, multiline
// strings, floats, non-decimal integers, and datetimes. Every accepted document
// is valid TOML v1.0.0.
//
// Call [Document.VerifyExhausted] after reading expected fields to reject
// unknown tables or keys, missing required fields, and type mismatches with
// deterministic source:line errors.
package tomlrig
