# tomlrig

[![ci](https://github.com/mesotron-dev/tomlrig/actions/workflows/ci.yml/badge.svg?branch=trunk)](https://github.com/mesotron-dev/tomlrig/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mesotron-dev/tomlrig.svg)](https://pkg.go.dev/github.com/mesotron-dev/tomlrig)

`tomlrig` parses a strict, fail-closed subset of TOML v1.0.0 into typed Go 1.27+ values without external dependencies or struct-tag reflection.

## Installation

```shell
go get github.com/mesotron-dev/tomlrig@v0.2.0
```

## Overview

- **Supported subset:** `#` comments, `[table]` and dotted `[parent.child]` bare-key table headers, bare keys (`A-Z`, `a-z`, `0-9`, `_`, `-`), single-line basic (`"..."`) and literal (`'...'`) strings, booleans (`true`, `false`), signed 64-bit decimal integers with optional `_` separators between digits, and single- or multi-line string arrays.
- **Rejected by design:** inputs exceeding `DefaultMaxBytes` (1 MiB, overridable via `WithMaxBytes`), invalid UTF-8, duplicate keys, duplicate table headers, key/table name collisions, tilde (`~`) path expansion, arrays of tables (`[[items]]`), inline tables, dotted key assignments, multiline strings (`"""` / `'''`), floats, hex/octal/binary integers, leading-zero integers, non-TOML string escapes, raw control characters, datetimes, and unconsumed tables or keys.
- **Programmatic diagnostics:** option errors, nil `Decode` arguments, `*tomlrig.ParseError`, and `*tomlrig.ValidationError` all match `ErrConfig` via `errors.Is` (while underlying filesystem or `io.Reader` I/O errors do not). Specific failures match `ErrSyntax`, `ErrTooLarge`, `ErrTypeMismatch`, `ErrMissingRequired`, `ErrUnknownTable`, or `ErrUnknownKey` and can be inspected via `errors.As` or `errors.AsType`.

## Usage

When loading relative or untrusted paths inside a directory, confine access with `os.OpenRoot` and pass `rootDir.FS()` to `tomlrig.OpenFS`, then bind your config struct through `tomlrig.Decode` (which enforces `Document.VerifyExhausted` automatically). Reserve `tomlrig.Open` for fixed or caller-trusted paths such as explicit CLI flags.

```go
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/mesotron-dev/tomlrig"
)

type ServiceConfig struct {
	Service string
	DataDir string
	Port    int64
}

func loadConfig(configDir string) (ServiceConfig, error) {
	rootDir, err := os.OpenRoot(configDir)
	if err != nil {
		return ServiceConfig{}, err
	}
	defer rootDir.Close()

	doc, err := tomlrig.OpenFS(rootDir.FS(), "service.toml")
	if err != nil {
		return ServiceConfig{}, err
	}

	return tomlrig.Decode(doc, func(d *tomlrig.Document) ServiceConfig {
		root := d.Root()
		cfg := ServiceConfig{
			Service: root.RequiredStr("service"),
			Port:    root.Int("listen_port", 8080),
		}
		if storage, ok := d.Table("storage"); ok {
			cfg.DataDir = storage.RequiredStr("data_dir")
		}
		return cfg
	})
}

func main() {
	cfg, err := loadConfig("/etc/mesotron")
	if err != nil {
		if errors.Is(err, tomlrig.ErrConfig) {
			fmt.Fprintf(os.Stderr, "configuration error:\n%v\n", err)
			os.Exit(2)
		}
		fmt.Fprintf(os.Stderr, "io error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("service=%s port=%d data_dir=%s\n", cfg.Service, cfg.Port, cfg.DataDir)
}
```

## Semantics & Concurrency Notes

- **Explicit table headers:** Defining `[profiles.prod]` does not implicitly create `[profiles]` for `Document.Table("profiles")`, though `Document.Subtables("profiles")` still returns `["prod"]`.
- **Literal path strings:** `tomlrig` does not read `$HOME` or expand leading `~` segments; string values are returned verbatim so CLI tools and shell-less distroless containers behave consistently.
- **Single-goroutine ownership:** `Document` and `Table` mutate internal consumption and validation state as keys are read and are not safe for concurrent use across goroutines without external synchronization.

## Security & License

Report security vulnerabilities according to [SECURITY.md](SECURITY.md) (`security@mesotron.dev`).

Licensed under the Apache License, Version 2.0. See `LICENSE` and `NOTICE`.
