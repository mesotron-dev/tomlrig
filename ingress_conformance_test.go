// SPDX-License-Identifier: Apache-2.0

package tomlrig_test

import (
	"bytes"
	"embed"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/iotest"

	"github.com/mesotron-dev/tomlrig"
)

//go:embed testdata/valid/*.toml testdata/invalid_syntax/*.toml
var embeddedFixtures embed.FS

func TestValidFixturesAcrossFilesAndStreams(t *testing.T) {
	t.Parallel()

	tdRoot, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatalf("os.OpenRoot(testdata): %v", err)
	}
	t.Cleanup(func() { _ = tdRoot.Close() })

	entries, err := fs.Glob(tdRoot.FS(), "valid/*.toml")
	if err != nil || len(entries) == 0 {
		t.Fatalf("fs.Glob(valid/*.toml) = %v, err = %v", entries, err)
	}

	for _, relPath := range entries {
		t.Run(path.Base(relPath), func(t *testing.T) {
			t.Parallel()

			raw, rErr := tdRoot.ReadFile(relPath)
			if rErr != nil {
				t.Fatalf("ReadFile(%s): %v", relPath, rErr)
			}
			base := path.Base(relPath)

			// 1. Direct OS file path ingress.
			osDoc, err := tomlrig.Open(filepath.Join("testdata", filepath.FromSlash(relPath)))
			if err != nil {
				t.Fatalf("Open(%s): %v", relPath, err)
			}
			verifyValidDocument(t, base, osDoc)

			// 2. Confined (*os.Root).FS() directory ingress.
			rootDoc, err := tomlrig.OpenFS(tdRoot.FS(), relPath)
			if err != nil {
				t.Fatalf("OpenFS(os.Root, %s): %v", relPath, err)
			}
			verifyValidDocument(t, base, rootDoc)

			// 3. Static binary embed.FS ingress.
			embDoc, err := tomlrig.OpenFS(embeddedFixtures, path.Join("testdata", relPath))
			if err != nil {
				t.Fatalf("OpenFS(embed.FS, %s): %v", relPath, err)
			}
			verifyValidDocument(t, base, embDoc)

			// 4. Virtual fstest.MapFS with CRLF (\r\n) line endings.
			crlfBytes := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
			mapFS := fstest.MapFS{base: &fstest.MapFile{Data: crlfBytes}}
			mapDoc, err := tomlrig.OpenFS(mapFS, base)
			if err != nil {
				t.Fatalf("OpenFS(MapFS CRLF, %s): %v", base, err)
			}
			verifyValidDocument(t, base, mapDoc)

			// 5. True chunked & boundary-split streaming readers (LF and CRLF).
			verifyStreamingReaders(t, base, raw)
			verifyStreamingReaders(t, base, crlfBytes)
		})
	}
}

func verifyStreamingReaders(t *testing.T, base string, payload []byte) {
	t.Helper()

	streamCases := []struct {
		name string
		wrap func(io.Reader) io.Reader
	}{
		// Splits 4-byte UTF-8 runes, \r\n pairs, and escapes across 1-byte Read boundaries.
		{"one_byte", iotest.OneByteReader},
		// Fills half of each requested slice capacity inside io.ReadAll.
		{"half_chunk", iotest.HalfReader},
		// Delivers final payload bytes and io.EOF in the same Read return.
		{"data_with_eof", iotest.DataErrReader},
	}

	for _, sc := range streamCases {
		doc, err := tomlrig.Parse(base, sc.wrap(bytes.NewReader(payload)))
		if err != nil {
			t.Fatalf("Parse(%s/%s): %v", base, sc.name, err)
		}
		verifyValidDocument(t, base, doc)
	}

	// Concurrent goroutine pipe streaming in small 7-byte prime chunks.
	pr, pw := io.Pipe()

	var wg sync.WaitGroup
	var writeErr error
	wg.Go(func() {
		defer pw.Close()
		for off := 0; off < len(payload); off += 7 {
			end := min(off+7, len(payload))
			if _, wErr := pw.Write(payload[off:end]); wErr != nil {
				writeErr = wErr
				return
			}
		}
	})

	pipeDoc, err := tomlrig.Parse(base, pr)
	_ = pr.Close()
	wg.Wait()
	if err != nil {
		t.Fatalf("Parse(%s/io.Pipe): %v", base, err)
	}
	if writeErr != nil {
		t.Fatalf("io.Pipe writer error on %s: %v", base, writeErr)
	}
	verifyValidDocument(t, base, pipeDoc)
}

