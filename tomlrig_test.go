// SPDX-License-Identifier: Apache-2.0

package tomlrig_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/iotest"

	"github.com/mesotron-dev/tomlrig"
)

const sampleConfig = "# Global settings — owner's config # trailing hash\n" +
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
	"[storage]\n" +
	"data_dir = \"/var/lib/forge\"\n" +
	"empty_dir = \"\"\n\n" +
	"[profiles]\n" +
	"default = \"local\"\n\n" +
	"[profiles.oss]\n" +
	"repo = \"/srv/oss\"\n\n" +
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

func TestOpenAndOpenFS(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("service = \"forge\"\n"), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	// Open: invalid option fails before touching filesystem.
	if _, err := tomlrig.Open(filepath.Join(dir, "missing.toml"), tomlrig.WithMaxBytes(0)); !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrConfig for WithMaxBytes(0), got %v", err)
	}

	// Open: OS error does not match ErrConfig.
	_, missingErr := tomlrig.Open(filepath.Join(dir, "missing.toml"))
	if !errors.Is(missingErr, fs.ErrNotExist) || errors.Is(missingErr, tomlrig.ErrConfig) {
		t.Fatalf("expected fs.ErrNotExist without ErrConfig, got %v", missingErr)
	}

	doc, err := tomlrig.Open(cfgPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	assertEqual(t, "Open.Source", doc.Source(), cfgPath)
	assertEqual(t, "Open.service", doc.Root().RequiredStr("service"), "forge")
	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted: %v", err)
	}

	// OpenFS: invalid option, nil fs.FS, missing file, and confined (*os.Root).FS().
	if _, err := tomlrig.OpenFS(nil, "config.toml", tomlrig.WithMaxBytes(-1)); !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrConfig for WithMaxBytes(-1), got %v", err)
	}
	if _, err := tomlrig.OpenFS(nil, "config.toml"); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected fs.ErrInvalid for nil fs.FS, got %v", err)
	}

	memFS := fstest.MapFS{
		"app.toml": &fstest.MapFile{Data: []byte("workers = 4\n")},
	}
	if _, err := tomlrig.OpenFS(memFS, "absent.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected fs.ErrNotExist from MapFS, got %v", err)
	}
	memDoc, err := tomlrig.OpenFS(memFS, "app.toml")
	if err != nil {
		t.Fatalf("OpenFS(MapFS): %v", err)
	}
	assertEqual(t, "OpenFS.Source", memDoc.Source(), "app.toml")
	assertEqual(t, "OpenFS.workers", memDoc.Root().RequiredInt("workers"), 4)
	if err := memDoc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted(MapFS): %v", err)
	}

	rootDir, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("os.OpenRoot: %v", err)
	}
	defer rootDir.Close()

	if _, err := tomlrig.OpenFS(rootDir.FS(), "../escape.toml"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected fs.ErrInvalid for parent traversal, got %v", err)
	}
	confinedDoc, err := tomlrig.OpenFS(rootDir.FS(), "config.toml")
	if err != nil {
		t.Fatalf("OpenFS(rootDir.FS): %v", err)
	}
	assertEqual(t, "confined.service", confinedDoc.Root().RequiredStr("service"), "forge")
	if err := confinedDoc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted(rootDir): %v", err)
	}
}

func TestParseOptionsAndSourceDefaults(t *testing.T) {
	t.Parallel()

	if _, err := tomlrig.Parse("bad.toml", nil, tomlrig.WithMaxBytes(0)); !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrConfig for WithMaxBytes(0), got %v", err)
	}
	if _, err := tomlrig.Parse("nil.toml", nil); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected fs.ErrInvalid for nil io.Reader, got %v", err)
	}

	// Empty and whitespace-only source normalize to DefaultSource; nil Option ignored.
	for _, src := range []string{"", "   \t\n "} {
		doc, err := tomlrig.Parse(src, strings.NewReader("ok = true\n"), nil)
		if err != nil {
			t.Fatalf("Parse(%q): %v", src, err)
		}
		assertEqual(t, "DefaultSource", doc.Source(), tomlrig.DefaultSource)
		assertEqual(t, "ok", doc.Root().RequiredBool("ok"), true)
		if err := doc.VerifyExhausted(); err != nil {
			t.Fatalf("VerifyExhausted: %v", err)
		}
	}

	// Exact maxBytes boundary, last-option-wins, and math.MaxInt64 overflow guard.
	const twelveBytes = "port = 8080\n"
	exactDoc, err := tomlrig.Parse("exact.toml", strings.NewReader(twelveBytes), tomlrig.WithMaxBytes(4), tomlrig.WithMaxBytes(int64(len(twelveBytes))))
	if err != nil {
		t.Fatalf("expected exact 12-byte limit to succeed, got %v", err)
	}
	assertEqual(t, "exact.port", exactDoc.Root().RequiredInt("port"), 8080)

	_, tooSmallErr := tomlrig.Parse("small.toml", strings.NewReader(twelveBytes), tomlrig.WithMaxBytes(64), tomlrig.WithMaxBytes(int64(len(twelveBytes)-1)))
	if !errors.Is(tooSmallErr, tomlrig.ErrTooLarge) || !errors.Is(tooSmallErr, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrTooLarge and ErrConfig, got %v", tooSmallErr)
	}

	maxDoc, err := tomlrig.Parse("max.toml", strings.NewReader(twelveBytes), tomlrig.WithMaxBytes(math.MaxInt64))
	if err != nil {
		t.Fatalf("WithMaxBytes(math.MaxInt64) overflowed or failed: %v", err)
	}
	assertEqual(t, "max.port", maxDoc.Root().RequiredInt("port"), 8080)
}

