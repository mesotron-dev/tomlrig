// SPDX-License-Identifier: Apache-2.0

package tomlrig_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mesotron-dev/tomlrig"
)

const sampleConfig = "# Global settings — owner's config\n" +
	"app_Name-01 = \"forge\" # inline comment with 'apostrophe'\n" +
	"raw_note = 'literal\t# not a comment'\n" +
	"escapes = \"\\b\\t\\n\\f\\r\\\"\\\\\\u00e9\\u03A9\\U0001F680\t\"\n" +
	"enabled = true\n" +
	"disabled = false\n" +
	"port = 8_080\n" +
	"min_i64 = -9_2_2_3_3_7_2_0_3_6_8_5_4_7_7_5_8_0_8\n" +
	"zero = 0\n" +
	"pos_zero = +0\n" +
	"neg_zero = -0\n" +
	"signed_pos = +42\n" +
	"empty_tags = []\n" +
	"single_tags = [\"alpha\", 'beta']\n" +
	"multi_tags = [\n" +
	"  # comment inside array\n" +
	"  \"one\",\n\n" +
	"  \"two[2]\",\n" +
	"]\n\n" +
	"[paths]\n" +
	"home_root = \"~\"\n" +
	"work_dir = \"~/src/forge\"\n" +
	"plain_dir = \"/var/lib//forge/\"\n" +
	"empty_dir = \"\"\n\n" +
	"[profiles]\n" +
	"default = \"local\"\n\n" +
	"[profiles.oss]\n" +
	"repo = \"~/oss\"\n\n" +
	"[profiles.local]\n" +
	"repo = \"/srv/local\"\n\n" +
	"[implicit_parent.only_child]\n" +
	"flag = true\n"

