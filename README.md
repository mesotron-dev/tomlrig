tomlrig

Status: Pre-Alpha implementation in progress toward v0.1.0.

tomlrig parses a deliberately small, fail-closed subset of TOML v1.0.0 into typed Go (>= 1.23) values without external dependencies or struct-tag reflection.

* Supported: # comments, [section] and dotted bare-key tables, basic ("...") and literal ('...') strings with lazy ~ path expansion, decimal int64 values with _ separators, booleans, and 1D string arrays. Call [Document.VerifyExhausted] after reading expected fields to reject unknown tables or keys, missing required fields, and type mismatches with deterministic source:line errors.
* Rejected: arrays of tables, inline tables, multiline strings, floats, non-decimal integers, datetimes, and unconsumed tables or keys.

License

Licensed under the Apache License, Version 2.0. See LICENSE and NOTICE.
