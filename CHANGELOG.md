# Changelog

All notable changes to `tomlrig` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-28

### Added

- Conformance fixture corpus (`testdata/valid/`, `testdata/invalid_syntax/`) and ingress test suite verifying `Open`, `OpenFS` (`(*os.Root).FS()`, `embed.FS`, `fstest.MapFS`), chunked `testing/iotest` readers, and concurrent `io.Pipe` streams.
- `OpenFS(fsys, name, opts...)` for `io/fs` ingress (including confined `(*os.Root).FS()`, `embed.FS`, and `fstest.MapFS`).
- `Decode[T](doc, fn)` to assemble typed configuration structs while enforcing `Document.VerifyExhausted()`.
- `DefaultSource` (`"<stream>"`) assigned by `Parse` when `source` is empty or whitespace-only.
- `Option` and `WithMaxBytes(n int64)` to override `DefaultMaxBytes` per call, failing closed prior to I/O on `n <= 0` and guarding `math.MaxInt64` overflow.
- `ErrConfig` root sentinel matched by `*ParseError.Is`, `*ValidationError.Is`, invalid options, and `Decode` nil-argument errors via `errors.Is`.
- `ValidationKind.String()` for machine-readable diagnostic classification labels.
- Non-consuming inspection methods `Document.Source()`, `Document.Tables()`, `Table.Name()`, `Table.Len()`, and `Table.Keys()`.
- Symmetric required accessors `Table.RequiredBool()`, `Table.RequiredInt()`, and `Table.RequiredStrSlice()`.

### Changed

- Renamed `Section` to `Table` (`section.go` -> `table.go`) and split `tomlrig.go` into `open.go` and `document.go`.
- Renamed `MaxConfigBytes` to untyped `DefaultMaxBytes` (`1 << 20`).
- Simplified `Parse` to `Parse(source string, r io.Reader, opts ...Option)` and updated `Open` to accept `opts ...Option`.
- Replaced per-table hash maps with pre-sorted contiguous `[]tableSlot` and `[]entry` arena slices, pre-sized buffers, direct binary search, guarded shift-based insertion sort, `strings.IndexByte` header whitespace checks, and byte-loop `trimWS`.

### Removed

- Implicit home-directory coupling and tilde (`~`) path expansion: `ParseWithHomeFunc`, `Path`, `RequiredPath`, `ErrHomeDir`, and `KindHomeDir`.

### Fixed

- `Document.Table("")` now returns `false` without marking the root table consumed.
- `Document.Subtables("")` now returns sorted top-level explicit table names instead of `nil`.

## [0.1.0] - 2026-12-26

### Added

- Fail-closed TOML v1.0.0 subset parser (`Open`, `Parse`, `ParseWithHomeFunc`) targeting Go 1.27+ with zero external dependencies.
- `Document` and `Section` typed accessors (`Root`, `Table`, `Subtables`, `Has`, `Str`, `RequiredStr`, `Path`, `RequiredPath`, `Bool`, `Int`, `StrSlice`) with defensive slice cloning and lazy `~` / `~/` path expansion.
- Deterministic table and key consumption checking via `Document.VerifyExhausted`.
- Structured error types (`*ParseError`, `*ValidationError`, `ValidationKind`) and exported sentinel errors (`ErrTooLarge`, `ErrSyntax`, `ErrTypeMismatch`, `ErrMissingRequired`, `ErrHomeDir`, `ErrUnknownTable`, `ErrUnknownKey`) compatible with `errors.Is`, `errors.As`, and `errors.AsType`.
- `MaxConfigBytes` (1 MiB) ingress cap via `io.LimitReader`, full-document UTF-8 validation, rejection of raw control characters, non-TOML string escapes, leading-zero integer literals, duplicate keys, duplicate table headers, key/table name collisions, and unconsumed tables and keys.
- Table-driven unit tests, internal white-box tests, `testdata/` integration fixtures, `FuzzParse` fuzz target, and `BenchmarkParseAndBind` / `BenchmarkParseAndBindSubtables` benchmarks.

## [0.0.1] - 2026-12-21

### Added

- Initialize tomlrig (`github.com/mesotron-dev/tomlrig`).
- Added LICENSE, NOTICE, scm settings, and docs.

[Unreleased]: https://github.com/mesotron-dev/tomlrig/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/mesotron-dev/tomlrig/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/mesotron-dev/tomlrig/compare/v0.0.1...v0.1.0
[0.0.1]: https://github.com/mesotron-dev/tomlrig/releases/tag/v0.0.1
