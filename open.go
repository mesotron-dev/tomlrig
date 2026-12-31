// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// DefaultMaxBytes is the default maximum configuration size (1 MiB) accepted
// by [Open], [OpenFS], and [Parse] when not overridden with [WithMaxBytes].
const DefaultMaxBytes = 1 << 20

// DefaultSource is the diagnostic source label assigned by [Parse] when source
// is empty or contains only whitespace.
const DefaultSource = "<stream>"

// Option configures input limits for [Open], [OpenFS], and [Parse].
type Option func(*parseOptions)

type parseOptions struct {
	maxBytes int64
}

// WithMaxBytes overrides [DefaultMaxBytes] with a custom positive byte limit.
// If n <= 0, [Open], [OpenFS], and [Parse] return an error matching [ErrConfig]
// without reading from the underlying source. When multiple WithMaxBytes
// options are supplied, the last non-nil option wins.
func WithMaxBytes(n int64) Option {
	return func(o *parseOptions) {
		o.maxBytes = n
	}
}

func resolveOptions(opts []Option) (parseOptions, error) {
	if len(opts) == 0 {
		return parseOptions{maxBytes: DefaultMaxBytes}, nil
	}
	cfg := parseOptions{maxBytes: DefaultMaxBytes}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.maxBytes <= 0 {
		return parseOptions{}, fmt.Errorf("tomlrig: max bytes must be positive, got %d: %w", cfg.maxBytes, ErrConfig)
	}
	return cfg, nil
}

// Open reads and parses the TOML file at path without directory confinement.
// Use Open only for paths explicitly trusted by the caller (such as a CLI flag
// or fixed system path); when opening relative or untrusted filenames within a
// directory tree, open the directory with [os.OpenRoot] and pass root.FS() to
// [OpenFS].
//
// Invalid options return an error matching [ErrConfig] before opening path.
// Filesystem open errors are returned directly, and read errors are wrapped
// with path; neither matches [ErrConfig], [ErrSyntax], or [ErrTooLarge].
// Syntax and size-limit failures return [*ParseError].
func Open(path string, opts ...Option) (*Document, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parse(path, f, cfg.maxBytes)
}

// OpenFS reads and parses name from fsys (such as (*[os.Root]).FS() or
// [embed.FS]).
//
// Invalid options return an error matching [ErrConfig] before accessing fsys,
// and a nil fsys returns an error wrapping [fs.ErrInvalid]. Filesystem open
// errors from fsys are returned directly, and read errors are wrapped with
// name; neither matches [ErrConfig]. Syntax and size-limit failures return
// [*ParseError].
func OpenFS(fsys fs.FS, name string, opts ...Option) (*Document, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if fsys == nil {
		return nil, fmt.Errorf("tomlrig: nil fs.FS: %w", fs.ErrInvalid)
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parse(name, f, cfg.maxBytes)
}

// Parse reads and parses TOML configuration from r, using source in
// diagnostics. If source is empty or whitespace-only, [DefaultSource] is used.
//
// Invalid options return an error matching [ErrConfig] before reading from r,
// and a nil r returns an error wrapping [fs.ErrInvalid]. Underlying read errors
// from r are wrapped with the effective source name and do not match
// [ErrConfig]. Syntax and size-limit failures return [*ParseError].
func Parse(source string, r io.Reader, opts ...Option) (*Document, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, fmt.Errorf("tomlrig: nil io.Reader: %w", fs.ErrInvalid)
	}
	if strings.TrimSpace(source) == "" {
		source = DefaultSource
	}
	return parse(source, r, cfg.maxBytes)
}

// Decode extracts a typed configuration value from doc using fn and enforces
// [Document.VerifyExhausted]. If doc or fn is nil, or if verification fails,
// Decode returns the zero value of T and the error.
func Decode[T any](doc *Document, fn func(*Document) T) (T, error) {
	var zero T
	if doc == nil {
		return zero, fmt.Errorf("tomlrig: nil *Document: %w", ErrConfig)
	}
	if fn == nil {
		return zero, fmt.Errorf("tomlrig: nil decode func: %w", ErrConfig)
	}
	cfg := fn(doc)
	if err := doc.VerifyExhausted(); err != nil {
		return zero, err
	}
	return cfg, nil
}