func TestDecode(t *testing.T) {
	t.Parallel()

	type appCfg struct {
		Name string
		Port int64
	}

	if _, err := tomlrig.Decode[appCfg](nil, func(d *tomlrig.Document) appCfg { return appCfg{} }); !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrConfig for nil *Document, got %v", err)
	}

	doc, err := tomlrig.Parse("app.toml", strings.NewReader("name = \"relay\"\nport = 9000\nextra = true\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := tomlrig.Decode[appCfg](doc, nil); !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrConfig for nil decode func, got %v", err)
	}

	badCfg, err := tomlrig.Decode(doc, func(d *tomlrig.Document) appCfg {
		r := d.Root()
		return appCfg{
			Name: r.RequiredStr("name"),
			Port: r.RequiredInt("port"),
		}
	})
	if !errors.Is(err, tomlrig.ErrUnknownKey) || !errors.Is(err, tomlrig.ErrConfig) {
		t.Fatalf("expected ErrUnknownKey and ErrConfig, got %v", err)
	}
	assertEqual(t, "failed Decode returns zero struct", badCfg, appCfg{})

	cleanDoc, err := tomlrig.Parse("clean.toml", strings.NewReader("name = \"relay\"\nport = 9000\n"))
	if err != nil {
		t.Fatalf("Parse clean: %v", err)
	}
	got, err := tomlrig.Decode(cleanDoc, func(d *tomlrig.Document) appCfg {
		r := d.Root()
		return appCfg{
			Name: r.RequiredStr("name"),
			Port: r.RequiredInt("port"),
		}
	})
	if err != nil {
		t.Fatalf("Decode clean: %v", err)
	}
	assertEqual(t, "Decode result", got, appCfg{Name: "relay", Port: 9000})
}

