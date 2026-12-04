// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func TestEveryCommandHasARibbonSpot(t *testing.T) {
	for _, c := range getdpCommands {
		spot, ok := getdpRibbonSpots[c.id]
		if !ok {
			t.Errorf("command %q has no ribbon spot", c.id)
			continue
		}
		if spot.icon == "" || iconSVG(spot.icon) == "" {
			t.Errorf("command %q icon %q missing or unbundled", c.id, spot.icon)
		}
	}
	for id := range getdpRibbonSpots {
		if !commandRegistered(id) {
			t.Errorf("ribbon spot %q has no registered command", id)
		}
	}
}

func commandRegistered(id string) bool {
	for _, c := range getdpCommands {
		if c.id == id {
			return true
		}
	}
	return false
}

func TestPanelsAreTheWorkflowSet(t *testing.T) {
	allowed := map[string]bool{}
	for _, p := range getdpPanels {
		allowed[p] = true
	}
	for id, spot := range getdpRibbonSpots {
		if spot.panel != "" && !allowed[spot.panel] {
			t.Errorf("command %q sits on unknown panel %q (panels: %v)", id, spot.panel, getdpPanels)
		}
	}
}

func TestFlyoutVariantsArePopupOnly(t *testing.T) {
	popupIDs := []string{
		NewElectrokineticsCommandID, NewThermalCommandID, NewThermalTransientCommandID,
		AddVoltageCommandID, AddCurrentCommandID, AddTemperatureCommandID,
		AddHeatFluxCommandID, AddConvectionCommandID,
		DemoBusbarCommandID, DemoHeatSinkCommandID, DemoCapacitorCommandID,
	}
	for _, id := range popupIDs {
		spot := getdpRibbonSpots[id]
		if spot.panel != "" {
			t.Errorf("flyout variant %q placed directly on panel %q", id, spot.panel)
		}
		if spot.placement != types.PlacementPopupItem {
			t.Errorf("flyout variant %q placement = %v, want PlacementPopupItem", id, spot.placement)
		}
		if !inAnyFlyout(id) {
			t.Errorf("flyout variant %q not listed in any popup's items", id)
		}
	}
}

func inAnyFlyout(id string) bool {
	for _, spot := range getdpRibbonSpots {
		for _, item := range spot.items {
			if item == id {
				return true
			}
		}
	}
	return false
}

func TestPaneledCommandsRegisterAcrossPartAndAssemblyRibbons(t *testing.T) {
	h := &recordingHost{}
	if err := NewEngine(h).RegisterCommands(); err != nil {
		t.Fatalf("RegisterCommands: %v", err)
	}
	byID := h.createdCommandsByID()
	if len(byID) != len(getdpCommands) {
		t.Fatalf("registered %d commands, want %d", len(byID), len(getdpCommands))
	}
	wantRibbons := []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}
	for id, spot := range getdpRibbonSpots {
		cmd := byID[id]
		if cmd.EnvironmentID != ParallelEnvironmentID {
			t.Errorf("command %q environmentId = %q, want %q", id, cmd.EnvironmentID, ParallelEnvironmentID)
		}
		if !reflect.DeepEqual(cmd.Ribbons, wantRibbons) {
			t.Errorf("command %q ribbons = %v, want %v", id, cmd.Ribbons, wantRibbons)
		}
		if spot.panel == "" {
			if cmd.Tab != "" || cmd.Placement != types.PlacementPopupItem {
				t.Errorf("popup command %q tab=%q placement=%v", id, cmd.Tab, cmd.Placement)
			}
			continue
		}
		if cmd.Tab != RibbonTab || cmd.Ribbon != types.PartRibbon || cmd.Placement != types.PlacementRibbon {
			t.Errorf("placed command %q tab=%q ribbon=%q placement=%v", id, cmd.Tab, cmd.Ribbon, cmd.Placement)
		}
	}
}

func TestBCFlyoutCoversEveryConstraintKind(t *testing.T) {
	items := getdpRibbonSpots[AddBCCommandID].items
	if len(items) != 5 {
		t.Fatalf("BC flyout lists %d kinds, want 5", len(items))
	}
	for _, item := range items {
		if !strings.HasPrefix(item, "GetDP.AddBC.") {
			t.Errorf("BC flyout item %q is not an AddBC variant", item)
		}
	}
}

func TestDemosFlyoutConsolidatesTutorialsAndPreservesIDs(t *testing.T) {
	spot := getdpRibbonSpots[DemosCommandID]
	wantItems := []string{DemoBusbarCommandID, DemoHeatSinkCommandID, DemoCapacitorCommandID}
	if spot.panel != "Demos" || spot.kind != types.PopupControl || spot.style != types.LargeIconButton {
		t.Fatalf("Demos spot = %+v, want LargeIconButton PopupControl on Demos panel", spot)
	}
	if !reflect.DeepEqual(spot.items, wantItems) {
		t.Errorf("Demos items = %v, want %v", spot.items, wantItems)
	}
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(DemosCommandID))
	waitFor(t, func() bool { return strings.Contains(h.lastStatus(), "Demos:") })
}

func TestParallelEnvironmentSpecAndExitCommand(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	if err := e.RegisterParallelEnvironment(); err != nil {
		t.Fatalf("RegisterParallelEnvironment: %v", err)
	}
	if len(h.registeredEnvs) != 1 {
		t.Fatalf("registered %d environments, want 1", len(h.registeredEnvs))
	}
	env := h.registeredEnvs[0]
	wantRibbons := []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}
	if env.ID != ParallelEnvironmentID || env.DisplayName != "EM & Thermal (GetDP)" {
		t.Errorf("env identity = %+v", env)
	}
	if !reflect.DeepEqual(env.Ribbons, wantRibbons) {
		t.Errorf("env ribbons = %v, want %v", env.Ribbons, wantRibbons)
	}
	if env.Layout == nil || env.Layout.LeftBrowserPaneID != StudyBrowserPaneID ||
		!reflect.DeepEqual(env.Layout.BottomWindowIDs, []string{MonitorWindowID}) {
		t.Errorf("env layout = %+v", env.Layout)
	}
	finishSpot := getdpRibbonSpots[FinishGetDPCommandID]
	if finishSpot.panel != "Exit" || finishSpot.style != types.LargeIconButton {
		t.Errorf("FinishGetDP spot = %+v, want LargeIconButton on Exit panel", finishSpot)
	}
	e.Notify(commandStartedEvent(FinishGetDPCommandID))
	waitFor(t, func() bool { return h.saw(wire.MethodUIExitParallelEnvironment) })
}
