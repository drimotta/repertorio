// SPDX-License-Identifier: AGPL-3.0-or-later

package assetbuild_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/assetbuild"
)

func TestBuild_MinifiesFingerprintsAndCopiesFonts(t *testing.T) {
	t.Parallel()

	srcDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "dist")

	cssSrc := "/* Header comment */\nbody {\n  color: #0B2538;\n  background-color: #FFFFFF;\n}\n"
	jsSrc := "// Helper function\n(function () {\n  const longVariableName = 42;\n  console.log(longVariableName);\n})();\n"

	if err := os.WriteFile(filepath.Join(srcDir, "styles.css"), []byte(cssSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "app.js"), []byte(jsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcDir, "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "fonts", "sample.otf"), []byte("FAKEFONT"), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest, err := assetbuild.Build(srcDir, outDir)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	// Verify hashed filenames in manifest.
	cssOut, ok := manifest["/styles.css"]
	if !ok || !regexp.MustCompile(`^/styles-[A-Z0-9]+\.css$`).MatchString(cssOut) {
		t.Fatalf("unexpected styles.css manifest entry: %q", cssOut)
	}
	jsOut, ok := manifest["/app.js"]
	if !ok || !regexp.MustCompile(`^/app-[A-Z0-9]+\.js$`).MatchString(jsOut) {
		t.Fatalf("unexpected app.js manifest entry: %q", jsOut)
	}

	// Verify minified contents on disk.
	minCSS, err := os.ReadFile(filepath.Join(outDir, strings.TrimPrefix(cssOut, "/")))
	if err != nil {
		t.Fatalf("read minified CSS: %v", err)
	}
	if len(minCSS) >= len(cssSrc) || strings.Contains(string(minCSS), "Header comment") {
		t.Errorf("CSS does not appear minified: %q", string(minCSS))
	}

	minJS, err := os.ReadFile(filepath.Join(outDir, strings.TrimPrefix(jsOut, "/")))
	if err != nil {
		t.Fatalf("read minified JS: %v", err)
	}
	if len(minJS) >= len(jsSrc) || strings.Contains(string(minJS), "longVariableName") {
		t.Errorf("JS does not appear minified/mangled: %q", string(minJS))
	}

	// Verify manifest.json is written to outDir.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var diskManifest map[string]string
	if err := json.Unmarshal(manifestBytes, &diskManifest); err != nil {
		t.Fatalf("decode manifest.json: %v", err)
	}
	if diskManifest["/styles.css"] != cssOut || diskManifest["/app.js"] != jsOut {
		t.Fatalf("disk manifest mismatch: got %v, want %v", diskManifest, manifest)
	}

	// Verify non-entry static files (fonts) are copied.
	fontBytes, err := os.ReadFile(filepath.Join(outDir, "fonts", "sample.otf"))
	if err != nil || string(fontBytes) != "FAKEFONT" {
		t.Fatalf("expected copied font file, got %q (err=%v)", string(fontBytes), err)
	}

	// Updating source content changes the filename hash and cleans stale outputs.
	if err := os.WriteFile(filepath.Join(srcDir, "styles.css"), []byte("body { color: #00A9FF; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest2, err := assetbuild.Build(srcDir, outDir)
	if err != nil {
		t.Fatalf("second Build failed: %v", err)
	}
	if manifest2["/styles.css"] == cssOut {
		t.Fatalf("expected new hash after CSS change, still got %q", cssOut)
	}
	if _, err := os.Stat(filepath.Join(outDir, strings.TrimPrefix(cssOut, "/"))); !os.IsNotExist(err) {
		t.Errorf("expected stale hashed file %q to be removed on rebuild", cssOut)
	}
}

// TestBuild_KeysManifestRelativeToSymlinkedSource verifies that manifest keys
// stay relative to srcDir when srcDir is reached through a symlink.
func TestBuild_KeysManifestRelativeToSymlinkedSource(t *testing.T) {
	t.Parallel()

	realDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(realDir, "styles.css"), []byte("body { color: red; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// An explicit symlink reproduces the macOS /var -> /private/var layout on
	// every platform, so the regression is not limited to Macs.
	linkDir := filepath.Join(t.TempDir(), "web")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	manifest, err := assetbuild.Build(linkDir, filepath.Join(t.TempDir(), "dist"))
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if _, ok := manifest["/styles.css"]; !ok || len(manifest) != 1 {
		t.Fatalf("expected only a /styles.css key, got %v", manifest)
	}
}
