// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"encoding/json"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

func panelValueEvent(windowID, controlID, value string) []byte {
	ev, _ := json.Marshal(struct {
		Type      string `json:"type"`
		WindowId  string `json:"windowId"`
		ControlId string `json:"controlId"`
		Value     string `json:"value"`
	}{
		Type:      wire.EventPanelValueChanged,
		WindowId:  windowID,
		ControlId: controlID,
		Value:     value,
	})
	return ev
}

func panelClosedEvent(windowID string, accepted bool) []byte {
	ev, _ := json.Marshal(wire.TaskPanelClosedEvent{
		Type:     wire.EventTaskPanelClosed,
		ID:       windowID,
		Accepted: accepted,
	})
	return ev
}

func panelAppliedEvent(windowID string) []byte {
	ev, _ := json.Marshal(wire.TaskPanelAppliedEvent{
		Type: wire.EventTaskPanelApplied,
		ID:   windowID,
	})
	return ev
}

func modalClosedEvent(dialogID string, accepted bool) []byte {
	ev, _ := json.Marshal(wire.ModalDialogClosedEvent{
		Type:     wire.EventModalDialogClosed,
		ID:       dialogID,
		Accepted: accepted,
	})
	return ev
}

func modalActionEvent(dialogID, action, pageID string) []byte {
	ev, _ := json.Marshal(wire.ModalDialogActionEvent{
		Type:   wire.EventModalDialogAction,
		ID:     dialogID,
		Action: action,
		PageID: pageID,
	})
	return ev
}

func panelReferencesEvent(windowID, controlID string, refs []string) []byte {
	ev, _ := json.Marshal(wire.PanelReferencesChangedEvent{
		Type:      wire.EventPanelReferencesChanged,
		WindowId:  windowID,
		ControlId: controlID,
		Refs:      refs,
	})
	return ev
}

func TestSettingsModalSidebarPagesAndMeshCommit(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.openMeshSettingsModal(activeID(e))
	modal, ok := h.lastModal()
	if !ok {
		t.Fatal("expected ShowModal call")
	}
	if modal.Navigation != types.ModalNavSidebar || modal.ActivePageID != modalPageMesh || len(modal.Pages) != 3 {
		t.Fatalf("modal = %+v, want sidebar navigation with 3 pages active on mesh", modal)
	}
	e.Notify(panelValueEvent(settingsModalID, "size", "0.25 mm"))
	e.Notify(panelValueEvent(settingsModalID, "secondorder", "true"))
	e.Notify(modalClosedEvent(settingsModalID, true))
	waitFor(t, func() bool { return openModalIsNil(e) })
	var mesh femmodel.MeshObject
	e.withAnalysis(func(a *femmodel.Analysis) { mesh = a.Active().Mesh })
	if mesh.SizeModelUnits != 0.25 || !mesh.SecondOrder {
		t.Errorf("mesh after modal OK = %+v, want size 0.25 second-order", mesh)
	}
}

func TestSettingsModalCancelDiscardsDraft(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.openMeshSettingsModal(activeID(e))
	e.Notify(panelValueEvent(settingsModalID, "size", "9"))
	e.Notify(modalClosedEvent(settingsModalID, false))
	waitFor(t, func() bool { return openModalIsNil(e) })
	var mesh femmodel.MeshObject
	e.withAnalysis(func(a *femmodel.Analysis) { mesh = a.Active().Mesh })
	if mesh.SizeModelUnits != 0 {
		t.Errorf("modal cancel leaked draft into aggregate: %+v", mesh)
	}
}