func TestRootValuesAndRequiredAccessors(t *testing.T) {
	t.Parallel()

	doc, err := tomlrig.Parse("config.toml", strings.NewReader(sampleConfig))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	root := doc.Root()
	assertEqual(t, "Root.Name", root.Name(), "")
	assertEqual(t, "Root.Len", root.Len(), 14)
	assertEqual(t, "Has(000_before)", root.Has("000_before"), false)
	assertEqual(t, "Has(mmm_middle)", root.Has("mmm_middle"), false)
	assertEqual(t, "Has(zzz_after)", root.Has("zzz_after"), false)
	assertEqual(t, "Has(port)", root.Has("port"), true)

	assertEqual(t, "app_Name-01", root.RequiredStr("app_Name-01"), "forge")
	assertEqual(t, "raw_note", root.Str("raw_note", ""), "literal\t# not a comment")
	assertEqual(t, "escapes", root.Str("escapes", ""), "\b\t\n\f\r\"\\\u00e9\u03A9\U0001F680\t")
	assertEqual(t, "omitted_str", root.Str("omitted_str", "fallback"), "fallback")

	assertEqual(t, "enabled", root.RequiredBool("enabled"), true)
	assertEqual(t, "disabled", root.Bool("disabled", true), false)
	assertEqual(t, "omitted_bool", root.Bool("omitted_bool", true), true)

	assertEqual(t, "port", root.RequiredInt("port"), 8080)
	assertEqual(t, "min_i64", root.Int("min_i64", 0), math.MinInt64)
	assertEqual(t, "zero", root.Int("zero", 1), 0)
	assertEqual(t, "pos_zero", root.Int("pos_zero", 1), 0)
	assertEqual(t, "neg_zero", root.Int("neg_zero", 1), 0)
	assertEqual(t, "signed_pos", root.Int("signed_pos", 0), 42)
	assertEqual(t, "omitted_int", root.Int("omitted_int", 9000), 9000)

	if got := root.RequiredStrSlice("empty_tags"); got == nil || len(got) != 0 {
		t.Fatalf("empty_tags = %#v, want non-nil empty slice", got)
	}
	reqTags := root.RequiredStrSlice("single_tags")
	if !slices.Equal(reqTags, []string{"alpha", "beta"}) {
		t.Fatalf("single_tags = %#v", reqTags)
	}
	reqTags[0] = "mutated"
	assertEqual(t, "single_tags[0] immutable", root.StrSlice("single_tags", nil)[0], "alpha")

	if got := root.StrSlice("multi_tags", nil); !slices.Equal(got, []string{"one", "two[2]"}) {
		t.Fatalf("multi_tags = %#v", got)
	}
	if got := root.StrSlice("omitted_nil_slice", nil); got != nil {
		t.Fatalf("omitted_nil_slice = %#v, want nil", got)
	}
	defSlice := []string{"d1"}
	gotDef := root.StrSlice("omitted_slice", defSlice)
	defSlice[0] = "changed"
	assertEqual(t, "omitted_slice[0] cloned", gotDef[0], "d1")

	storage, ok := doc.Table("storage")
	assertEqual(t, "Table(storage)", ok, true)
	assertEqual(t, "storage.Name", storage.Name(), "storage")
	assertEqual(t, "storage.data_dir", storage.RequiredStr("data_dir"), "/var/lib/forge")
	assertEqual(t, "storage.empty_dir", storage.Str("empty_dir", "unused"), "")

	profiles, ok := doc.Table("profiles")
	assertEqual(t, "Table(profiles)", ok, true)
	assertEqual(t, "profiles.default", profiles.RequiredStr("default"), "local")
	for _, sub := range doc.Subtables("profiles") {
		tbl, exists := doc.Table("profiles." + sub)
		if !exists || tbl.RequiredStr("repo") == "" {
			t.Fatalf("profile %s missing repo", sub)
		}
	}

	child, ok := doc.Table("implicit_parent.only_child")
	assertEqual(t, "Table(implicit_parent.only_child)", ok, true)
	assertEqual(t, "child.flag", child.RequiredBool("flag"), true)

	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted: %v", err)
	}
}

