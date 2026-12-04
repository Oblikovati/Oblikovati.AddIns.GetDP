// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// RibbonTab is the contextual ribbon tab every GetDP workbench command lands on.
const RibbonTab = "GetDP"

// getdpPanels lists the GetDP contextual tab panels in workflow order.
var getdpPanels = []string{"Study", "Setup", "Mesh", "Solve", "Windows", "Demos", "Exit"}

// getdpRibbons lists the document ribbons where the GetDP Parallel Environment is active.
var getdpRibbons = []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}

// ribbonSpot places one command on a panel of the GetDP tab, or scopes it as a
// popup-only flyout item (panel == "", placement == types.PlacementPopupItem).
type ribbonSpot struct {
	panel     string
	icon      string
	style     types.ButtonStyle
	kind      types.ControlKind
	placement types.CommandPlacement
	items     []string
}

// getdpRibbonSpots places every GetDP command exhaustively so no command can land on
// an unnamed panel, spill onto a default ribbon panel, or miss its Dual-Theme glyph.
var getdpRibbonSpots = map[string]ribbonSpot{
	// Study — one flyout head plus popup-only per-physics variants.
	NewStudyCommandID: {
		panel: "Study", icon: "cmd-getdp-newstudy-32", style: types.LargeIconButton,
		kind: types.PopupControl, items: []string{
			NewElectrokineticsCommandID, NewThermalCommandID, NewThermalTransientCommandID,
		},
	},
	NewElectrokineticsCommandID: {
		icon: "cmd-getdp-elekin-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	NewThermalCommandID: {
		icon: "cmd-getdp-thermal-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	NewThermalTransientCommandID: {
		icon: "cmd-getdp-thermal-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	StudySettingsCommandID:  {panel: "Study", icon: "cmd-getdp-settings-16", style: types.SmallIconButton},
	DuplicateStudyCommandID: {panel: "Study", icon: "cmd-getdp-tree-16", style: types.SmallIconButton},
	SetActiveStudyCommandID: {panel: "Study", icon: "cmd-getdp-tree-16", style: types.SmallIconButton},

	// Setup — region/material scoping and the BC flyout.
	EditRegionsCommandID: {panel: "Setup", icon: "cmd-getdp-regions-32", style: types.LargeIconButton},
	AddBCCommandID: {
		panel: "Setup", icon: "cmd-getdp-bc-32", style: types.LargeIconButton,
		kind: types.PopupControl, items: []string{
			AddVoltageCommandID, AddCurrentCommandID,
			AddTemperatureCommandID, AddHeatFluxCommandID, AddConvectionCommandID,
		},
	},
	AddVoltageCommandID: {
		icon: "cmd-getdp-elekin-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	AddCurrentCommandID: {
		icon: "cmd-getdp-elekin-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	AddTemperatureCommandID: {
		icon: "cmd-getdp-thermal-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	AddHeatFluxCommandID: {
		icon: "cmd-getdp-thermal-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	AddConvectionCommandID: {
		icon: "cmd-getdp-thermal-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	EditMaterialsCommandID: {panel: "Setup", icon: "cmd-getdp-materials-16", style: types.SmallIconButton},
	AirRegionCommandID:     {panel: "Setup", icon: "cmd-getdp-airbox-16", style: types.SmallIconButton},

	// Mesh.
	GenerateMeshCommandID: {panel: "Mesh", icon: "cmd-getdp-mesh-32", style: types.LargeIconButton},
	MeshSettingsCommandID: {panel: "Mesh", icon: "cmd-getdp-settings-16", style: types.SmallIconButton},

	// Solve.
	RunStudyCommandID:       {panel: "Solve", icon: "cmd-getdp-solve-32", style: types.LargeIconButton},
	SolverSettingsCommandID: {panel: "Solve", icon: "cmd-getdp-settings-16", style: types.SmallIconButton},
	StopSolveCommandID:      {panel: "Solve", icon: "cmd-getdp-stop-16", style: types.SmallIconButton},

	// Windows.
	ShowTreeCommandID:    {panel: "Windows", icon: "cmd-getdp-tree-16", style: types.SmallIconButton},
	ShowMonitorCommandID: {panel: "Windows", icon: "cmd-getdp-monitor-16", style: types.SmallIconButton},

	// Demos — consolidated PopupControl flyout over the three parametric tutorials.
	DemosCommandID: {
		panel: "Demos", icon: "cmd-getdp-demos-32", style: types.LargeIconButton,
		kind: types.PopupControl, items: []string{
			DemoBusbarCommandID, DemoHeatSinkCommandID, DemoCapacitorCommandID,
		},
	},
	DemoBusbarCommandID: {
		icon: "cmd-getdp-elekin-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	DemoHeatSinkCommandID: {
		icon: "cmd-getdp-thermal-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},
	DemoCapacitorCommandID: {
		icon: "cmd-getdp-airbox-16", style: types.SmallIconButton, placement: types.PlacementPopupItem,
	},

	// Exit — leaves the Parallel Environment and restores the prior modeling layout.
	FinishGetDPCommandID: {panel: "Exit", icon: "cmd-finish-getdp-32", style: types.LargeIconButton},
}

// parallelEnvironmentSpec builds GetDP's Tier 4 Parallel Environment specification.
func parallelEnvironmentSpec() wire.EnvironmentSpec {
	return wire.EnvironmentSpec{
		ID:           ParallelEnvironmentID,
		DisplayName:  "EM & Thermal (GetDP)",
		Description:  "Finite-element electromagnetics and thermal simulation powered by GetDP and Gmsh.",
		ExitLabel:    "Finish GetDP",
		IconSVG:      iconSVG("cmd-getdp-solve-32"),
		IconSmallSVG: iconSVG("cmd-getdp-elekin-16"),
		Ribbons:      getdpRibbons,
		InheritTabs:  []string{"View", "Tools"},
		Layout: &wire.WorkspaceLayoutSpec{
			EnvironmentID:     ParallelEnvironmentID,
			LeftBrowserPaneID: StudyBrowserPaneID,
			LeftWidthPx:       260,
			BottomWindowIDs:   []string{MonitorWindowID},
			BottomActiveID:    MonitorWindowID,
			BottomHeightPx:    180,
		},
	}
}

// commandArgs builds the host command-registration args across Part and Assembly
// ribbons inside the GetDP Parallel Environment.
func commandArgs(id, name, tip string) wire.CreateCommandArgs {
	spot := getdpRibbonSpots[id]
	args := wire.CreateCommandArgs{
		ID:            id,
		DisplayName:   name,
		TooltipTitle:  name,
		Tooltip:       tip,
		IconSVG:       iconSVG(spot.icon),
		ButtonStyle:   spot.style,
		Kind:          spot.kind,
		Items:         spot.items,
		Placement:     spot.placement,
		Ribbons:       getdpRibbons,
		EnvironmentID: ParallelEnvironmentID,
	}
	if spot.panel != "" {
		args.Ribbon, args.Tab, args.Category = types.PartRibbon, RibbonTab, spot.panel
	}
	return args
}
