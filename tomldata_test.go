// SPDX-License-Identifier: Apache-2.0

package tomlrig_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mesotron-dev/tomlrig"
)

type serviceFixtureConfig struct {
	Service        string
	DataDir        string
	SpoolDir       string
	ActiveProfile  string
	AllowedOrigins []string
	Profiles       map[string]profileFixtureConfig
	ListenPort     int64
	TLSEnabled     bool
}

type profileFixtureConfig struct {
	Upstream string
	Retries  int64
}

func decodeServiceFixture(doc *tomlrig.Document) serviceFixtureConfig {
	root := doc.Root()
	cfg := serviceFixtureConfig{
		Service:        root.RequiredStr("service"),
		ListenPort:     root.RequiredInt("listen_port"),
		TLSEnabled:     root.RequiredBool("tls_enabled"),
		AllowedOrigins: root.RequiredStrSlice("allowed_origins"),
		Profiles:       make(map[string]profileFixtureConfig),
	}
	if storage, ok := doc.Table("storage"); ok {
		cfg.DataDir = storage.RequiredStr("data_dir")
		cfg.SpoolDir = storage.RequiredStr("spool_dir")
	}
	if profiles, ok := doc.Table("profiles"); ok {
		cfg.ActiveProfile = profiles.RequiredStr("active")
	}
	for _, name := range doc.Subtables("profiles") {
		if p, ok := doc.Table("profiles." + name); ok {
			cfg.Profiles[name] = profileFixtureConfig{
				Upstream: p.RequiredStr("upstream"),
				Retries:  p.RequiredInt("retries"),
			}
		}
	}
	return cfg
}

func TestTestdataServiceFixture(t *testing.T) {
	t.Parallel()

	// 1. Direct path ingress via tomlrig.Open + tomlrig.Decode.
	openDoc, err := tomlrig.Open(filepath.Join("testdata", "service.toml"))
	if err != nil {
		t.Fatalf("Open(testdata/service.toml): %v", err)
	}
	openCfg, err := tomlrig.Decode(openDoc, decodeServiceFixture)
	if err != nil {
		t.Fatalf("Decode(testdata/service.toml): %v", err)
	}
	assertServiceConfig(t, openCfg)

	// 2. Confined directory ingress via (*os.Root).FS() + tomlrig.OpenFS.
	tdRoot, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatalf("os.OpenRoot(testdata): %v", err)
	}
	defer tdRoot.Close()

	doc, err := tomlrig.OpenFS(tdRoot.FS(), "service.toml")
	if err != nil {
		t.Fatalf("OpenFS(service.toml): %v", err)
	}
	if doc.Source() != "service.toml" {
		t.Fatalf("Source() = %q, want %q", doc.Source(), "service.toml")
	}
	wantTables := []string{"profiles", "profiles.prod", "profiles.staging", "storage"}
	if got := doc.Tables(); !slices.Equal(got, wantTables) {
		t.Fatalf("Tables() = %#v, want %#v", got, wantTables)
	}
	if got := doc.Subtables(""); !slices.Equal(got, []string{"profiles", "storage"}) {
		t.Fatalf("Subtables(\"\") = %#v", got)
	}
	fsCfg, err := tomlrig.Decode(doc, decodeServiceFixture)
	if err != nil {
		t.Fatalf("Decode(OpenFS service.toml): %v", err)
	}
	assertServiceConfig(t, fsCfg)

	// 3. CRLF invariance check on the same fixture payload via tomlrig.Parse.
	raw, err := tdRoot.ReadFile("service.toml")
	if err != nil {
		t.Fatalf("tdRoot.ReadFile(service.toml): %v", err)
	}
	crlfBytes := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
	crlfDoc, err := tomlrig.Parse("service.toml", bytes.NewReader(crlfBytes))
	if err != nil {
		t.Fatalf("Parse(CRLF service.toml): %v", err)
	}
	crlfCfg, err := tomlrig.Decode(crlfDoc, decodeServiceFixture)
	if err != nil {
		t.Fatalf("Decode(CRLF service.toml): %v", err)
	}
	assertServiceConfig(t, crlfCfg)
}

func assertServiceConfig(t *testing.T, cfg serviceFixtureConfig) {
	t.Helper()

	if cfg.Service != "mesotron-relay" {
		t.Fatalf("Service = %q, want %q", cfg.Service, "mesotron-relay")
	}
	if cfg.ListenPort != 9442 {
		t.Fatalf("ListenPort = %d, want 9442", cfg.ListenPort)
	}
	if !cfg.TLSEnabled {
		t.Fatal("TLSEnabled = false, want true")
	}
	wantOrigins := []string{"https://mesotron.dev", "https://pkg.mesotron.dev"}
	if !slices.Equal(cfg.AllowedOrigins, wantOrigins) {
		t.Fatalf("AllowedOrigins = %#v, want %#v", cfg.AllowedOrigins, wantOrigins)
	}
	if cfg.DataDir != "/var/lib/mesotron" {
		t.Fatalf("DataDir = %q, want /var/lib/mesotron", cfg.DataDir)
	}
	if cfg.SpoolDir != "/var/spool/mesotron" {
		t.Fatalf("SpoolDir = %q, want /var/spool/mesotron", cfg.SpoolDir)
	}
	if cfg.ActiveProfile != "prod" {
		t.Fatalf("ActiveProfile = %q, want prod", cfg.ActiveProfile)
	}
	if cfg.Profiles["prod"] != (profileFixtureConfig{Upstream: "127.0.0.1:8080", Retries: 3}) {
		t.Fatalf("Profiles[prod] = %+v", cfg.Profiles["prod"])
	}
	if cfg.Profiles["staging"] != (profileFixtureConfig{Upstream: "127.0.0.1:18080", Retries: 1}) {
		t.Fatalf("Profiles[staging] = %+v", cfg.Profiles["staging"])
	}
}

func TestTestdataDiagnosticsFixture(t *testing.T) {
	t.Parallel()

	tdRoot, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatalf("os.OpenRoot(testdata): %v", err)
	}
	defer tdRoot.Close()

	doc, err := tomlrig.OpenFS(tdRoot.FS(), "invalid_diagnostics.toml")
	if err != nil {
		t.Fatalf("OpenFS(invalid_diagnostics.toml): %v", err)
	}

	root := doc.Root()
	_ = root.RequiredStr("service")
	_ = root.Int("listen_port", 8080)
	_ = root.RequiredStr("missing_token")

	if storage, ok := doc.Table("storage"); ok {
		_ = storage.RequiredStr("data_dir")
	}

	vErr := doc.VerifyExhausted()
	if vErr == nil {
		t.Fatal("expected VerifyExhausted error, got nil")
	}

	for _, sentinel := range []error{
		tomlrig.ErrConfig,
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
		`invalid_diagnostics.toml:4: unknown configuration key "extra_root_key"`,
		`invalid_diagnostics.toml:9: unknown configuration table [deprecated_table]`,
	}
	got := vErr.Error()
	for _, want := range wantLines {
		if !strings.Contains(got, want) {
			t.Errorf("missing diagnostic %q in:\n%s", want, got)
		}
	}
}