func TestInvalidSyntaxFixturesAcrossFileAndStream(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file    string
		wantKey string
		wantSub string
		wantLn  int
	}{
		{"01_multiline_basic_string.toml", "", "unterminated quoted string", 1},
		{"02_multiline_literal_string.toml", "", "unterminated quoted string", 1},
		{"03_singleline_triple_quotes.toml", "note", "unexpected quote inside basic string", 1},
		{"04_inline_table.toml", "endpoint", "unsupported TOML literal", 1},
		{"05_array_of_tables.toml", "", "invalid or unsupported table header", 1},
		{"06_dotted_key.toml", "", `invalid key "server.host"`, 1},
		{"07_quoted_key.toml", "", "invalid key", 1},
		{"08_quoted_table_segment.toml", "", "invalid table segment", 1},
		{"09_hex_integer.toml", "mask", "unsupported TOML literal", 1},
		{"10_octal_integer.toml", "perms", "unsupported TOML literal", 1},
		{"11_binary_integer.toml", "bits", "unsupported TOML literal", 1},
		{"12_float_scientific.toml", "avogadro", "unsupported TOML literal", 1},
		{"13_special_float_inf.toml", "timeout", "unsupported TOML literal", 1},
		{"14_datetime_rfc3339.toml", "published", "unsupported TOML literal", 1},
		{"15_non_string_array.toml", "ports", "must be quoted string", 1},
		{"16_nested_array.toml", "matrix", "must be quoted string", 1},
		{"17_duplicate_normalized_table.toml", "", "duplicate table header [profiles.prod]", 4},
		{"18_key_subtable_collision.toml", "", `table [storage.spool] conflicts with key "storage.spool"`, 4},
	}

	tdRoot, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatalf("os.OpenRoot(testdata): %v", err)
	}
	t.Cleanup(func() { _ = tdRoot.Close() })

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()

			relPath := path.Join("invalid_syntax", tc.file)
			_, fsErr := tomlrig.OpenFS(tdRoot.FS(), relPath)
			assertSyntaxRejection(t, fsErr, tc.wantLn, tc.wantKey, tc.wantSub)

			raw, rErr := embeddedFixtures.ReadFile(path.Join("testdata", relPath))
			if rErr != nil {
				t.Fatalf("embedded ReadFile(%s): %v", relPath, rErr)
			}
			_, streamErr := tomlrig.Parse(tc.file, iotest.OneByteReader(bytes.NewReader(raw)))
			assertSyntaxRejection(t, streamErr, tc.wantLn, tc.wantKey, tc.wantSub)
		})
	}
}

