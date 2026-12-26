// SPDX-License-Identifier: Apache-2.0

package tomlrig_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mesotron-dev/tomlrig"
)

func TestTestdataServiceFixture(t *testing.T) {
	t.Parallel()

	// 1. Direct path ingress via tomlrig.Open.
	openDoc, err := tomlrig.Open(filepath.Join("testdata", "service.toml"))
	if err != nil {
		t.Fatalf("Open(testdata/service.toml): %v", err)
	}
	if got := openDoc.Root().RequiredStr("service"); got != "mesotron-relay" {
		t.Fatalf("service = %q, want %q", got, "mesotron-relay")
	}

	// 2. Confined directory ingress via os.OpenRoot + tomlrig.Parse.
	tdRoot, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatalf("os.OpenRoot(testdata): %v", err)
	}
	defer tdRoot.Close()

	f, err := tdRoot.Open("service.toml")
	if err != nil {
		t.Fatalf("tdRoot.Open(service.toml): %v", err)
	}
	defer f.Close()

	doc, err := tomlrig.Parse("service.toml", "/home/forge", f)
	if err != nil {
		t.Fatalf("Parse(service.toml): %v", err)
	}
	assertServiceFixture(t, doc)

	// 3. CRLF invariance check on the same fixture payload.
	raw, err := tdRoot.ReadFile("service.toml")
	if err != nil {
		t.Fatalf("tdRoot.ReadFile(service.toml): %v", err)
	}
	crlfBytes := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
	crlfDoc, err := tomlrig.Parse("service.toml", "/home/forge", bytes.NewReader(crlfBytes))
	if err != nil {
		t.Fatalf("Parse(CRLF service.toml): %v", err)
	}
	assertServiceFixture(t, crlfDoc)
}

func assertServiceFixture(t *testing.T, doc *tomlrig.Document) {
	t.Helper()

	root := doc.Root()
	if got := root.RequiredStr("service"); got != "mesotron-relay" {
		t.Fatalf("service = %q", got)
	}
	if got := root.Int("listen_port", 0); got != 9442 {
		t.Fatalf("listen_port = %d, want 9442", got)
	}
	if !root.Bool("tls_enabled", false) {
		t.Fatal("tls_enabled = false, want true")
	}
	wantOrigins := []string{"https://mesotron.dev", "https://pkg.mesotron.dev"}
	if got := root.StrSlice("allowed_origins", nil); !reflect.DeepEqual(got, wantOrigins) {
		t.Fatalf("allowed_origins = %#v, want %#v", got, wantOrigins)
	}

	storage, ok := doc.Table("storage")
	if !ok {
		t.Fatal("missing [storage] table")
	}
	if got := storage.RequiredPath("data_dir"); got != filepath.Clean("/home/forge/var/lib/mesotron") {
		t.Fatalf("data_dir = %q", got)
	}
	if got := storage.RequiredPath("spool_dir"); got != filepath.Clean("/var/spool/mesotron") {
		t.Fatalf("spool_dir = %q", got)
	}

	profiles, ok := doc.Table("profiles")
	if !ok || profiles.RequiredStr("active") != "prod" {
		t.Fatal("unexpected [profiles] active value")
	}
	subs := doc.Subtables("profiles")
	if !reflect.DeepEqual(subs, []string{"prod", "staging"}) {
		t.Fatalf("Subtables(profiles) = %#v", subs)
	}
	for _, name := range subs {
		p, exists := doc.Table("profiles." + name)
		if !exists {
			t.Fatalf("missing profile %q", name)
		}
		_ = p.RequiredStr("upstream")
		_ = p.Int("retries", 0)
	}

	if err := doc.VerifyExhausted(); err != nil {
		t.Fatalf("VerifyExhausted: %v", err)
	}
}

func TestTestdataDiagnosticsFixture(t *testing.T) {
	t.Parallel()

	tdRoot, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatalf("os.OpenRoot(testdata): %v", err)
	}
	defer tdRoot.Close()

	f, err := tdRoot.Open("invalid_diagnostics.toml")
	if err != nil {
		t.Fatalf("tdRoot.Open(invalid_diagnostics.toml): %v", err)
	}
	defer f.Close()

	doc, err := tomlrig.Parse("invalid_diagnostics.toml", "/home/forge", f)
	if err != nil {
		t.Fatalf("Parse(invalid_diagnostics.toml): %v", err)
	}

	root := doc.Root()
	_ = root.RequiredStr("service")
	_ = root.Int("listen_port", 8080)
	_ = root.RequiredStr("missing_token")

	if storage, ok := doc.Table("storage"); ok {
		_ = storage.RequiredPath("data_dir")
	}

	vErr := doc.VerifyExhausted()
	if vErr == nil {
		t.Fatal("expected VerifyExhausted error, got nil")
	}

	for _, sentinel := range []error{
		tomlrig.ErrMissingRequired,
		tomlrig.ErrTypeMismatch,
		tomlrig.ErrUnknownTable,
		tomlrig.ErrUnknownKey,
	} {
		if !errors.Is(vErr, sentinel) {
			t.Errorf("expected errors.Is(vErr, %v) to be true", sentinel)
		}
	}

	wantLines := []string{
		`invalid_diagnostics.toml:2 (service): required non-empty string is empty`,
		`invalid_diagnostics.toml:3 (listen_port): expected integer`,
		`invalid_diagnostics.toml (missing_token): required non-empty string missing`,
		`invalid_diagnostics.toml:7 (storage.data_dir): expected string`,
		`invalid_diagnostics.toml:9: unknown configuration table [deprecated_table]`,
		`invalid_diagnostics.toml:4: unknown configuration key "extra_root_key"`,
	}
	got := vErr.Error()
	for _, want := range wantLines {
		if !strings.Contains(got, want) {
			t.Errorf("missing diagnostic %q in:\n%s", want, got)
		}
	}
}
