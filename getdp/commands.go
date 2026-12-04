// SPDX-License-Identifier: GPL-2.0-only

package getdp

// ParallelEnvironmentID identifies GetDP's Tier 4 Parallel Environment workbench in the
// host's Environments gallery.
const ParallelEnvironmentID = "com.oblikovati.getdp.env"

// Command ids of the GetDP surface — grouped by ribbon panel. Every id is also invokable
// programmatically over commands.execute.
const (
	// Study panel.
	NewStudyCommandID            = "GetDP.NewStudy"
	NewElectrokineticsCommandID  = "GetDP.NewStudy.Electrokinetics"
	NewThermalCommandID          = "GetDP.NewStudy.Thermal"
	NewThermalTransientCommandID = "GetDP.NewStudy.ThermalTransient"
	StudySettingsCommandID       = "GetDP.StudySettings"
	DuplicateStudyCommandID      = "GetDP.DuplicateStudy"
	SetActiveStudyCommandID      = "GetDP.SetActiveStudy"

	// Setup panel.
	EditRegionsCommandID    = "GetDP.EditRegions"
	AddBCCommandID          = "GetDP.AddBoundaryCondition"
	AddVoltageCommandID     = "GetDP.AddBC.Voltage"
	AddCurrentCommandID     = "GetDP.AddBC.Current"
	AddTemperatureCommandID = "GetDP.AddBC.Temperature"
	AddHeatFluxCommandID    = "GetDP.AddBC.HeatFlux"
	AddConvectionCommandID  = "GetDP.AddBC.Convection"
	EditMaterialsCommandID  = "GetDP.EditMaterials"
	AirRegionCommandID      = "GetDP.AirRegion"

	// Mesh panel.
	GenerateMeshCommandID = "GetDP.GenerateMesh"
	MeshSettingsCommandID = "GetDP.MeshSettings"

	// Solve panel.
	RunStudyCommandID       = "GetDP.RunStudy"
	SolverSettingsCommandID = "GetDP.SolverSettings"
	StopSolveCommandID      = "GetDP.StopSolve"

	// Windows panel.
	ShowTreeCommandID    = "GetDP.ShowTree"
	ShowMonitorCommandID = "GetDP.ShowMonitor"

	// Demos panel — consolidated flyout plus tutorial sub-commands.
	DemosCommandID         = "GetDP.Demos"
	DemoBusbarCommandID    = "GetDP.Demo.Busbar"
	DemoHeatSinkCommandID  = "GetDP.Demo.HeatSink"
	DemoCapacitorCommandID = "GetDP.Demo.Capacitor"

	// Exit panel — leaves the GetDP Parallel Environment.
	FinishGetDPCommandID = "GetDP.Finish"
)

type commandMeta struct {
	id   string
	name string
	tip  string
}

// getdpCommands is the exhaustive command list; RegisterCommands places each per the
// ribbon layout (popup-only flyout variants carry PlacementPopupItem).
var getdpCommands = []commandMeta{
	{NewStudyCommandID, "New Study", "Create a simulation study on the active document."},
	{NewElectrokineticsCommandID, "Electrokinetics", "New steady current-conduction study (voltage/current electrodes, conductivity)."},
	{NewThermalCommandID, "Thermal", "New steady heat-conduction study (temperatures, fluxes, convection)."},
	{NewThermalTransientCommandID, "Thermal Transient", "New time-dependent heat-conduction study (theta time stepping)."},
	{StudySettingsCommandID, "Study Settings", "Edit the active study's physics and regime in a centered settings dialog."},
	{DuplicateStudyCommandID, "Duplicate Study", "Copy the active study, settings and constraints included."},
	{SetActiveStudyCommandID, "Set Active", "Make the tree-selected study the active one."},

	{EditRegionsCommandID, "Regions", "Assign bodies and materials to the active study's regions."},
	{AddBCCommandID, "Boundary Condition", "Add a boundary condition from the current face selection."},
	{AddVoltageCommandID, "Voltage", "Fix the electric potential on the selected faces."},
	{AddCurrentCommandID, "Current", "Inject a total current through the selected faces."},
	{AddTemperatureCommandID, "Temperature", "Fix the temperature on the selected faces."},
	{AddHeatFluxCommandID, "Heat Flux", "Prescribe a surface heat flux through the selected faces."},
	{AddConvectionCommandID, "Convection", "Apply a convection film (h, T∞) on the selected faces."},
	{EditMaterialsCommandID, "Materials", "Edit the active study's region material properties."},
	{AirRegionCommandID, "Air Region", "Configure the surrounding air domain the field solves in."},

	{GenerateMeshCommandID, "Generate Mesh", "Volume-mesh the study's bodies and report the element count."},
	{MeshSettingsCommandID, "Mesh Settings", "Edit the active study's global mesh controls."},

	{RunStudyCommandID, "Run Study", "Mesh, solve with GetDP, and visualize the active study's fields."},
	{SolverSettingsCommandID, "Solver Settings", "Edit the active study's solver and time-stepping controls."},
	{StopSolveCommandID, "Stop", "Cancel the running solve."},

	{ShowTreeCommandID, "Study Tree", "Open the GetDP study browser tree."},
	{ShowMonitorCommandID, "Run Monitor", "Open the GetDP run monitor window."},

	{DemosCommandID, "Demos", "Build a bundled parametric electromagnetics or thermal tutorial model."},
	{DemoBusbarCommandID, "Busbar Demo", "Build the parametric busbar demo (electrokinetics) with a configured study."},
	{DemoHeatSinkCommandID, "Heat Sink Demo", "Build the parametric heat-sink demo (thermal) with a configured study."},
	{DemoCapacitorCommandID, "Capacitor Demo", "Build the parametric parallel-plate capacitor demo (electrostatics) with a configured study."},

	{FinishGetDPCommandID, "Finish GetDP", "Exit the GetDP simulation environment and restore the modeling workspace."},
}

// Setup performs the one-time host-facing initialization: register the Parallel
// Environment, register ribbon commands, seed the Run Monitor dock, and declare the
// study browser tree. Run off the host's session goroutine.
//
//	err := eng.Setup()
func (e *Engine) Setup() error {
	if err := e.RegisterParallelEnvironment(); err != nil {
		return err
	}
	if err := e.RegisterCommands(); err != nil {
		return err
	}
	e.initMonitor()
	return e.ShowStudyTree()
}

// RegisterParallelEnvironment declares GetDP's Tier 4 Parallel Environment workbench
// and its 1+1+1 workspace layout (Left GetDP Study browser + Bottom Run Monitor).
//
//	err := eng.RegisterParallelEnvironment()
func (e *Engine) RegisterParallelEnvironment() error {
	_, err := e.api.UI().RegisterParallelEnvironment(parallelEnvironmentSpec())
	return err
}

// RegisterCommands registers every GetDP command across the Part and Assembly ribbons
// per the ribbon layout.
//
//	err := eng.RegisterCommands()
func (e *Engine) RegisterCommands() error {
	for _, c := range getdpCommands {
		if _, err := e.api.Commands().Create(commandArgs(c.id, c.name, c.tip)); err != nil {
			return err
		}
	}
	return nil
}