func TestInspectionSubtablesAndZeroValues(t *testing.T) {
	t.Parallel()

	// 1. Zero-value Document and zero-value Table safety.
	var zeroDoc tomlrig.Document
	assertEqual(t, "zeroDoc.Source", zeroDoc.Source(), "")
	if zeroDoc.Tables() != nil || zeroDoc.Subtables("") != nil || zeroDoc.Subtables("x") != nil {
		t.Fatal("expected nil slices on zero-value Document")
	}
	if _, ok := zeroDoc.Table("x"); ok {
		t.Fatal("expected Table(x) == false on zero-value Document")
	}
	zRoot := zeroDoc.Root()
	assertEqual(t, "zRoot.Len", zRoot.Len(), 0)
	assertEqual(t, "zRoot.Has", zRoot.Has("k"), false)
	if zRoot.Keys() != nil {
		t.Fatal("expected nil Keys() on zero-value Document.Root()")
	}
	if err := zeroDoc.VerifyExhausted(); err != nil {
		t.Fatalf("expected nil VerifyExhausted on untouched zeroDoc, got %v", err)
	}
	_ = zRoot.RequiredInt("port")
	if !errors.Is(zeroDoc.VerifyExhausted(), tomlrig.ErrMissingRequired) {
		t.Fatal("expected ErrMissingRequired recorded onto zero-value Document")
	}

	var zeroTbl tomlrig.Table
	assertEqual(t, "zeroTbl.Name", zeroTbl.Name(), "")
	assertEqual(t, "zeroTbl.Len", zeroTbl.Len(), 0)
	assertEqual(t, "zeroTbl.Has", zeroTbl.Has("k"), false)
	if zeroTbl.Keys() != nil {
		t.Fatal("expected nil Keys() on zero-value Table")
	}
	assertEqual(t, "zeroTbl.RequiredStr", zeroTbl.RequiredStr("s"), "")
	assertEqual(t, "zeroTbl.RequiredBool", zeroTbl.RequiredBool("b"), false)
	assertEqual(t, "zeroTbl.RequiredInt", zeroTbl.RequiredInt("i"), 0)
	if zeroTbl.RequiredStrSlice("a") != nil {
		t.Fatal("expected nil RequiredStrSlice on zero-value Table")
	}

	// 2. Empty and root-only documents: Table("") must return false without consuming root.
	emptyDoc, err := tomlrig.Parse("empty.toml", strings.NewReader(""))
	if err != nil {
		t.Fatalf("Parse empty: %v", err)
	}
	if emptyDoc.Tables() != nil || emptyDoc.Subtables("") != nil || emptyDoc.Root().Keys() != nil {
		t.Fatal("expected nil inspection slices on empty document")
	}
	if err := emptyDoc.VerifyExhausted(); err != nil {
		t.Fatalf("empty VerifyExhausted: %v", err)
	}

	rootOnlyDoc, err := tomlrig.Parse("root.toml", strings.NewReader("k = \"v\"\n"))
	if err != nil {
		t.Fatalf("Parse rootOnly: %v", err)
	}
	if emptyLookup, ok := rootOnlyDoc.Table(""); ok || emptyLookup.Name() != "" || emptyLookup.Len() != 0 {
		t.Fatalf("Table(\"\") = (%+v, %v), want empty false", emptyLookup, ok)
	}
	if !errors.Is(rootOnlyDoc.VerifyExhausted(), tomlrig.ErrUnknownKey) {
		t.Fatal("Table(\"\") must not mark root key consumed")
	}

	// 3. Multi-table inspection, ASCII boundary ordering ('-' < '.' < '_'),
	// interior-tab header parsing, tab/space-only blank lines, and dynamic map keys.
	const src = `
[empty]

[env]
Z_VAR = "last"
A_VAR = "first"
M_VAR = "mid"

[profiles-v2]
mode = "v2"

[profiles.oss]
repo = "/oss"

[profiles.local]
repo = "/local"

[profiles]
default = "local"

[profiles_extra]
note = "after-dot"

[ spaced . child ]
label = "trimmed"

[implicit_parent.only_child]
flag = true
` + "\n\t[tab\t.\tchild]\t\n\tlabel\t=\t\"tabbed\"\t\n   \n\t\n"

	doc, err := tomlrig.Parse("inspect.toml", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse inspect.toml: %v", err)
	}

	wantAll := []string{
		"empty",
		"env",
		"implicit_parent.only_child",
		"profiles",
		"profiles-v2",
		"profiles.local",
		"profiles.oss",
		"profiles_extra",
		"spaced.child",
		"tab.child",
	}
	if got := doc.Tables(); !slices.Equal(got, wantAll) {
		t.Fatalf("Tables() = %#v, want %#v", got, wantAll)
	}
	wantTop := []string{"empty", "env", "profiles", "profiles-v2", "profiles_extra"}
	if got := doc.Subtables(""); !slices.Equal(got, wantTop) {
		t.Fatalf("Subtables(\"\") = %#v, want %#v", got, wantTop)
	}
	if got := doc.Subtables("profiles"); !slices.Equal(got, []string{"local", "oss"}) {
		t.Fatalf("Subtables(profiles) = %#v", got)
	}
	if got := doc.Subtables("zzz_after_all"); got != nil {
		t.Fatalf("Subtables(zzz_after_all) = %#v, want nil", got)
	}
	if _, ok := doc.Table("implicit_parent"); ok {
		t.Fatal("expected implicit_parent Table lookup to report false")
	}
	if got := doc.Subtables("implicit_parent"); !slices.Equal(got, []string{"only_child"}) {
		t.Fatalf("Subtables(implicit_parent) = %#v", got)
	}

	// Tables() and Keys() must not mark entries consumed.
	emptyTbl, ok := doc.Table("empty")
	assertEqual(t, "Table(empty)", ok, true)
	assertEqual(t, "empty.Len", emptyTbl.Len(), 0)
	if emptyTbl.Keys() != nil {
		t.Fatalf("empty.Keys() = %#v, want nil", emptyTbl.Keys())
	}

	envTbl, ok := doc.Table("env")
	assertEqual(t, "Table(env)", ok, true)
	assertEqual(t, "env.Len", envTbl.Len(), 3)
	if gotKeys := envTbl.Keys(); !slices.Equal(gotKeys, []string{"A_VAR", "M_VAR", "Z_VAR"}) {
		t.Fatalf("env.Keys() = %#v", gotKeys)
	}
	for _, k := range envTbl.Keys() {
		_ = envTbl.RequiredStr(k)
	}

	if tbl, ok := doc.Table("profiles"); !ok || tbl.RequiredStr("default") != "local" {
		t.Fatal("failed reading [profiles]")
	}
	if tbl, ok := doc.Table("profiles-v2"); !ok || tbl.RequiredStr("mode") != "v2" {
		t.Fatal("failed reading [profiles-v2]")
	}
	for _, sub := range []string{"local", "oss"} {
		if tbl, ok := doc.Table("profiles." + sub); !ok || tbl.RequiredStr("repo") == "" {
			t.Fatalf("failed reading [profiles.%s]", sub)
		}
	}
	if tbl, ok := doc.Table("profiles_extra"); !ok || tbl.RequiredStr("note") != "after-dot" {
		t.Fatal("failed reading [profiles_extra]")
	}
	if tbl, ok := doc.Table("spaced.child"); !ok || tbl.RequiredStr("label") != "trimmed" {
		t.Fatal("failed reading [spaced.child]")
	}
	if tbl, ok := doc.Table("tab.child"); !ok || tbl.RequiredStr("label") != "tabbed" {
		t.Fatal("failed reading [tab.child]")
	}
	if tbl, ok := doc.Table("implicit_parent.only_child"); !ok || !tbl.RequiredBool("flag") {
		t.Fatal("failed reading [implicit_parent.only_child]")
	}

	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted: %v", err)
	}
}