func assertEqual[T comparable](t *testing.T, label string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(sampleConfig), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	if _, err := tomlrig.Open(filepath.Join(dir, "missing.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist opening missing file, got %v", err)
	}

	doc, err := tomlrig.Open(cfgPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	assertEqual(t, "app_Name-01", doc.Root().RequiredStr("app_Name-01"), "forge")
}

func TestRootValues(t *testing.T) {
	t.Parallel()

	doc, err := tomlrig.Parse("config.toml", "/home/tester", strings.NewReader(sampleConfig))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	root := doc.Root()
	assertEqual(t, "Has(port)", root.Has("port"), true)
	assertEqual(t, "Has(nonexistent)", root.Has("nonexistent"), false)
	assertEqual(t, "app_Name-01", root.RequiredStr("app_Name-01"), "forge")
	assertEqual(t, "raw_note", root.Str("raw_note", ""), "literal\t# not a comment")
	assertEqual(t, "escapes", root.Str("escapes", ""), "\b\t\n\f\r\"\\\u00e9\u03A9\U0001F680\t")
	assertEqual(t, "omitted_str", root.Str("omitted_str", "fallback"), "fallback")

	assertEqual(t, "enabled", root.Bool("enabled", false), true)
	assertEqual(t, "disabled", root.Bool("disabled", true), false)
	assertEqual(t, "omitted_bool", root.Bool("omitted_bool", true), true)

	assertEqual(t, "port", root.Int("port", 0), 8080)
	assertEqual(t, "min_i64", root.Int("min_i64", 0), math.MinInt64)
	assertEqual(t, "zero", root.Int("zero", 1), 0)
	assertEqual(t, "pos_zero", root.Int("pos_zero", 1), 0)
	assertEqual(t, "neg_zero", root.Int("neg_zero", 1), 0)
	assertEqual(t, "signed_pos", root.Int("signed_pos", 0), 42)
	assertEqual(t, "omitted_int", root.Int("omitted_int", 9000), 9000)

	if got := root.StrSlice("empty_tags", []string{"x"}); got == nil || len(got) != 0 {
		t.Fatalf("empty_tags = %#v, want non-nil empty slice", got)
	}
	tags := root.StrSlice("single_tags", nil)
	if !slices.Equal(tags, []string{"alpha", "beta"}) {
		t.Fatalf("single_tags = %#v", tags)
	}
	tags[0] = "mutated"
	assertEqual(t, "single_tags[0]", root.StrSlice("single_tags", nil)[0], "alpha")

	if got := root.StrSlice("multi_tags", nil); !slices.Equal(got, []string{"one", "two[2]"}) {
		t.Fatalf("multi_tags = %#v", got)
	}
	if got := root.StrSlice("omitted_nil_slice", nil); got != nil {
		t.Fatalf("omitted_nil_slice = %#v, want nil", got)
	}
	defSlice := []string{"d1"}
	gotDef := root.StrSlice("omitted_slice", defSlice)
	defSlice[0] = "changed"
	assertEqual(t, "omitted_slice[0]", gotDef[0], "d1")
}

func TestTablesPathsAndSubtables(t *testing.T) {
	t.Parallel()

	const tableConfig = `
[paths]
home_root = "~"
work_dir = "~/src/forge"
plain_dir = "/var/lib//forge/"
empty_dir = ""

[profiles.oss]
repo = "~/oss"

[profiles.local]
repo = "/srv/local"

[profiles]
default = "local"

[ spaced . child ]
label = "trimmed"

[implicit_parent.only_child]
flag = true
`
	doc, err := tomlrig.Parse("tables.toml", "/home/tester", strings.NewReader(tableConfig))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	paths, ok := doc.Table("paths")
	if !ok {
		t.Fatal("expected [paths] table")
	}
	assertEqual(t, "home_root", paths.RequiredPath("home_root"), filepath.Clean("/home/tester"))
	assertEqual(t, "work_dir", paths.Path("work_dir", ""), filepath.Clean("/home/tester/src/forge"))
	assertEqual(t, "plain_dir", paths.Path("plain_dir", ""), filepath.Clean("/var/lib/forge"))
	assertEqual(t, "empty_dir", paths.Path("empty_dir", "/unused"), "")
	assertEqual(t, "omitted_dir", paths.Path("omitted_dir", "~/cache"), filepath.Clean("/home/tester/cache"))

	subs := doc.Subtables("profiles")
	if !slices.Equal(subs, []string{"local", "oss"}) {
		t.Fatalf("Subtables(profiles) = %#v", subs)
	}
	profilesTbl, ok := doc.Table("profiles")
	if !ok {
		t.Fatal("expected [profiles] table defined after subtables")
	}
	assertEqual(t, "profiles.default", profilesTbl.RequiredStr("default"), "local")
	for _, sub := range subs {
		sec, exists := doc.Table("profiles." + sub)
		if !exists || sec.RequiredPath("repo") == "" {
			t.Fatalf("profile %s missing repo", sub)
		}
	}

	spacedChild, ok := doc.Table("spaced.child")
	if !ok {
		t.Fatal("expected [spaced.child] table")
	}
	assertEqual(t, "spaced.child.label", spacedChild.RequiredStr("label"), "trimmed")

	if _, exists := doc.Table("implicit_parent"); exists {
		t.Fatal("expected implicit parent table to report false")
	}
	if gotSubs := doc.Subtables("implicit_parent"); !slices.Equal(gotSubs, []string{"only_child"}) {
		t.Fatalf("Subtables(implicit_parent) = %#v", gotSubs)
	}
	childSec, exists := doc.Table("implicit_parent.only_child")
	if !exists {
		t.Fatal("expected [implicit_parent.only_child] table")
	}
	assertEqual(t, "implicit_parent.only_child.flag", childSec.Bool("flag", false), true)

	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted: %v", err)
	}
}