func TestSettingsModalActionsApplyResetAndPageChanged(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.openSolverSettingsModal(activeID(e))
	e.Notify(modalActionEvent(settingsModalID, "pageChanged", modalPageStudy))
	e.Notify(panelValueEvent(settingsModalID, "studyName", "Busbar Thermal"))
	e.Notify(panelValueEvent(settingsModalID, "physics", string(femmodel.PhysicsThermalTransient)))
	waitFor(t, func() bool { return h.count(wire.MethodDialogsUpdateModal) >= 1 })
	e.Notify(panelValueEvent(settingsModalID, "tmax", "12 s"))
	e.Notify(panelValueEvent(settingsModalID, "dt", "0.5 s"))
	e.Notify(panelValueEvent(settingsModalID, "theta", "0.5"))
	e.Notify(panelValueEvent(settingsModalID, "initial", "293.15 K"))
	e.Notify(modalActionEvent(settingsModalID, "apply", ""))
	waitFor(t, func() bool {
		var tmax float64
		e.withAnalysis(func(a *femmodel.Analysis) { tmax = a.Active().Solver.TMax })
		return tmax == 12
	})
	e.Notify(panelValueEvent(settingsModalID, "tmax", "99"))
	updates := h.count(wire.MethodDialogsUpdateModal)
	e.Notify(modalActionEvent(settingsModalID, "reset", ""))
	waitFor(t, func() bool { return h.count(wire.MethodDialogsUpdateModal) > updates })
	e.Notify(modalClosedEvent(settingsModalID, true))
	waitFor(t, func() bool { return openModalIsNil(e) })
	e.withAnalysis(func(a *femmodel.Analysis) {
		if a.Active().Solver.TMax != 12 || a.Active().Name() != "Busbar Thermal" {
			t.Errorf("solver after reset+OK = %+v, name=%q", a.Active().Solver, a.Active().Name())
		}
	})
}

func TestSettingsModalMagnetostaticsLinearSolverControls(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.withAnalysis(func(a *femmodel.Analysis) { a.AddStudy(femmodel.PhysicsMagnetostatics) })
	e.Notify(commandStartedEvent(SolverSettingsCommandID))
	waitFor(t, func() bool { return h.saw(wire.MethodDialogsShowModal) })
	e.Notify(panelValueEvent(settingsModalID, "tolerance", "1e-9"))
	e.Notify(panelValueEvent(settingsModalID, "maxiter", "2500"))
	e.Notify(panelValueEvent(settingsModalID, "precond", "8"))
	e.Notify(modalClosedEvent(settingsModalID, true))
	waitFor(t, func() bool { return openModalIsNil(e) })
	e.withAnalysis(func(a *femmodel.Analysis) {
		ls := a.Active().Solver.Linear
		if ls.Tolerance != 1e-9 || ls.MaxIter != 2500 || ls.Preconditioner != 8 {
			t.Errorf("linear solver = %+v", ls)
		}
	})
}

func TestStudyModalPhysicsSwitchDropsIncompatibleBCs(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.withAnalysis(func(a *femmodel.Analysis) {
		if _, err := a.Active().AddConstraint(femmodel.ConstraintObject{Kind: femmodel.KindVoltage, Value: 5}); err != nil {
			t.Fatal(err)
		}
	})
	e.openStudySettingsModal(activeID(e))
	e.Notify(panelValueEvent(settingsModalID, "physics", string(femmodel.PhysicsThermalSteady)))
	e.Notify(modalClosedEvent(settingsModalID, true))
	waitFor(t, func() bool {
		return strings.Contains(h.lastStatus(), "incompatible boundary condition")
	})
	e.withAnalysis(func(a *femmodel.Analysis) {
		if a.Active().Solver.Physics != femmodel.PhysicsThermalSteady || len(a.Active().Constraints()) != 0 {
			t.Errorf("after switch: physics=%s bcs=%d", a.Active().Solver.Physics, len(a.Active().Constraints()))
		}
	})
}