func TestScopePromotionThresholds(t *testing.T) {
	t.Parallel()

	// 1. Two tables with >= 20 keys each: exercises linear dup check (<16), map promotion
	// (==16, seenKeys == nil), map lookup (>16), clear(seenKeys) on table close, and
	// seenKeys map reuse (==16, seenKeys != nil) on the second table, plus sortEntries (>16).
	var sb strings.Builder
	sb.WriteString("[alpha]\n")
	for i := range 20 {
		fmt.Fprintf(&sb, "k%02d = %d\n", i, i)
	}
	sb.WriteString("[beta]\n")
	for i := range 20 {
		fmt.Fprintf(&sb, "k%02d = %d\n", i, i*10)
	}

	doc, err := tomlrig.Parse("large_tables.toml", strings.NewReader(sb.String()))
	if err != nil {
		t.Fatalf("Parse two 20-key tables: %v", err)
	}
	for _, tblName := range []string{"alpha", "beta"} {
		tbl, ok := doc.Table(tblName)
		if !ok || tbl.Len() != 20 {
			t.Fatalf("Table(%s) len = %d, ok = %v", tblName, tbl.Len(), ok)
		}
		for _, k := range tbl.Keys() {
			_ = tbl.RequiredInt(k)
		}
	}
	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted two 20-key tables: %v", err)
	}

	// 2. Duplicate key right at index 16 (promotion boundary) and index 17 (post-promotion).
	for _, totalUnique := range []int{16, 17} {
		var dupBuf strings.Builder
		for i := range totalUnique {
			fmt.Fprintf(&dupBuf, "k%02d = %d\n", i, i)
		}
		dupBuf.WriteString("k05 = 999\n")
		_, dupErr := tomlrig.Parse("dup_large.toml", strings.NewReader(dupBuf.String()))
		if !errors.Is(dupErr, tomlrig.ErrSyntax) || !strings.Contains(dupErr.Error(), `duplicate key "k05"`) {
			t.Fatalf("totalUnique=%d: expected duplicate key k05, got %v", totalUnique, dupErr)
		}
	}

	// 3. >= 20 explicit tables: exercises tableIdx map promotion (>16 tables), sortSlots (>16),
	// tableIdx misses (-1), tableIdx hits, and binary-search hit/miss lookups on explicit tables.
	var manyTbls strings.Builder
	for i := range 20 {
		fmt.Fprintf(&manyTbls, "[t%02d]\nv = %d\n", i, i)
	}
	manyTbls.WriteString("[t02.sub]\nv = 99\n")

	manyDoc, err := tomlrig.Parse("many_tables.toml", strings.NewReader(manyTbls.String()))
	if err != nil {
		t.Fatalf("Parse many_tables.toml: %v", err)
	}
	assertEqual(t, "len(Tables)", len(manyDoc.Tables()), 21)
	if _, ok := manyDoc.Table("t05"); !ok {
		t.Fatal("expected Table(t05) == true")
	}
	if _, ok := manyDoc.Table("m_absent"); ok {
		t.Fatal("expected Table(m_absent) == false")
	}
	if _, ok := manyDoc.Table("zzz_absent"); ok {
		t.Fatal("expected Table(zzz_absent) == false")
	}

	manyTbls.WriteString("[t03]\nv = 1\n")
	_, dupTblErr := tomlrig.Parse("dup_many_tables.toml", strings.NewReader(manyTbls.String()))
	if !errors.Is(dupTblErr, tomlrig.ErrSyntax) || !strings.Contains(dupTblErr.Error(), "duplicate table header [t03]") {
		t.Fatalf("expected duplicate [t03] after tableIdx promotion, got %v", dupTblErr)
	}

	// 4. 70-key 2-table reallocation test: forces p.entries growth past the 64-entry
	// pre-size cap, verifying finalize() 3-index re-binding and pre-growth ancestor
	// key-conflict detection inside findKeyConflict.
	var growBuf strings.Builder
	growBuf.WriteString("[parent]\n")
	for i := range 35 {
		fmt.Fprintf(&growBuf, "p%02d = %d\n", i, i)
	}
	growBuf.WriteString("[parent.child]\n")
	for i := range 35 {
		fmt.Fprintf(&growBuf, "c%02d = %d\n", i, i)
	}
	growDoc, err := tomlrig.Parse("rebind.toml", strings.NewReader(growBuf.String()))
	if err != nil {
		t.Fatalf("Parse 70-key reallocation test: %v", err)
	}
	for _, spec := range []struct {
		name   string
		prefix string
	}{
		{"parent", "p"},
		{"parent.child", "c"},
	} {
		tbl, ok := growDoc.Table(spec.name)
		if !ok || tbl.Len() != 35 {
			t.Fatalf("Table(%s) len = %d, ok = %v", spec.name, tbl.Len(), ok)
		}
		for i := range 35 {
			key := fmt.Sprintf("%s%02d", spec.prefix, i)
			assertEqual(t, spec.name+"."+key, tbl.RequiredInt(key), int64(i))
		}
	}
	if err := growDoc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted 70-key test: %v", err)
	}

	growBuf.WriteString("[parent.p05]\nx = 1\n")
	_, growConflictErr := tomlrig.Parse("rebind_conflict.toml", strings.NewReader(growBuf.String()))
	if !errors.Is(growConflictErr, tomlrig.ErrSyntax) || !strings.Contains(growConflictErr.Error(), `table [parent.p05] conflicts with key "parent.p05"`) {
		t.Fatalf("expected post-reallocation conflict with parent.p05, got %v", growConflictErr)
	}
}