func TestLazyHomeAndMissingTable(t *testing.T) {
	t.Parallel()

	d1, err := tomlrig.Parse("lazy.toml", "", strings.NewReader(`dir = "/tmp/static"`))
	if err != nil {
		t.Fatalf("Parse empty home: %v", err)
	}
	assertEqual(t, "d1.dir", d1.Root().Path("dir", ""), filepath.Clean("/tmp/static"))

	d2, err := tomlrig.ParseWithHomeFunc("nilfn.toml", nil, strings.NewReader(`dir = "/tmp/static"`))
	if err != nil {
		t.Fatalf("ParseWithHomeFunc nil: %v", err)
	}
	missing, ok := d2.Table("absent")
	assertEqual(t, "Table(absent)", ok, false)
	assertEqual(t, "absent.Has", missing.Has("any"), false)
	assertEqual(t, "absent.Str", missing.Str("k", "def"), "def")
	assertEqual(t, "absent.Path", missing.Path("p", "/opt/app"), filepath.Clean("/opt/app"))
	assertEqual(t, "absent.RequiredPath", missing.RequiredPath("req"), "")

	_ = d2.Root().RequiredPath("dir")
	d2Err := d2.VerifyExhausted()
	if !errors.Is(d2Err, tomlrig.ErrMissingRequired) || !strings.Contains(d2Err.Error(), "absent.req") {
		t.Fatalf("expected ErrMissingRequired for absent.req, got %v", d2Err)
	}

	d3, err := tomlrig.ParseWithHomeFunc("fn.toml", func() (string, error) {
		return "/custom/home", nil
	}, strings.NewReader("dir = \"~/app\"\n"))
	if err != nil {
		t.Fatalf("ParseWithHomeFunc custom: %v", err)
	}
	assertEqual(t, "d3.dir", d3.Root().RequiredPath("dir"), filepath.Clean("/custom/home/app"))

	onlyTbl, err := tomlrig.Parse("tbl.toml", "", strings.NewReader("[unused]\nk = \"v\"\n"))
	if err != nil {
		t.Fatalf("Parse onlyTbl: %v", err)
	}
	if !errors.Is(onlyTbl.VerifyExhausted(), tomlrig.ErrUnknownTable) {
		t.Fatal("expected ErrUnknownTable")
	}

	onlyKey, err := tomlrig.Parse("key.toml", "", strings.NewReader("unused = \"v\"\n"))
	if err != nil {
		t.Fatalf("Parse onlyKey: %v", err)
	}
	if !errors.Is(onlyKey.VerifyExhausted(), tomlrig.ErrUnknownKey) {
		t.Fatal("expected ErrUnknownKey")
	}
}

func TestHomeResolutionErrors(t *testing.T) {
	t.Parallel()

	errNoHome := errors.New("no $HOME")
	doc, err := tomlrig.ParseWithHomeFunc("homeerr.toml", func() (string, error) {
		return "", errNoHome
	}, strings.NewReader("[paths]\ncfg = \"~/cfg\"\nbad_type = 42\n"))
	if err != nil {
		t.Fatalf("ParseWithHomeFunc: %v", err)
	}

	pSec, _ := doc.Table("paths")
	assertEqual(t, "paths.fallback_tilde", pSec.Path("fallback_tilde", "~"), "")
	assertEqual(t, "paths.cfg", pSec.Path("cfg", ""), "")
	assertEqual(t, "paths.bad_type", pSec.Path("bad_type", "~/fallback"), "")

	vErr := doc.VerifyExhausted()
	if !errors.Is(vErr, tomlrig.ErrHomeDir) || !errors.Is(vErr, errNoHome) || !errors.Is(vErr, tomlrig.ErrTypeMismatch) {
		t.Fatalf("expected ErrHomeDir, underlying cause, and ErrTypeMismatch, got %v", vErr)
	}

	firstVE, ok := errors.AsType[*tomlrig.ValidationError](vErr)
	if !ok || firstVE.Kind != tomlrig.KindHomeDir || firstVE.Line != 0 || firstVE.Scope != "paths.fallback_tilde" {
		t.Fatalf("expected Line == 0 ValidationError on fallback path, got %+v", firstVE)
	}

	wantLines := []string{
		"homeerr.toml (paths.fallback_tilde): resolve home dir: no $HOME",
		"homeerr.toml:2 (paths.cfg): resolve home dir: no $HOME",
		"homeerr.toml (paths.bad_type): resolve home dir: no $HOME",
	}
	got := vErr.Error()
	for _, want := range wantLines {
		if !strings.Contains(got, want) {
			t.Errorf("missing diagnostic %q in:\n%s", want, got)
		}
	}
}

