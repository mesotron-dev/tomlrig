# Changelog

All notable changes to `tomlrig` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

[Unreleased]: https://github.com/mesotron-dev/tomlrig/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/mesotron-dev/tomlrig/compare/v0.0.1...v0.1.0
[0.0.1]: https://github.com/mesotron-dev/tomlrig/releases/tag/v0.0.1
