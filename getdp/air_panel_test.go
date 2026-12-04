// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"testing"

	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

func controlIDs(cs []wire.PanelControlSpec) []string {
	ids := make([]string, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	return ids
}

func sameIDs(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestAirControlsRenderPerModeAndUnits(t *testing.T) {
	auto := &openPanel{air: femmodel.AirRegion{Mode: femmodel.AirAutomaticBox, PaddingFactor: 3}}
	if got := controlIDs(airControls(auto)); !sameIDs(got, "mode", "padding", "infshell", "hint") {
		t.Errorf("automatic-box controls = %v, want mode/padding/infshell/hint", got)
	}
	shell := &openPanel{air: femmodel.AirRegion{Mode: femmodel.AirAutomaticBox, Truncation: femmodel.TruncationInfiniteShell}}
	shellControls := airControls(shell)
	if got := controlIDs(shellControls); !sameIDs(got, "mode", "padding", "infshell", "rint", "rext", "hint") {
		t.Fatalf("infinite-shell controls = %v, want rint/rext included", got)
	}
	if shellControls[3].Unit != "mm" || shellControls[4].Unit != "mm" {
		t.Errorf("shell radii units = %q / %q, want mm", shellControls[3].Unit, shellControls[4].Unit)
	}
	none := &openPanel{air: femmodel.AirRegion{Mode: femmodel.AirNone}}
	if got := controlIDs(airControls(none)); !sameIDs(got, "mode", "hint") {
		t.Errorf("None controls = %v, want mode/hint only", got)
	}
	manual := &openPanel{air: femmodel.AirRegion{Mode: femmodel.AirManualBodies}}
	if got := controlIDs(airControls(manual)); !sameIDs(got, "mode", "bodies", "hint") {
		t.Errorf("Manual controls = %v, want mode/bodies/hint", got)
	}
}

func TestAirModeRoundTrip(t *testing.T) {
	for _, m := range []femmodel.AirMode{femmodel.AirNone, femmodel.AirAutomaticBox, femmodel.AirManualBodies} {
		if got := parseAirMode(airModeLabel(m)); got != m {
			t.Errorf("round trip of mode %d = %d", m, got)
		}
	}
}

func TestAirPanelPaddingShellAndBodyReferencesRoundTrip(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.withAnalysis(func(a *femmodel.Analysis) { a.AddStudy(femmodel.PhysicsElectrostatics) })
	id := activeID(e)
	e.openAirPanel(id)
	e.Notify(panelValueEvent(tpAirID, "padding", "4.5"))
	e.Notify(panelValueEvent(tpAirID, "infshell", "true"))
	waitFor(t, func() bool { return h.saw(wire.MethodTaskPanelUpdate) })
	e.Notify(panelValueEvent(tpAirID, "rint", "25 mm"))
	e.Notify(panelValueEvent(tpAirID, "rext", "50 mm"))
	e.Notify(panelClosedEvent(tpAirID, true))
	waitFor(t, func() bool { return openPanelIsNil(e) })
	var air femmodel.AirRegion
	e.withAnalysis(func(a *femmodel.Analysis) { air = a.Active().Solver.Air })
	if air.PaddingFactor != 4.5 || air.Truncation != femmodel.TruncationInfiniteShell || air.ShellRint != 25 || air.ShellRext != 50 {
		t.Errorf("air after commit = %+v", air)
	}

	e.openAirPanel(id)
	e.Notify(panelValueEvent(tpAirID, "mode", "Manual bodies"))
	e.Notify(panelReferencesEvent(tpAirID, "bodies", []string{encodeBodyRef("body1")}))
	e.Notify(panelClosedEvent(tpAirID, true))
	waitFor(t, func() bool { return openPanelIsNil(e) })
	e.withAnalysis(func(a *femmodel.Analysis) { air = a.Active().Solver.Air })
	if air.Mode != femmodel.AirManualBodies || len(air.Bodies) != 1 || air.Bodies[0] != 1 {
		t.Errorf("manual air bodies = %+v, want [1]", air)
	}
}

func TestAirPanelModeSwitchUpdatesInPlaceAndCancelDiscards(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.withAnalysis(func(a *femmodel.Analysis) { a.AddStudy(femmodel.PhysicsElectrostatics) })
	e.openAirPanel(activeID(e))
	updates := h.count(wire.MethodTaskPanelUpdate)
	e.Notify(panelValueEvent(tpAirID, "mode", "None"))
	waitFor(t, func() bool { return h.count(wire.MethodTaskPanelUpdate) > updates })
	e.Notify(panelClosedEvent(tpAirID, false))
	waitFor(t, func() bool { return openPanelIsNil(e) })
	var air femmodel.AirRegion
	e.withAnalysis(func(a *femmodel.Analysis) { air = a.Active().Solver.Air })
	if air.Mode != femmodel.AirAutomaticBox {
		t.Errorf("cancel leaked a mode switch into the model: %+v", air)
	}
}

func TestAirRegionCommandOpensPanel(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.withAnalysis(func(a *femmodel.Analysis) { a.AddStudy(femmodel.PhysicsElectrostatics) })
	e.Notify(commandStartedEvent(AirRegionCommandID))
	waitFor(t, func() bool { return h.saw(wire.MethodTaskPanelShow) })
	if iconSVG("airregion") == "" {
		t.Error("air-region ribbon icon not bundled")
	}
}