func TestValidationErrorsAndVerifyExhaustedIdempotency(t *testing.T) {
	t.Parallel()

	const src = `
unused_root = "x"
bad_str = 42
blank_str = "   "
bad_bool = "yes"
bad_int = true
bad_slice = "not-an-array"

[sec]
unused_sec = "y"

[unconsumed_tbl]
k = "v"

[tree.child.grandchild]
leaf = "z"
`
	doc, err := tomlrig.Parse("check.toml", "/home/u", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if subs := doc.Subtables("tree"); len(subs) != 0 {
		t.Fatalf("expected no direct subtables under tree, got %#v", subs)
	}

	root := doc.Root()
	_ = root.Str("bad_str", "fb")
	_ = root.RequiredStr("bad_str")
	_ = root.RequiredStr("blank_str")
	_ = root.RequiredStr("missing_req")
	_ = root.Bool("bad_bool", false)
	_ = root.Int("bad_int", 1)
	_ = root.StrSlice("bad_slice", nil)

	_, _ = doc.Table("sec")

	firstErr := doc.VerifyExhausted()
	if firstErr == nil {
		t.Fatal("expected VerifyExhausted errors")
	}
	secondErr := doc.VerifyExhausted()
	if secondErr == nil || firstErr.Error() != secondErr.Error() {
		t.Fatalf("VerifyExhausted is not idempotent:\nfirst:  %v\nsecond: %v", firstErr, secondErr)
	}

	for _, sentinel := range []error{
		tomlrig.ErrTypeMismatch,
		tomlrig.ErrMissingRequired,
		tomlrig.ErrUnknownTable,
		tomlrig.ErrUnknownKey,
	} {
		if !errors.Is(firstErr, sentinel) {
			t.Errorf("expected errors.Is(firstErr, %v) to be true", sentinel)
		}
	}

	ve, ok := errors.AsType[*tomlrig.ValidationError](firstErr)
	if !ok {
		t.Fatal("expected errors.AsType to extract *tomlrig.ValidationError")
	}
	if ve.Source != "check.toml" || ve.Line != 3 || ve.Scope != "bad_str" || ve.Kind != tomlrig.KindTypeMismatch {
		t.Fatalf("unexpected first ValidationError: %+v", ve)
	}

	wantSubstrings := []string{
		`check.toml:3 (bad_str): expected string`,
		`check.toml:4 (blank_str): required non-empty string is empty`,
		`check.toml (missing_req): required non-empty string missing`,
		`check.toml:5 (bad_bool): expected boolean`,
		`check.toml:6 (bad_int): expected integer`,
		`check.toml:7 (bad_slice): expected string array`,
		`check.toml:2: unknown configuration key "unused_root"`,
		`check.toml:10: unknown configuration key "sec.unused_sec"`,
		`check.toml:12: unknown configuration table [unconsumed_tbl]`,
		`check.toml:15: unknown configuration table [tree.child.grandchild]`,
	}
	gotMsg := firstErr.Error()
	for _, want := range wantSubstrings {
		if !strings.Contains(gotMsg, want) {
			t.Errorf("VerifyExhausted missing %q in:\n%s", want, gotMsg)
		}
	}
}

func TestUnclosedArrayParseErrorKey(t *testing.T) {
	t.Parallel()

	_, err := tomlrig.Parse("arr.toml", "/home/u", strings.NewReader("origins = [\n  \"https://mesotron.dev\","))
	pe, ok := errors.AsType[*tomlrig.ParseError](err)
	if !ok {
		t.Fatalf("expected *tomlrig.ParseError, got %T (%v)", err, err)
	}
	assertEqual(t, "ParseError.Line", pe.Line, 1)
	assertEqual(t, "ParseError.Key", pe.Key, "origins")
	assertEqual(t, "ParseError.Error", pe.Error(), "arr.toml:1 (origins): unclosed array")
}

func TestParseRejections(t *testing.T) {
	t.Parallel()

	diskErr := errors.New("disk fault")
	_, ioErr := tomlrig.Parse("err.toml", "", iotest.ErrReader(diskErr))
	if !errors.Is(ioErr, diskErr) {
		t.Fatalf("expected wrapped diskErr, got %v", ioErr)
	}
	if _, ok := errors.AsType[*tomlrig.ParseError](ioErr); ok {
		t.Fatalf("expected reader I/O error not to wrap *tomlrig.ParseError, got %T", ioErr)
	}

	oversized := strings.Repeat("a", tomlrig.MaxConfigBytes+1)
	_, sizeErr := tomlrig.Parse("big.toml", "", strings.NewReader(oversized))
	if !errors.Is(sizeErr, tomlrig.ErrTooLarge) || !strings.Contains(sizeErr.Error(), "exceeds") {
		t.Fatalf("expected ErrTooLarge, got %v", sizeErr)
	}
	sizePE, ok := errors.AsType[*tomlrig.ParseError](sizeErr)
	if !ok || sizePE.Line != 0 || sizePE.Source != "big.toml" {
		t.Fatalf("unexpected ParseError for ErrTooLarge: %+v", sizePE)
	}

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"invalid_utf8", "k = \"\xff\"", "err.toml: configuration is not valid UTF-8"},
		{"control_nul_in_basic", "k = \"bad\x00\"", "invalid control character 0x00"},
		{"control_del_in_literal", "k = 'bad\x7f'", "invalid control character 0x7f"},
		{"control_bel_in_comment", "k = \"ok\" # \x07", "invalid control character 0x07"},
		{"control_vtab_whitespace", "k =\vk", "invalid control character 0x0b"},
		{"bare_cr_at_eof", "k = 1\r", "invalid control character 0x0d"},
		{"bare_cr_before_crlf", "k = 1\r\r\n", "invalid control character 0x0d"},
		{"unterminated_double", `k = "unclosed`, "unterminated quoted string"},
		{"unterminated_escaped", `k = "escaped\"`, "unterminated quoted string"},
		{"unterminated_single", `k = 'unclosed`, "unterminated quoted string"},
		{"unterminated_multiline_elem", "arr = [\n  \"unclosed\n]", "err.toml:2: unterminated quoted string"},
		{"array_of_tables", `[[items]]`, "invalid or unsupported table header"},
		{"header_trailing", `[tbl] extra`, "invalid or unsupported table header"},
		{"empty_header", `[ ]`, "empty table header"},
		{"empty_header_segment", `[a..b]`, `invalid table segment ""`},
		{"bad_header_char", `[a.b$c]`, `invalid table segment "b$c"`},
		{"dup_table", "[a]\n[a]", "duplicate table header [a]"},
		{"table_conflicts_with_root_key", "foo = \"bar\"\n[foo]\nbaz = 1", `table [foo] conflicts with key "foo"`},
		{"subtable_conflicts_with_root_key", "foo = \"bar\"\n[foo.sub]\nbaz = 1", `table [foo.sub] conflicts with key "foo"`},
		{"subtable_conflicts_with_table_key", "[a]\nb = \"scalar\"\n[a.b]\nc = 1", `table [a.b] conflicts with key "a.b"`},
		{"key_conflicts_with_explicit_subtable", "[a.b]\nc = 1\n[a]\nb = \"scalar\"", `key "a.b" conflicts with table [a.b]`},
		{"key_conflicts_with_implicit_subtable", "[a.b.c]\nx = 1\n[a]\nb = \"scalar\"", `key "a.b" conflicts with table [a.b]`},
		{"no_equals", `just_a_token`, "expected key = value"},
		{"leading_equals", `= "val"`, "expected key = value"},
		{"invalid_key", `bad.key = "v"`, `invalid key "bad.key"`},
		{"missing_value", `k = `, "(k): missing value"},
		{"unclosed_array", "arr = [\n  \"a\",", "(arr): unclosed array"},
		{"dup_key", "k = \"a\"\nk = \"b\"", `duplicate key "k"`},
		{"single_quote_concat", `k = 'a' 'b'`, "unexpected quote inside literal string"},
		{"double_quote_concat", `k = "a" "b"`, "unexpected quote inside basic string"},
		{"double_quote_concat_escaped", `k = "a\nb" "c"`, "unexpected quote inside basic string"},
		{"quote_with_trailing_ident", `k = "a"trailing`, "unsupported TOML literal"},
		{"bool_prefix_ident", `b = truthy`, "unsupported TOML literal"},
		{"invalid_escape_z", `k = "\z"`, `invalid escape sequence \z`},
		{"invalid_escape_bell", `k = "\a"`, `invalid escape sequence \a`},
		{"invalid_escape_vtab", `k = "\v"`, `invalid escape sequence \v`},
		{"invalid_escape_hex", `k = "\x41"`, `invalid escape sequence \x`},
		{"invalid_escape_octal", `k = "\000"`, `invalid escape sequence \0`},
		{"incomplete_u4", `k = "\u12"`, "incomplete unicode escape"},
		{"incomplete_u8", `k = "\U123456"`, "incomplete unicode escape"},
		{"non_hex_u4", `k = "\u123g"`, `invalid unicode escape \u123g`},
		{"surrogate_u4", `k = "\uD800"`, `invalid unicode escape \uD800`},
		{"out_of_range_u8", `k = "\U00110000"`, `invalid unicode escape \U00110000`},
		{"max_u32_u8", `k = "\UFFFFFFFF"`, `invalid unicode escape \UFFFFFFFF`},
		{"array_leading_comma", `arr = [,"a"]`, "unexpected comma in array"},
		{"array_double_comma", `arr = ["a", , "b"]`, "unexpected comma in array"},
		{"array_unquoted_short", `arr = [x]`, "expected quoted string, got x"},
		{"array_backtick", "arr = [`raw`]", "expected quoted string, got `raw`"},
		{"array_trailing_chars", `arr = ["a"b]`, `expected quoted string, got "a"b`},
		{"array_int_first", `arr = [1, "b"]`, "must be quoted string"},
		{"array_int_last", `arr = ["a", 2]`, "must be quoted string"},
		{"nested_array", "arr = [\n  [\"a\"]\n]", "must be quoted string"},
		{"trailing_bracket_after_array", `arr = ["a"] [`, "unsupported TOML literal"},
		{"bare_plus_sign", `n = +`, "unsupported TOML literal"},
		{"bare_minus_sign", `n = -`, "unsupported TOML literal"},
		{"leading_zero_int", `n = 007`, "unsupported TOML literal"},
		{"plus_leading_zero_int", `n = +07`, "unsupported TOML literal"},
		{"minus_leading_zero_int", `n = -00`, "unsupported TOML literal"},
		{"underscored_zero_int", `n = 0_0`, "unsupported TOML literal"},
		{"leading_underscore_int", `n = _10`, "unsupported TOML literal"},
		{"trailing_underscore_int", `n = 10_`, "unsupported TOML literal"},
		{"double_underscore_int", `n = 1__0`, "unsupported TOML literal"},
		{"sign_underscore_int", `n = -_1`, "unsupported TOML literal"},
		{"overflow_underscore_int", `n = 999999999999999999999_0`, "unsupported TOML literal"},
		{"overlong_underscore_int", `n = 1_2_3_4_5_6_7_8_9_0_1_2_3_4_5_6_7_8_9_0_1`, "unsupported TOML literal"},
		{"float_literal", `f = 3.14`, "unsupported TOML literal"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := tomlrig.Parse("err.toml", "/home/u", strings.NewReader(tc.in))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !errors.Is(err, tomlrig.ErrSyntax) {
				t.Fatalf("expected errors.Is(err, ErrSyntax) for %q, got %v", tc.name, err)
			}
			if _, ok := errors.AsType[*tomlrig.ParseError](err); !ok {
				t.Fatalf("expected *tomlrig.ParseError for %q, got %T", tc.name, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("name = \"forge\"\nport = 8080\ntls = true\nallow = [\"127.0.0.1\"]\n[profiles.local]\nrepo = \"~/a\"\n")
	f.Add("[a.b]\narr = [\n  \"x\\u00e9\",\n]\n[a]\nlabel = \"ok\"\n")
	f.Add("k = 'a' 'b'\n")
	f.Add("foo = \"bar\"\n[foo]\nbaz = 1\n")

	f.Fuzz(func(t *testing.T, input string) {
		// MaxConfigBytes is verified deterministically in TestParseRejections;
		// cap fuzz payloads so workers do not stall minimizing 1 MiB blobs.
		if len(input) > 4096 {
			return
		}
		doc, err := tomlrig.Parse("fuzz.toml", "/home/fuzz", strings.NewReader(input))
		if err != nil {
			if !errors.Is(err, tomlrig.ErrSyntax) {
				t.Fatalf("unexpected parse error sentinel: %v", err)
			}
			return
		}
		root := doc.Root()
		_ = root.Has("name")
		_ = root.Str("name", "default")
		_ = root.RequiredStr("service")
		_ = root.Path("dir", "~/fallback")
		_ = root.RequiredPath("root")
		_ = root.Int("port", 8080)
		_ = root.Bool("tls", false)
		_ = root.StrSlice("allow", []string{"127.0.0.1"})
		for _, sub := range doc.Subtables("profiles") {
			if sec, ok := doc.Table("profiles." + sub); ok {
				_ = sec.Path("repo", "")
			}
		}
		err1 := doc.VerifyExhausted()
		err2 := doc.VerifyExhausted()
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("VerifyExhausted nil mismatch: %v vs %v", err1, err2)
		}
		if err1 != nil && err1.Error() != err2.Error() {
			t.Fatalf("VerifyExhausted drift: %q vs %q", err1.Error(), err2.Error())
		}
	})
}

func BenchmarkParseAndBind(b *testing.B) {
	const payload = `
service = "mesotron-agent"
workers = 8
tls = true
allow = ["127.0.0.1", "::1"]
  
[storage]
root = "~/var/mesotron"
`
	b.ReportAllocs()
	for b.Loop() {
		doc, err := tomlrig.Parse("bench.toml", "/home/bench", strings.NewReader(payload))
		if err != nil {
			b.Fatal(err)
		}
		root := doc.Root()
		_ = root.RequiredStr("service")
		_ = root.Int("workers", 1)
		_ = root.Bool("tls", false)
		_ = root.StrSlice("allow", nil)
		if st, ok := doc.Table("storage"); ok {
			_ = st.RequiredPath("root")
		}
		if err := doc.VerifyExhausted(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseAndBindSubtables(b *testing.B) {
	const payload = `
service = "mesotron-agent"
workers = 1_024
tls = true
allow = ["127.0.0.1", "::1", "10.0.0.1"]
  
[storage]
root = "~/var/mesotron"
  
[profiles]
active = "prod"
  
[profiles.prod]
upstream = "127.0.0.1:8080"
`
	b.ReportAllocs()
	for b.Loop() {
		doc, err := tomlrig.Parse("bench.toml", "/home/bench", strings.NewReader(payload))
		if err != nil {
			b.Fatal(err)
		}
		root := doc.Root()
		_ = root.RequiredStr("service")
		_ = root.Int("workers", 1)
		_ = root.Bool("tls", false)
		_ = root.StrSlice("allow", nil)
		if st, ok := doc.Table("storage"); ok {
			_ = st.RequiredPath("root")
		}
		if pf, ok := doc.Table("profiles"); ok {
			_ = pf.RequiredStr("active")
		}
		if pr, ok := doc.Table("profiles.prod"); ok {
			_ = pr.RequiredStr("upstream")
		}
		if err := doc.VerifyExhausted(); err != nil {
			b.Fatal(err)
		}
	}
}