func TestConstraintTaskPanelUnitsReferencesAndApplyNew(t *testing.T) {
	wantUnits := map[femmodel.ConstraintKind][]string{
		femmodel.KindVoltage:     {"V"},
		femmodel.KindCurrent:     {"A"},
		femmodel.KindTemperature: {"K"},
		femmodel.KindHeatFlux:    {"W/m²"},
		femmodel.KindConvection:  {"W/m²·K", "K"},
	}
	for kind, units := range wantUnits {
		cs := constraintControls(femmodel.ConstraintObject{Kind: kind})
		if cs[1].Kind != types.PanelReferenceList {
			t.Fatalf("kind %s missing face PanelReferenceList", kind)
		}
		for i, u := range units {
			if got := cs[2+i].Unit; got != u {
				t.Errorf("kind %s control[%d] unit = %q, want %q", kind, i, got, u)
			}
		}
	}

	h := &recordingHost{}
	e := NewEngine(h)
	e.showConstraintPanel(activeID(e), femmodel.ConstraintObject{
		Kind: femmodel.KindVoltage, Name: "V+",
	}, true)
	e.Notify(panelReferencesEvent(tpConstraintID, "faces", []string{encodeFaceRef("faceA"), encodeFaceRef("faceB")}))
	e.Notify(panelValueEvent(tpConstraintID, "value", "24 V"))
	e.Notify(panelAppliedEvent(tpConstraintID))
	waitFor(t, func() bool { return h.saw(wire.MethodTaskPanelUpdate) })
	e.Notify(panelClosedEvent(tpConstraintID, false))
	waitFor(t, func() bool { return openPanelIsNil(e) })

	var cs []femmodel.ConstraintObject
	e.withAnalysis(func(a *femmodel.Analysis) { cs = a.Active().Constraints() })
	if len(cs) != 1 || cs[0].Value != 24 || len(cs[0].Faces) != 2 || cs[0].Faces[0] != "faceA" {
		t.Errorf("committed constraint = %+v, want 24 V on faceA/faceB", cs)
	}
}

func TestRegionTaskPanelBodyPickingAndMaterialUnits(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(EditRegionsCommandID))
	waitFor(t, func() bool { return h.saw(wire.MethodTaskPanelShow) })
	panel, ok := h.lastTaskPanel()
	if !ok || panel.ID != tpRegionID {
		t.Fatalf("shown task panel = %+v, want region panel", panel)
	}
	if panel.Controls[1].Kind != types.PanelReferenceList || panel.Controls[3].Unit != "S/m" {
		t.Errorf("region controls missing body ReferenceList or S/m unit: %+v", panel.Controls)
	}
	e.Notify(panelValueEvent(tpRegionID, "name", "Busbar Copper"))
	e.Notify(panelValueEvent(tpRegionID, "material", "Copper C110"))
	e.Notify(panelValueEvent(tpRegionID, "sigma", "5.8e7"))
	e.Notify(panelValueEvent(tpRegionID, "k", "390"))
	e.Notify(panelValueEvent(tpRegionID, "rho", "8940"))
	e.Notify(panelValueEvent(tpRegionID, "cp", "385"))
	e.Notify(panelReferencesEvent(tpRegionID, "bodies", []string{encodeBodyRef("body0")}))
	e.Notify(panelClosedEvent(tpRegionID, true))
	waitFor(t, func() bool { return openPanelIsNil(e) })

	e.withAnalysis(func(a *femmodel.Analysis) {
		r := a.Active().Regions()[0]
		if r.Name != "Busbar Copper" || len(r.Bodies) != 1 || r.Bodies[0] != 0 || r.Material.K != 390 {
			t.Errorf("updated region = %+v", r)
		}
	})
}

func TestAddBCCommandRejectsIncompatibleKind(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(AddTemperatureCommandID))
	waitFor(t, func() bool { return strings.Contains(h.lastStatus(), "does not apply") })
	if !openPanelIsNil(e) {
		t.Error("incompatible BC kind still opened its editor")
	}
}

func TestNewStudyAndStudyCommandsOpenSettingsModal(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(NewThermalCommandID))
	waitFor(t, func() bool { return countStudies(e) == 2 })
	waitFor(t, func() bool { return h.saw(wire.MethodDialogsShowModal) })
	var physics femmodel.PhysicsKind
	e.withAnalysis(func(a *femmodel.Analysis) { physics = a.Active().Solver.Physics })
	if physics != femmodel.PhysicsThermalSteady {
		t.Errorf("new study physics = %s, want thermal", physics)
	}
	e.Notify(commandStartedEvent(DuplicateStudyCommandID))
	waitFor(t, func() bool { return countStudies(e) == 3 })
}

func openPanelIsNil(e *Engine) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.panel == nil
}

func openModalIsNil(e *Engine) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.modal == nil
}
