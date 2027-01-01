package buildsmokerunner_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

func goodOpts() bsr.ManifestOptions {
	return bsr.ManifestOptions{Version: "1.2.3", Commit: "abc1234", Engine: "unity", Platform: "windows", BootMarkers: []string{"SMOKE:menu_ready"}}
}

func TestBuildManifestValidatesC7(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "b.txt", "second")
	if err := os.MkdirAll(filepath.Join(dir, "Data"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "Data"), "a.bin", "first")
	now := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	m, err := bsr.BuildManifest(dir, goodOpts(), now)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(m)
	if err := bsr.ValidateBuildManifest(data); err != nil {
		t.Fatalf("c7-build-manifest.v1 violated: %v", err)
	}
	sum := sha256.Sum256([]byte("first"))
	if len(m.Files) != 2 || m.Files[0].Path != "Data/a.bin" || m.Files[0].SHA256 != hex.EncodeToString(sum[:]) || m.Files[1].Path != "b.txt" {
		t.Fatalf("bad files: %+v", m.Files)
	}
	if m.Date != "2024-05-01T10:00:00Z" || len(m.BootMarkers) != 1 {
		t.Fatalf("bad manifest: %+v", m)
	}
}

func TestBuildManifestErrors(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if _, err := bsr.BuildManifest(dir, goodOpts(), now); codeOf(err) != "empty-input" || bsr.ExitCodeFor(err) != 3 {
		t.Errorf("empty folder must be exit 3: %v", err)
	}
	writeFile(t, dir, "a.txt", "x")
	mutations := map[string]func(*bsr.ManifestOptions){
		"version":   func(o *bsr.ManifestOptions) { o.Version = "" },
		"long ver":  func(o *bsr.ManifestOptions) { o.Version = strings.Repeat("v", 61) },
		"commit":    func(o *bsr.ManifestOptions) { o.Commit = "xyz" },
		"newline":   func(o *bsr.ManifestOptions) { o.Commit = "abc1234\n" },
		"engine":    func(o *bsr.ManifestOptions) { o.Engine = "godot" },
		"platform":  func(o *bsr.ManifestOptions) { o.Platform = "" },
		"marker":    func(o *bsr.ManifestOptions) { o.BootMarkers = []string{""} },
		"marker nl": func(o *bsr.ManifestOptions) { o.BootMarkers = []string{"a\nb"} },
		"markers":   func(o *bsr.ManifestOptions) { o.BootMarkers = make([]string, 51) },
	}
	for name, mod := range mutations {
		o := goodOpts()
		mod(&o)
		if _, err := bsr.BuildManifest(dir, o, now); codeOf(err) != "manifest-invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := bsr.BuildManifest(filepath.Join(dir, "none"), goodOpts(), now); codeOf(err) != "manifest-invalid" {
		t.Errorf("missing folder: %v", err)
	}
	if _, err := bsr.BuildManifest(filepath.Join(dir, "a.txt"), goodOpts(), now); codeOf(err) != "manifest-invalid" {
		t.Errorf("file as folder: %v", err)
	}
}

func TestBuildManifestRejectsUnrepresentablePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a colon in a Windows name creates a stream, not a file name")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a:b.txt"), []byte("x"), 0o644); err != nil {
		t.Skip("file system does not allow this name")
	}
	if _, err := bsr.BuildManifest(dir, goodOpts(), time.Now()); codeOf(err) != "manifest-invalid" {
		t.Errorf("a path outside the schema must not produce a manifest: %v", err)
	}
}
