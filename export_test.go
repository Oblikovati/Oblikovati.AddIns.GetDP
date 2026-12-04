// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// TestActivateDeactivateRoundTrip drives the C ABI entry points against a fake host
// call table (shellharness.go): Activate starts the engine asynchronously, re-Activate
// is idempotent, and Deactivate drops the engine so Notify becomes a safe no-op.
func TestActivateDeactivateRoundTrip(t *testing.T) {
	if rc := activateWithFakeHost(); rc != 0 {
		t.Fatalf("Activate = %d, want OBK_OK", rc)
	}
	if rc := activateWithFakeHost(); rc != 0 {
		t.Fatalf("second Activate = %d, want idempotent OBK_OK", rc)
	}
	waitForSetupCall(t)
	if rc := deactivate(); rc != 0 {
		t.Fatalf("Deactivate = %d, want OBK_OK", rc)
	}
	ev := []byte(`{"type":"command.started","command":"GetDP.RunStudy"}`)
	if rc := notifyBytes(ev); rc != 0 {
		t.Fatalf("Notify after Deactivate = %d, want OBK_OK", rc)
	}
}

func waitForSetupCall(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if fakeHostCallsSeen() > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("Setup never reached the fake host call table within 5 s")
}

// TestExportedIdentityAndVersions pins the load-gate exports, workbench UI tier,
// 0.168 API compatibility, and the Pure SVG 1.1 Dual-Theme catalog icon.
func TestExportedIdentityAndVersions(t *testing.T) {
	if got := exportedID(); got != addInID {
		t.Errorf("ObkAddInId = %q, want %q", got, addInID)
	}
	var man wire.AddInManifest
	if err := json.Unmarshal([]byte(exportedManifest()), &man); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if man.ID != "com.oblikovati.getdp" {
		t.Errorf("manifest id = %q, want com.oblikovati.getdp", man.ID)
	}
	if man.UITier != types.UITierWorkbench {
		t.Errorf("manifest uiTier = %q, want %q", man.UITier, types.UITierWorkbench)
	}
	if man.APICompat != "0.168" {
		t.Errorf("manifest apiCompat = %q, want 0.168", man.APICompat)
	}
	if man.IconSVG != "icon.svg" {
		t.Errorf("manifest iconSvg = %q, want icon.svg", man.IconSVG)
	}
	if !containsString(man.Capabilities, "parameters") {
		t.Errorf("manifest capabilities %v missing parameters", man.Capabilities)
	}
	assertRootCatalogIconValid(t, man.IconSVG)
	if got := apiMajorExport(); got != api.Major() {
		t.Errorf("ObkAddInApiMajor = %d, want %d", got, api.Major())
	}
	if got := apiMinorExport(); got != api.Minor() {
		t.Errorf("ObkAddInApiMinor = %d, want %d", got, api.Minor())
	}
}

func assertRootCatalogIconValid(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var root struct {
		XMLName xml.Name `xml:"svg"`
		ViewBox string   `xml:"viewBox,attr"`
	}
	if err := xml.Unmarshal(raw, &root); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if root.ViewBox != "0 0 64 64" {
		t.Errorf("icon.svg viewBox = %q, want 0 0 64 64", root.ViewBox)
	}
	if !strings.Contains(string(raw), `id="layer-body"`) {
		t.Errorf("icon.svg missing Dual-Theme layer-body group")
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
