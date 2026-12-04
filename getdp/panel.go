// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

// Spatial task-panel ids — kept on non-blocking TaskPanels so 3D viewport face and
// solid body picking stays live while editing regions, boundary conditions, and air domains.
const (
	tpRegionID     = "com.oblikovati.getdp.tp.region"
	tpConstraintID = "com.oblikovati.getdp.tp.constraint"
	tpAirID        = "com.oblikovati.getdp.tp.air"
)

// openPanel holds uncommitted state for an open spatial TaskPanel.
type openPanel struct {
	id      string
	studyID string
	isNew   bool

	solids     []wire.BodyInfo
	region     femmodel.RegionObject
	constraint femmodel.ConstraintObject
	air        femmodel.AirRegion
}

// showPanel stores the draft and displays its floating TaskPanel outside the lock.
func (e *Engine) showPanel(p *openPanel, spec wire.TaskPanelSpec) {
	e.mu.Lock()
	e.panel = p
	e.mu.Unlock()
	if _, err := e.api.TaskPanels().Show(spec); err != nil {
		e.reportStatus("GetDP: open panel: " + err.Error())
	}
}

// openRegionPanel opens the spatial Region TaskPanel with solid-body picking and material units.
func (e *Engine) openRegionPanel(regionID string) {
	studyID, _, _ := strings.Cut(regionID, "/")
	s, err := e.studyByID(studyID)
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	solids, _ := e.solidBodies()
	for _, r := range s.Regions() {
		if r.ID == regionID {
			p := &openPanel{id: tpRegionID, studyID: studyID, solids: solids, region: r}
			e.showPanel(p, wire.TaskPanelSpec{
				ID: tpRegionID, Title: "Region — " + r.Name, Controls: regionControls(r, solids),
			})
			return
		}
	}
	e.reportStatus("GetDP: no region " + regionID)
}

// regionControls builds the Region TaskPanel controls with body PanelReferenceList and SI units.
func regionControls(r femmodel.RegionObject, solids []wire.BodyInfo) []wire.PanelControlSpec {
	bodies := client.PanelReferenceList("bodies", "Solid bodies", []string{"body"}, bodyRows(r.Bodies, solids))
	bodies.Placeholder = "All unclaimed solid bodies"
	return []wire.PanelControlSpec{
		client.PanelTextBox("name", "Name", r.Name),
		bodies,
		client.PanelTextBox("material", "Material name", r.Material.Name),
		valueEditorWithUnit("sigma", "Conductivity σ", formatNum(r.Material.Sigma), "S/m"),
		valueEditorWithUnit("k", "Thermal conductivity k", formatNum(r.Material.K), "W/m·K"),
		valueEditorWithUnit("rho", "Density ρ", formatNum(r.Material.Rho), "kg/m³"),
		valueEditorWithUnit("cp", "Specific heat c", formatNum(r.Material.Cp), "J/kg·K"),
	}
}

// openConstraintPanel opens the BC TaskPanel for an existing constraint.
func (e *Engine) openConstraintPanel(constraintID string) {
	studyID, _, _ := strings.Cut(constraintID, "/")
	s, err := e.studyByID(studyID)
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	for _, c := range s.Constraints() {
		if c.ID == constraintID {
			e.showConstraintPanel(studyID, c, false)
			return
		}
	}
	e.reportStatus("GetDP: no boundary condition " + constraintID)
}

// showConstraintPanel opens the BC TaskPanel over a new or existing constraint draft.
func (e *Engine) showConstraintPanel(studyID string, c femmodel.ConstraintObject, isNew bool) {
	p := &openPanel{id: tpConstraintID, studyID: studyID, constraint: c, isNew: isNew}
	spec := wire.TaskPanelSpec{
		ID:       tpConstraintID,
		Title:    fmt.Sprintf("Boundary Condition — %s", c.Kind),
		Controls: constraintControls(c),
	}
	if isNew {
		spec.ApplyNewLabel = "+"
	}
	e.showPanel(p, spec)
}

// constraintControls renders face picking plus kind-specific physical inputs with explicit units.
func constraintControls(c femmodel.ConstraintObject) []wire.PanelControlSpec {
	faces := client.PanelReferenceList("faces", "Faces", []string{"face"}, faceRows(c.Faces))
	faces.Placeholder = "Pick one or more B-Rep faces in viewport"
	cs := []wire.PanelControlSpec{
		client.PanelTextBox("name", "Name", c.Name),
		faces,
	}
	return append(cs, constraintValueControls(c)...)
}