func TestValidationErrorsAndKinds(t *testing.T) {
	t.Parallel()

	// ValidationKind.String() MC/DC coverage: valid entries, index 0 (""), and out-of-bounds.
	kindCases := []struct {
		kind tomlrig.ValidationKind
		want string
	}{
		{tomlrig.ValidationKind(0), "ValidationKind(0)"},
		{tomlrig.KindTypeMismatch, "type_mismatch"},
		{tomlrig.KindMissingRequired, "missing_required"},
		{tomlrig.KindEmptyRequired, "empty_required"},
		{tomlrig.KindUnknownTable, "unknown_table"},
		{tomlrig.KindUnknownKey, "unknown_key"},
		{tomlrig.ValidationKind(99), "ValidationKind(99)"},
	}
	for _, kc := range kindCases {
		assertEqual(t, "ValidationKind.String", kc.kind.String(), kc.want)
	}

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
	doc, err := tomlrig.Parse("check.toml", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if subs := doc.Subtables("tree"); len(subs) != 0 {
		t.Fatalf("expected no direct subtables under tree, got %#v", subs)
	}

	root := doc.Root()
	assertEqual(t, "Str mismatch fallback", root.Str("bad_str", "fb"), "fb")
	assertEqual(t, "RequiredStr mismatch", root.RequiredStr("bad_str"), "")
	assertEqual(t, "RequiredStr blank", root.RequiredStr("blank_str"), "")
	assertEqual(t, "RequiredStr missing", root.RequiredStr("missing_req_str"), "")

	assertEqual(t, "Bool mismatch fallback", root.Bool("bad_bool", true), true)
	assertEqual(t, "RequiredBool mismatch", root.RequiredBool("bad_bool"), false)
	assertEqual(t, "RequiredBool missing", root.RequiredBool("missing_req_bool"), false)

	assertEqual(t, "Int mismatch fallback", root.Int("bad_int", 7), 7)
	assertEqual(t, "RequiredInt mismatch", root.RequiredInt("bad_int"), 0)
	assertEqual(t, "RequiredInt missing", root.RequiredInt("missing_req_int"), 0)

	if got := root.StrSlice("bad_slice", []string{"fb"}); !slices.Equal(got, []string{"fb"}) {
		t.Fatalf("StrSlice mismatch fallback = %#v", got)
	}
	if got := root.RequiredStrSlice("bad_slice"); got != nil {
		t.Fatalf("RequiredStrSlice mismatch = %#v, want nil", got)
	}
	if got := root.RequiredStrSlice("missing_req_slice"); got != nil {
		t.Fatalf("RequiredStrSlice missing = %#v, want nil", got)
	}

	absent, ok := doc.Table("absent")
	assertEqual(t, "Table(absent)", ok, false)
	assertEqual(t, "absent.Name", absent.Name(), "absent")
	assertEqual(t, "absent.Len", absent.Len(), 0)
	assertEqual(t, "absent.Has", absent.Has("any"), false)
	if absent.Keys() != nil {
		t.Fatal("expected nil Keys() on absent table")
	}
	assertEqual(t, "absent.Str", absent.Str("k", "def"), "def")
	assertEqual(t, "absent.RequiredInt", absent.RequiredInt("port"), 0)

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
		tomlrig.ErrConfig,
		tomlrig.ErrTypeMismatch,
		tomlrig.ErrMissingRequired,
		tomlrig.ErrUnknownTable,
		tomlrig.ErrUnknownKey,
	} {
		if !errors.Is(firstErr, sentinel) {
			t.Errorf("expected errors.Is(firstErr, %v) to be true", sentinel)
		}
	}
	if errors.Is(firstErr, tomlrig.ErrSyntax) {
		t.Fatal("validation error must not match ErrSyntax")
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
		`check.toml (missing_req_str): required non-empty string missing`,
		`check.toml:5 (bad_bool): expected boolean`,
		`check.toml (missing_req_bool): required boolean missing`,
		`check.toml:6 (bad_int): expected integer`,
		`check.toml (missing_req_int): required integer missing`,
		`check.toml:7 (bad_slice): expected string array`,
		`check.toml (missing_req_slice): required string array missing`,
		`check.toml (absent.port): required integer missing`,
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

func TestUnclosedArrayAndPostSubtableParent(t *testing.T) {
	t.Parallel()

	_, err := tomlrig.Parse("arr.toml", strings.NewReader("origins = [\n  \"https://mesotron.dev\","))
	pe, ok := errors.AsType[*tomlrig.ParseError](err)
	if !ok {
		t.Fatalf("expected *tomlrig.ParseError, got %T (%v)", err, err)
	}
	assertEqual(t, "ParseError.Line", pe.Line, 1)
	assertEqual(t, "ParseError.Key", pe.Key, "origins")
	assertEqual(t, "ParseError.Error", pe.Error(), "arr.toml:1 (origins): unclosed array")

	// Defining [a] with a non-conflicting key after [a.b] must succeed (MC/DC false branch of hasSubtableConflict).
	doc, err := tomlrig.Parse("parent_after.toml", strings.NewReader("[a.b]\nx = 1\n[a]\nother = \"ok\"\n"))
	if err != nil {
		t.Fatalf("expected non-conflicting parent key after subtable to succeed, got %v", err)
	}
	aTbl, _ := doc.Table("a")
	abTbl, _ := doc.Table("a.b")
	assertEqual(t, "a.other", aTbl.RequiredStr("other"), "ok")
	assertEqual(t, "a.b.x", abTbl.RequiredInt("x"), 1)
	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted: %v", err)
	}
}

func TestParseRejections(t *testing.T) {
	t.Parallel()

	diskErr := errors.New("disk fault")
	_, ioErr := tomlrig.Parse("", iotest.ErrReader(diskErr))
	if !errors.Is(ioErr, diskErr) || errors.Is(ioErr, tomlrig.ErrConfig) {
		t.Fatalf("expected wrapped diskErr without ErrConfig, got %v", ioErr)
	}
	if !strings.HasPrefix(ioErr.Error(), tomlrig.DefaultSource+": read:") {
		t.Fatalf("expected DefaultSource prefix on stream read error, got %q", ioErr.Error())
	}
	if _, ok := errors.AsType[*tomlrig.ParseError](ioErr); ok {
		t.Fatalf("expected reader I/O error not to wrap *tomlrig.ParseError, got %T", ioErr)
	}

	oversized := strings.Repeat("a", tomlrig.DefaultMaxBytes+1)
	_, sizeErr := tomlrig.Parse("big.toml", strings.NewReader(oversized))
	if !errors.Is(sizeErr, tomlrig.ErrTooLarge) || !errors.Is(sizeErr, tomlrig.ErrConfig) || errors.Is(sizeErr, tomlrig.ErrSyntax) {
		t.Fatalf("expected ErrTooLarge and ErrConfig (not ErrSyntax), got %v", sizeErr)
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
		{"bool_true_prefix_ident", `b = truthy`, "unsupported TOML literal"},
		{"bool_false_prefix_ident", `b = falsy`, "unsupported TOML literal"},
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
		{"signed_non_digit", `n = +abc`, "unsupported TOML literal"},
		{"leading_zero_int", `n = 007`, "unsupported TOML literal"},
		{"plus_leading_zero_int", `n = +07`, "unsupported TOML literal"},
		{"minus_leading_zero_int", `n = -00`, "unsupported TOML literal"},
		{"underscored_zero_int", `n = 0_0`, "unsupported TOML literal"},
		{"leading_underscore_int", `n = _10`, "unsupported TOML literal"},
		{"trailing_underscore_int", `n = 10_`, "unsupported TOML literal"},
		{"double_underscore_int", `n = 1__0`, "unsupported TOML literal"},
		{"non_digit_before_underscore_int", `n = 1a_2`, "unsupported TOML literal"},
		{"non_digit_after_valid_underscore_int", `n = 1_2b`, "unsupported TOML literal"},
		{"sign_underscore_int", `n = -_1`, "unsupported TOML literal"},
		{"overflow_underscore_int", `n = 999999999999999999999_0`, "unsupported TOML literal"},
		{"overlong_underscore_int", `n = 1_2_3_4_5_6_7_8_9_0_1_2_3_4_5_6_7_8_9_0_1`, "unsupported TOML literal"},
		{"float_literal", `f = 3.14`, "unsupported TOML literal"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := tomlrig.Parse("err.toml", strings.NewReader(tc.in))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !errors.Is(err, tomlrig.ErrSyntax) || !errors.Is(err, tomlrig.ErrConfig) {
				t.Fatalf("expected ErrSyntax and ErrConfig for %q, got %v", tc.name, err)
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
	f.Add("name = \"forge\"\nport = 8080\ntls = true\nallow = [\"127.0.0.1\"]\n[profiles.local]\nrepo = \"/srv/a\"\n")
	f.Add("[a.b]\narr = [\n  \"x\\u00e9\",\n]\n[a]\nlabel = \"ok\"\n")
	f.Add("k = 'a' 'b'\n")
	f.Add("foo = \"bar\"\n[foo]\nbaz = 1\n")

	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 4096 {
			return
		}
		doc, err := tomlrig.Parse("", strings.NewReader(input))
		if err != nil {
			if !errors.Is(err, tomlrig.ErrSyntax) || !errors.Is(err, tomlrig.ErrConfig) {
				t.Fatalf("unexpected parse error sentinel: %v", err)
			}
			return
		}
		_ = doc.Source()
		_ = doc.Tables()
		_ = doc.Subtables("")

		root := doc.Root()
		_ = root.Name()
		_ = root.Len()
		_ = root.Keys()
		_ = root.Has("name")
		_ = root.Str("name", "default")
		_ = root.RequiredStr("service")
		_ = root.Int("port", 8080)
		_ = root.RequiredInt("workers")
		_ = root.Bool("tls", false)
		_ = root.RequiredBool("enabled")
		_ = root.StrSlice("allow", []string{"127.0.0.1"})
		_ = root.RequiredStrSlice("origins")

		for _, sub := range doc.Subtables("profiles") {
			if tbl, ok := doc.Table("profiles." + sub); ok {
				_ = tbl.Keys()
				_ = tbl.Str("repo", "")
			}
		}

		err1 := doc.VerifyExhausted()
		err2 := doc.VerifyExhausted()
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("VerifyExhausted nil mismatch: %v vs %v", err1, err2)
		}
		if err1 != nil {
			if !errors.Is(err1, tomlrig.ErrConfig) {
				t.Fatalf("VerifyExhausted error missing ErrConfig: %v", err1)
			}
			if err1.Error() != err2.Error() {
				t.Fatalf("VerifyExhausted drift: %q vs %q", err1.Error(), err2.Error())
			}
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
root = "/var/lib/mesotron"
`
	b.ReportAllocs()
	for b.Loop() {
		doc, err := tomlrig.Parse("bench.toml", strings.NewReader(payload))
		if err != nil {
			b.Fatal(err)
		}
		root := doc.Root()
		_ = root.RequiredStr("service")
		_ = root.Int("workers", 1)
		_ = root.Bool("tls", false)
		_ = root.StrSlice("allow", nil)
		if st, ok := doc.Table("storage"); ok {
			_ = st.RequiredStr("root")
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
root = "/var/lib/mesotron"

[profiles]
active = "prod"

[profiles.prod]
upstream = "127.0.0.1:8080"
`
	b.ReportAllocs()
	for b.Loop() {
		doc, err := tomlrig.Parse("bench.toml", strings.NewReader(payload))
		if err != nil {
			b.Fatal(err)
		}
		root := doc.Root()
		_ = root.RequiredStr("service")
		_ = root.Int("workers", 1)
		_ = root.Bool("tls", false)
		_ = root.StrSlice("allow", nil)
		if st, ok := doc.Table("storage"); ok {
			_ = st.RequiredStr("root")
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
