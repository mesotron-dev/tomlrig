# tomlrig

[![ci](https://github.com/mesotron-dev/tomlrig/actions/workflows/ci.yml/badge.svg?branch=trunk)](https://github.com/mesotron-dev/tomlrig/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mesotron-dev/tomlrig.svg)](https://pkg.go.dev/github.com/mesotron-dev/tomlrig)

`tomlrig` parses a strict, fail-closed subset of TOML v1.0.0 into typed Go 1.27+ values with zero external dependencies and no struct-tag reflection.

## Installation

```shell
go get github.com/mesotron-dev/tomlrig@v0.1.0
```

## Overview

- **Supported subset:** `#` comments, `[table]` and dotted `[parent.child]` bare-key table headers, bare keys (`A-Z`, `a-z`, `0-9`, `_`, `-`), single-line basic (`"..."`) and literal (`'...'`) strings, lazy `~` and `~/` path expansion, booleans (`true`, `false`), signed 64-bit decimal integers with optional `_` separators between digits, and single- or multi-line string arrays.
- **Rejected by design:** inputs exceeding `MaxConfigBytes` (1 MiB), invalid UTF-8, duplicate keys, duplicate table headers, key/table name collisions, arrays of tables (`[[items]]`), inline tables, dotted key assignments, multiline strings (`"""` / `'''`), floats, hex/octal/binary integers, leading-zero integers, non-TOML string escapes, raw control characters, datetimes, and unconsumed tables or keys.
- **Programmatic diagnostics:** syntax and size-limit failures return `*tomlrig.ParseError` (matching `ErrSyntax` or `ErrTooLarge` via `errors.Is`, and inspectable via `errors.As` or `errors.AsType`; underlying filesystem or `io.Reader` I/O errors are returned without `*ParseError`), and `Document.VerifyExhausted` joins all `*tomlrig.ValidationError` items in deterministic order (matching `ErrTypeMismatch`, `ErrMissingRequired`, `ErrHomeDir`, `ErrUnknownTable`, or `ErrUnknownKey`).

## Usage

When loading relative or untrusted paths inside a directory, open the file through `os.Root` and pass the handle to `tomlrig.Parse`. Reserve `tomlrig.Open` for fixed or caller-trusted paths such as explicit CLI flags.

```go
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/mesotron-dev/tomlrig"
)

func loadConfig(configDir string) error {
	rootDir, err := os.OpenRoot(configDir)
	if err != nil {
		return err
	}
	defer rootDir.Close()

	f, err := rootDir.Open("service.toml")
	if err != nil {
		return err
	}
	defer f.Close()

	doc, err := tomlrig.Parse("service.toml", "", f)
	if err != nil {
		return err
	}

	root := doc.Root()
	service := root.RequiredStr("service")
	port := root.Int("listen_port", 8080)

	var dataDir string
	if storage, ok := doc.Table("storage"); ok {
		dataDir = storage.RequiredPath("data_dir")
	}

	if err := doc.VerifyExhausted(); err != nil {
		if errors.Is(err, tomlrig.ErrUnknownKey) {
			return fmt.Errorf("rejected unknown key in config: %w", err)
		}
		return err
	}

	fmt.Printf("service=%s port=%d data_dir=%s\n", service, port, dataDir)
	return nil
}
```

## Semantics & Concurrency Notes

- **Explicit table headers:** Defining `[profiles.prod]` does not implicitly create `[profiles]` for `Document.Table("profiles")`, though `Document.Subtables("profiles")` still returns `["prod"]`.
- **Single-goroutine ownership:** `Document` and `Section` mutate internal consumption and validation state as keys are read and are not safe for concurrent use across goroutines without external synchronization.

## Security & License

Report security vulnerabilities according to [SECURITY.md](SECURITY.md) (`security@mesotron.dev`).

Licensed under the Apache License, Version 2.0. See `LICENSE` and `NOTICE`.