// constraintValueControls returns the unit-annotated physical value editors for a BC kind.
func constraintValueControls(c femmodel.ConstraintObject) []wire.PanelControlSpec {
	switch c.Kind {
	case femmodel.KindVoltage:
		return []wire.PanelControlSpec{valueEditorWithUnit("value", "Electric potential", formatNum(c.Value), "V")}
	case femmodel.KindCurrent:
		return []wire.PanelControlSpec{valueEditorWithUnit("value", "Total current", formatNum(c.Value), "A")}
	case femmodel.KindTemperature:
		return []wire.PanelControlSpec{valueEditorWithUnit("value", "Temperature", formatNum(c.Value), "K")}
	case femmodel.KindHeatFlux:
		return []wire.PanelControlSpec{valueEditorWithUnit("value", "Surface heat flux", formatNum(c.Value), "W/m²")}
	case femmodel.KindConvection:
		return []wire.PanelControlSpec{
			valueEditorWithUnit("h", "Film coefficient h", formatNum(c.H), "W/m²·K"),
			valueEditorWithUnit("tinf", "Ambient T∞", formatNum(c.TInf), "K"),
		}
	default:
		return nil
	}
}

// faceRows renders stored raw face keys back into PanelReferenceRow entries.
func faceRows(keys []string) []wire.PanelReferenceRow {
	rows := make([]wire.PanelReferenceRow, len(keys))
	for i, k := range keys {
		rows[i] = wire.PanelReferenceRow{Ref: encodeFaceRef(k), Label: fmt.Sprintf("Face %d", i+1)}
	}
	return rows
}

// openAirPanel opens the spatial Air Region TaskPanel for a study.
func (e *Engine) openAirPanel(studyID string) {
	s, err := e.studyByID(studyID)
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	solids, _ := e.solidBodies()
	p := &openPanel{id: tpAirID, studyID: studyID, solids: solids, air: s.Solver.Air}
	e.showPanel(p, wire.TaskPanelSpec{
		ID: tpAirID, Title: "Air Region — " + s.Name(), Controls: airControls(p),
	})
}

// reshowAirPanel updates the open Air Region TaskPanel in place when mode or truncation changes.
func (e *Engine) reshowAirPanel() {
	e.mu.Lock()
	p := e.panel
	if p == nil || p.id != tpAirID {
		e.mu.Unlock()
		return
	}
	spec := wire.TaskPanelSpec{ID: tpAirID, Title: "Air Region", Controls: airControls(p)}
	e.mu.Unlock()
	if _, err := e.api.TaskPanels().Update(spec); err != nil {
		e.reportStatus("GetDP: air panel: " + err.Error())
	}
}

// airControls renders the Air Region TaskPanel controls for the selected mode.
func airControls(p *openPanel) []wire.PanelControlSpec {
	cs := []wire.PanelControlSpec{
		client.PanelDropdown("mode", "Air region", airModeOptions(), airModeLabel(p.air.Mode)),
	}
	switch p.air.Mode {
	case femmodel.AirAutomaticBox:
		return append(cs, autoBoxControls(p.air)...)
	case femmodel.AirManualBodies:
		bodies := client.PanelReferenceList("bodies", "Air bodies", []string{"body"}, bodyRows(p.air.Bodies, p.solids))
		bodies.Placeholder = "Pick solid bodies representing surrounding air"
		return append(cs, bodies, client.PanelLabel("hint",
			"Selected solid bodies act as surrounding air domains."))
	default:
		return append(cs, client.PanelLabel("hint",
			"No air region — the field is confined to the part."))
	}
}

// autoBoxControls renders the automatic padded air box and infinite-shell controls in mm.
func autoBoxControls(air femmodel.AirRegion) []wire.PanelControlSpec {
	shell := air.Truncation == femmodel.TruncationInfiniteShell
	cs := []wire.PanelControlSpec{
		client.PanelSlider("padding", "Box padding (× part size)", air.PaddingFactor, 1, 10, 0.5),
		client.PanelCheckBox("infshell", "Infinite-shell truncation (open boundary)", shell),
	}
	if shell {
		cs = append(cs,
			valueEditorWithUnit("rint", "Shell inner radius", formatNum(air.ShellRint), "mm"),
			valueEditorWithUnit("rext", "Shell outer radius", formatNum(air.ShellRext), "mm"),
		)
	}
	return append(cs, client.PanelLabel("hint",
		"A padded air box is generated around the part; the field solves in the part and surrounding air."))
}

func airModeOptions() []string { return []string{"Automatic box", "Manual bodies", "None"} }

func airModeLabel(m femmodel.AirMode) string {
	switch m {
	case femmodel.AirAutomaticBox:
		return "Automatic box"
	case femmodel.AirManualBodies:
		return "Manual bodies"
	default:
		return "None"
	}
}

func parseAirMode(label string) femmodel.AirMode {
	switch label {
	case "Automatic box":
		return femmodel.AirAutomaticBox
	case "Manual bodies":
		return femmodel.AirManualBodies
	default:
		return femmodel.AirNone
	}
}

// valueEditorWithUnit constructs a PanelValueEditor annotated with an explicit physical unit.
func valueEditorWithUnit(id, text, value, unit string) wire.PanelControlSpec {
	ctrl := client.PanelValueEditor(id, text, value)
	ctrl.Unit = unit
	return ctrl
}

// studyByID snapshots a study pointer under lock.
func (e *Engine) studyByID(id string) (*femmodel.Study, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.analysis.StudyByID(id)
}

// formatNum renders a float without trailing noise.
func formatNum(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