func TestStreamFaultsAndBoundedPipeCutoff(t *testing.T) {
	t.Parallel()

	// 1. Mid-stream timeout after delivering an initial valid chunk:
	// HalfReader delivers 128 bytes on Read #1; TimeoutReader fails Read #2 with ErrTimeout.
	payload := bytes.Repeat([]byte("k = \"mesotron\"\n"), 20)
	r := iotest.TimeoutReader(iotest.HalfReader(bytes.NewReader(payload)))
	_, err := tomlrig.Parse("timeout.toml", r)
	if !errors.Is(err, iotest.ErrTimeout) {
		t.Fatalf("expected iotest.ErrTimeout, got %v", err)
	}
	if errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("stream I/O fault must not match ErrConfig: %v", err)
	}

	// 2. Concurrent producer exceeding WithMaxBytes(64) over io.Pipe:
	// Parse stops reading at 65 bytes without draining the 4 KiB stream into memory.
	pr, pw := io.Pipe()
	var wg sync.WaitGroup
	var writeErr error
	wg.Go(func() {
		defer pw.Close()
		chunk := []byte("line = \"0123456789abcdef\"\n")
		for range 160 {
			if _, wErr := pw.Write(chunk); wErr != nil {
				writeErr = wErr
				return
			}
		}
	})

	_, capErr := tomlrig.Parse("pipe-cap.toml", pr, tomlrig.WithMaxBytes(64))
	// Closing pr unblocks pw.Write with io.ErrClosedPipe so the producer exits cleanly.
	_ = pr.Close()
	wg.Wait()

	if !errors.Is(capErr, tomlrig.ErrTooLarge) || !errors.Is(capErr, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrTooLarge + ErrConfig, got %v", capErr)
	}
	if !errors.Is(writeErr, io.ErrClosedPipe) {
		t.Fatalf("expected producer to stop on io.ErrClosedPipe, got %v", writeErr)
	}
}

func assertSyntaxRejection(t *testing.T, err error, wantLine int, wantKey, wantSub string) {
	t.Helper()
	if !errors.Is(err, tomlrig.ErrSyntax) || !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrSyntax and ErrConfig, got %v", err)
	}
	pe, ok := errors.AsType[*tomlrig.ParseError](err)
	if !ok {
		t.Fatalf("expected *tomlrig.ParseError, got %T (%v)", err, err)
	}
	if pe.Line != wantLine || pe.Key != wantKey || !strings.Contains(pe.Error(), wantSub) {
		t.Fatalf("ParseError = {Line:%d Key:%q Msg:%q}, want Line:%d Key:%q containing %q",
			pe.Line, pe.Key, pe.Error(), wantLine, wantKey, wantSub)
	}
}

