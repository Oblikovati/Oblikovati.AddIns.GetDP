// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"encoding/xml"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// TestAllEmbeddedIconsArePureSVG11DualTheme validates every embedded SVG asset in
// getdp/icons/ plus the repo-root catalog icon.svg against Pure SVG 1.1 Dual-Theme rules.
func TestAllEmbeddedIconsArePureSVG11DualTheme(t *testing.T) {
	entries, err := fs.ReadDir(iconFS, "icons")
	if err != nil {
		t.Fatalf("ReadDir icons: %v", err)
	}
	if len(entries) != 15 {
		t.Errorf("embedded icon count = %d, want 15 approved masters", len(entries))
	}
	for _, entry := range entries {
		raw, err := iconFS.ReadFile("icons/" + entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		assertPureDualThemeSVG(t, entry.Name(), string(raw))
	}
	rootRaw, err := os.ReadFile("../icon.svg")
	if err != nil {
		t.Fatalf("read ../icon.svg: %v", err)
	}
	assertPureDualThemeSVG(t, "icon.svg", string(rootRaw))
}

func assertPureDualThemeSVG(t *testing.T, name, svg string) {
	t.Helper()
	var doc struct {
		XMLName xml.Name `xml:"svg"`
		ViewBox string   `xml:"viewBox,attr"`
	}
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatalf("%s invalid XML: %v", name, err)
	}
	validBoxes := map[string]bool{"0 0 16 16": true, "0 0 32 32": true, "0 0 64 64": true}
	if !validBoxes[doc.ViewBox] {
		t.Errorf("%s viewBox = %q, want 16, 32, or 64 square", name, doc.ViewBox)
	}
	for _, banned := range []string{"<style", "<script", "<foreignObject", "currentColor", "#00ff00"} {
		if strings.Contains(svg, banned) {
			t.Errorf("%s contains forbidden token %q", name, banned)
		}
	}
	if !strings.Contains(svg, `id="layer-body"`) || !strings.Contains(svg, `id="layer-accent"`) {
		t.Errorf("%s missing Dual-Theme layer-body / layer-accent groups", name)
	}
}

func TestIconSVGAliasesAndUnknownKeys(t *testing.T) {
	for alias := range iconFiles {
		if iconSVG(alias) == "" {
			t.Errorf("iconSVG(%q) returned empty string", alias)
		}
	}
	if iconSVG("cmd-getdp-solve-32.svg") == "" {
		t.Error("iconSVG with explicit .svg suffix returned empty string")
	}
	if iconSVG("") != "" || iconSVG("nonexistent-glyph") != "" {
		t.Error("iconSVG should return empty string for empty or unknown keys")
	}
}