func verifyValidDocument(t *testing.T, base string, doc *tomlrig.Document) {
	t.Helper()

	_, err := tomlrig.Decode(doc, func(d *tomlrig.Document) struct{} {
		r := d.Root()
		switch base {
		case "01_scalars_and_escapes.toml":
			assertEqual(t, "app_Name-01", r.RequiredStr("app_Name-01"), "mesotron-forge")
			assertEqual(t, "0123", r.RequiredStr("0123"), "numeric-bare-key")
			assertEqual(t, "_leading_underscore", r.RequiredStr("_leading_underscore"), "ok")
			assertEqual(t, "empty_basic", r.Str("empty_basic", "x"), "")
			assertEqual(t, "empty_literal", r.Str("empty_literal", "x"), "")
			assertEqual(t, "utf8_direct", r.RequiredStr("utf8_direct"), "é Ω 🚀")
			assertEqual(t, "all_escapes", r.RequiredStr("all_escapes"), "\b\t\n\f\r\"\\\u00e9\u03A9\U0001F680")
			assertEqual(t, "hash_in_basic", r.RequiredStr("hash_in_basic"), "fragment # not a comment")
			assertEqual(t, "literal_raw", r.RequiredStr("literal_raw"), `C:\var\lib\mesotron\bin # raw backslash and hash`)
			assertEqual(t, "quotes_in_literal", r.RequiredStr("quotes_in_literal"), `contains "double" quotes`)
			assertEqual(t, "flag_true", r.RequiredBool("flag_true"), true)
			assertEqual(t, "flag_false", r.RequiredBool("flag_false"), false)
			assertEqual(t, "zero", r.RequiredInt("zero"), 0)
			assertEqual(t, "pos_zero", r.RequiredInt("pos_zero"), 0)
			assertEqual(t, "neg_zero", r.RequiredInt("neg_zero"), 0)
			assertEqual(t, "pos_signed", r.RequiredInt("pos_signed"), 42)
			assertEqual(t, "neg_signed", r.RequiredInt("neg_signed"), -42)
			assertEqual(t, "underscored_int", r.RequiredInt("underscored_int"), 1_000_000)
			assertEqual(t, "max_i64", r.RequiredInt("max_i64"), math.MaxInt64)
			assertEqual(t, "min_i64", r.RequiredInt("min_i64"), math.MinInt64)

		case "02_arrays_and_comments.toml":
			if got := r.RequiredStrSlice("empty_arr"); got == nil || len(got) != 0 {
				t.Errorf("empty_arr = %#v, want non-nil empty slice", got)
			}
			if got := r.RequiredStrSlice("spaced_empty_arr"); got == nil || len(got) != 0 {
				t.Errorf("spaced_empty_arr = %#v, want non-nil empty slice", got)
			}
			if !slices.Equal(r.RequiredStrSlice("single_no_trailing"), []string{"alpha", "beta"}) {
				t.Errorf("unexpected single_no_trailing")
			}
			if !slices.Equal(r.RequiredStrSlice("single_trailing_comma"), []string{"alpha", "beta"}) {
				t.Errorf("unexpected single_trailing_comma")
			}
			wantDelims := []string{"a,b", "[brackets]", "literal # hash", `escaped " quote`}
			if !slices.Equal(r.RequiredStrSlice("delimiters_in_elems"), wantDelims) {
				t.Errorf("unexpected delimiters_in_elems")
			}
			if !slices.Equal(r.RequiredStrSlice("multiline_arr"), []string{"first", "second", "third\nline"}) {
				t.Errorf("unexpected multiline_arr")
			}
			if !slices.Equal(r.RequiredStrSlice("multiline_trailing"), []string{"one", "two"}) {
				t.Errorf("unexpected multiline_trailing")
			}

		case "03_tables_and_hierarchy.toml":
			assertEqual(t, "root_key", r.RequiredStr("root_key"), "top")
			if !slices.Equal(d.Subtables(""), []string{"empty_table", "env", "profiles"}) {
				t.Errorf("unexpected top-level Subtables: %#v", d.Subtables(""))
			}
			if emptyTbl, ok := d.Table("empty_table"); !ok || emptyTbl.Len() != 0 {
				t.Errorf("unexpected empty_table: ok=%v len=%d", ok, emptyTbl.Len())
			}
			if !slices.Equal(d.Subtables("profiles"), []string{"prod"}) {
				t.Errorf("unexpected profiles subtables")
			}
			pTbl, _ := d.Table("profiles")
			assertEqual(t, "profiles.active", pTbl.RequiredStr("active"), "prod")
			prodTbl, _ := d.Table("profiles.prod")
			assertEqual(t, "profiles.prod.upstream", prodTbl.RequiredStr("upstream"), "10.0.0.1:8080")
			assertEqual(t, "profiles.prod.tls", prodTbl.RequiredBool("tls"), true)

			spTbl, _ := d.Table("spaced.header")
			assertEqual(t, "spaced.header.mode", spTbl.RequiredStr("mode"), "normalized-spaces")

			if len(d.Subtables("implicit")) != 0 || !slices.Equal(d.Subtables("implicit.deep"), []string{"leaf"}) {
				t.Errorf("unexpected implicit hierarchy subtables")
			}
			leafTbl, _ := d.Table("implicit.deep.leaf")
			assertEqual(t, "implicit.deep.leaf.weight", leafTbl.RequiredInt("weight"), 10)

			envTbl, _ := d.Table("env")
			for _, k := range envTbl.Keys() {
				_ = envTbl.RequiredStr(k)
			}

		case "04_comments_and_whitespace.toml":
			assertEqual(t, "empty tables", len(d.Tables()), 0)
			assertEqual(t, "empty root", r.Len(), 0)
		}
		return struct{}{}
	})
	if err != nil {
		t.Fatalf("Decode(%s): %v", base, err)
	}
}
