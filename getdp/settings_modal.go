// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"encoding/json"
	"fmt"
	"strconv"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

const (
	settingsModalID = "com.oblikovati.getdp.modal.settings"
	modalPageStudy  = "study"
	modalPageMesh   = "mesh"
	modalPageSolver = "solver"
)

// settingsDraft holds uncommitted Study, Mesh, and Solver edits inside the centered
// multi-category Settings modal dialog.
type settingsDraft struct {
	studyID    string
	studyName  string
	activePage string
	physics    femmodel.PhysicsKind
	mesh       femmodel.MeshObject
	solver     femmodel.SolverObject
}

// openStudySettingsModal opens the centered Settings modal on the Study category page.
func (e *Engine) openStudySettingsModal(studyID string) {
	e.openSettingsModal(studyID, modalPageStudy)
}

// openMeshSettingsModal opens the centered Settings modal on the Mesh category page.
func (e *Engine) openMeshSettingsModal(studyID string) {
	e.openSettingsModal(studyID, modalPageMesh)
}

// openSolverSettingsModal opens the centered Settings modal on the Solver category page.
func (e *Engine) openSolverSettingsModal(studyID string) {
	e.openSettingsModal(studyID, modalPageSolver)
}

// openSettingsModal snapshots the study into a modal draft and shows the sidebar modal.
func (e *Engine) openSettingsModal(studyID, activePage string) {
	d, err := e.newSettingsDraft(studyID, activePage)
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	spec := buildSettingsModalSpec(d)
	e.mu.Lock()
	e.modal = d
	e.mu.Unlock()
	if _, err := e.api.Dialogs().ShowModal(spec); err != nil {
		e.reportStatus("GetDP: settings modal: " + err.Error())
	}
}

// newSettingsDraft copies a study's global configuration under lock.
func (e *Engine) newSettingsDraft(studyID, activePage string) (*settingsDraft, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, err := e.analysis.StudyByID(studyID)
	if err != nil {
		return nil, err
	}
	return &settingsDraft{
		studyID:    studyID,
		studyName:  s.Name(),
		activePage: activePage,
		physics:    s.Solver.Physics,
		mesh:       s.Mesh,
		solver:     s.Solver,
	}, nil
}

// buildSettingsModalSpec constructs the multi-category sidebar ModalDialogSpec.
func buildSettingsModalSpec(d *settingsDraft) wire.ModalDialogSpec {
	return wire.ModalDialogSpec{
		ID:           settingsModalID,
		Title:        "Study Settings — " + d.studyName,
		Navigation:   types.ModalNavSidebar,
		ActivePageID: d.activePage,
		Pages: []wire.ModalPageSpec{
			studyModalPage(d),
			meshModalPage(d),
			solverModalPage(d),
		},
		OKLabel:     "OK",
		ApplyLabel:  "Apply",
		CancelLabel: "Cancel",
		ResetLabel:  "Reset",
		WidthPx:     560,
		HeightPx:    400,
	}
}

// studyModalPage builds the Study category page (name + physics regime).
func studyModalPage(d *settingsDraft) wire.ModalPageSpec {
	cs := []wire.PanelControlSpec{
		client.PanelTextBox("studyName", "Study name", d.studyName),
		client.PanelDropdown("physics", "Physics regime", physicsOptions(), string(d.physics)),
	}
	if d.physics == femmodel.PhysicsThermalTransient {
		cs = append(cs, transientTimeControls(d.solver)...)
	}
	return wire.ModalPageSpec{ID: modalPageStudy, Title: "Study", Controls: cs}
}

// meshModalPage builds the Mesh category page (element size + polynomial order).
func meshModalPage(d *settingsDraft) wire.ModalPageSpec {
	return wire.ModalPageSpec{
		ID:    modalPageMesh,
		Title: "Mesh",
		Controls: []wire.PanelControlSpec{
			valueEditorWithUnit("size", "Max element size (0 = auto)", formatNum(d.mesh.SizeModelUnits), "mm"),
			client.PanelCheckBox("secondorder", "Second-order tetrahedra", d.mesh.SecondOrder),
		},
	}
}

// solverModalPage builds the Solver category page (time stepping or linear solver knobs).
func solverModalPage(d *settingsDraft) wire.ModalPageSpec {
	return wire.ModalPageSpec{
		ID:       modalPageSolver,
		Title:    "Solver",
		Controls: solverControlsForPhysics(d.physics, d.solver),
	}
}

// solverControlsForPhysics returns the solver controls matching the selected physics.
func solverControlsForPhysics(p femmodel.PhysicsKind, s femmodel.SolverObject) []wire.PanelControlSpec {
	if p == femmodel.PhysicsThermalTransient {
		return transientTimeControls(s)
	}
	if p == femmodel.PhysicsMagnetostatics {
		return iterativeSolverControls(s.Linear)
	}
	return []wire.PanelControlSpec{{
		Kind:            types.PanelCallout,
		ID:              "note",
		Text:            "Static linear study — solved with the vendored SPARSKIT solver.",
		CalloutSeverity: types.CalloutInfo,
	}}
}

// transientTimeControls renders the theta time-integration grid with explicit SI units.
func transientTimeControls(s femmodel.SolverObject) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		valueEditorWithUnit("tmax", "Total time", formatNum(s.TMax), "s"),
		valueEditorWithUnit("dt", "Time step", formatNum(s.DT), "s"),
		client.PanelValueEditor("theta", "Theta (1 = implicit Euler)", formatNum(s.Theta)),
		valueEditorWithUnit("initial", "Initial temperature", formatNum(s.Initial), "K"),
	}
}

// iterativeSolverControls renders SPARSKIT tolerance, iteration cap, and preconditioner.
func iterativeSolverControls(ls femmodel.LinearSolver) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		client.PanelValueEditor("tolerance", "Relative tolerance", formatNum(ls.Tolerance)),
		client.PanelValueEditor("maxiter", "Max iterations", strconv.Itoa(ls.MaxIter)),
		client.PanelValueEditor("precond", "SPARSKIT preconditioner", strconv.Itoa(ls.Preconditioner)),
	}
}

func physicsOptions() []string {
	return []string{
		string(femmodel.PhysicsElectrokinetics),
		string(femmodel.PhysicsThermalSteady),
		string(femmodel.PhysicsThermalTransient),
		string(femmodel.PhysicsElectrostatics),
		string(femmodel.PhysicsMagnetostatics),
	}
}

// applyModalEdit updates the open settings draft and re-renders pages on physics switch.
func (e *Engine) applyModalEdit(controlID, value string) {
	e.mu.Lock()
	d := e.modal
	if d == nil {
		e.mu.Unlock()
		return
	}
	reRender := d.applyControl(controlID, value)
	e.mu.Unlock()
	if reRender {
		go e.refreshSettingsModal()
	}
}

// applyControl mutates one field of settingsDraft and reports whether page controls changed.
func (d *settingsDraft) applyControl(controlID, value string) bool {
	switch controlID {
	case "studyName":
		d.studyName = value
	case "physics":
		next := femmodel.PhysicsKind(value)
		if next != d.physics {
			d.physics = next
			d.solver = femmodel.NewAnalysis().AddStudy(next).Solver
			return true
		}
	case "size":
		setNum(&d.mesh.SizeModelUnits, value)
	case "secondorder":
		d.mesh.SecondOrder = value == "true"
	default:
		d.applySolverControl(controlID, value)
	}
	return false
}

// applySolverControl updates transient or iterative solver fields on the draft.
func (d *settingsDraft) applySolverControl(controlID, value string) {
	switch controlID {
	case "tmax":
		setNum(&d.solver.TMax, value)
	case "dt":
		setNum(&d.solver.DT, value)
	case "theta":
		setNum(&d.solver.Theta, value)
	case "initial":
		setNum(&d.solver.Initial, value)
	case "tolerance":
		setNum(&d.solver.Linear.Tolerance, value)
	case "maxiter":
		setInt(&d.solver.Linear.MaxIter, value)
	case "precond":
		setInt(&d.solver.Linear.Preconditioner, value)
	}
}

// refreshSettingsModal updates the open modal dialog in place after a physics switch.
func (e *Engine) refreshSettingsModal() {
	e.mu.Lock()
	if e.modal == nil {
		e.mu.Unlock()
		return
	}
	spec := buildSettingsModalSpec(e.modal)
	e.mu.Unlock()
	_, _ = e.api.Dialogs().UpdateModal(spec)
}

// onModalDialogClosed handles OK/Cancel completion of the centered Settings modal.
func (e *Engine) onModalDialogClosed(ev []byte) {
	var m wire.ModalDialogClosedEvent
	if json.Unmarshal(ev, &m) == nil && m.ID == settingsModalID {
		go e.closeSettingsModal(m.Accepted)
	}
}

// onModalDialogAction handles Apply, Reset, and category page switches on the Settings modal.
func (e *Engine) onModalDialogAction(ev []byte) {
	var m wire.ModalDialogActionEvent
	if json.Unmarshal(ev, &m) != nil || m.ID != settingsModalID {
		return
	}
	if m.Action == "pageChanged" {
		e.setModalPage(m.PageID)
		return
	}
	go e.handleModalFooterAction(m.Action)
}

// setModalPage records the active sidebar page on the open draft.
func (e *Engine) setModalPage(pageID string) {
	e.mu.Lock()
	if e.modal != nil && pageID != "" {
		e.modal.activePage = pageID
	}
	e.mu.Unlock()
}

// handleModalFooterAction runs non-closing Apply or Reset actions off the session goroutine.
func (e *Engine) handleModalFooterAction(action string) {
	switch action {
	case "apply":
		e.applySettingsModalInPlace()
	case "reset":
		e.resetSettingsModal()
	}
}

// applySettingsModalInPlace commits the current modal draft without closing the dialog.
func (e *Engine) applySettingsModalInPlace() {
	studyID, warn, ok := e.commitOpenModal(false)
	if !ok {
		return
	}
	e.finishSettingsCommit(studyID, warn)
}

// resetSettingsModal reloads the modal draft from the saved study and refreshes in place.
func (e *Engine) resetSettingsModal() {
	e.mu.Lock()
	if e.modal == nil {
		e.mu.Unlock()
		return
	}
	studyID, page := e.modal.studyID, e.modal.activePage
	e.mu.Unlock()
	d, err := e.newSettingsDraft(studyID, page)
	if err != nil {
		return
	}
	e.mu.Lock()
	e.modal = d
	spec := buildSettingsModalSpec(d)
	e.mu.Unlock()
	_, _ = e.api.Dialogs().UpdateModal(spec)
}

// closeSettingsModal commits (accepted) or discards (!accepted) and clears the modal draft.
func (e *Engine) closeSettingsModal(accepted bool) {
	if !accepted {
		e.mu.Lock()
		e.modal = nil
		e.mu.Unlock()
		return
	}
	studyID, warn, ok := e.commitOpenModal(true)
	if ok {
		e.finishSettingsCommit(studyID, warn)
	}
}

// commitOpenModal folds e.modal into e.analysis under lock, optionally closing e.modal.
func (e *Engine) commitOpenModal(clearDraft bool) (string, string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	d := e.modal
	if d == nil {
		return "", "", false
	}
	if clearDraft {
		e.modal = nil
	}
	s, err := e.analysis.StudyByID(d.studyID)
	if err != nil {
		return d.studyID, err.Error(), true
	}
	warn := applyDraftToStudy(s, d)
	return d.studyID, warn, true
}

// applyDraftToStudy writes the settingsDraft fields onto s and returns any BC-drop notice.
func applyDraftToStudy(s *femmodel.Study, d *settingsDraft) string {
	if d.studyName != "" {
		s.Rename(d.studyName)
	}
	s.Mesh = d.mesh
	warn := ""
	if d.physics != s.Solver.Physics {
		if dropped := s.SetPhysics(d.physics); len(dropped) > 0 {
			warn = fmt.Sprintf("physics switched to %s; %d incompatible boundary condition(s) removed", d.physics, len(dropped))
		}
	}
	s.Solver.TMax, s.Solver.DT = d.solver.TMax, d.solver.DT
	s.Solver.Theta, s.Solver.Initial = d.solver.Theta, d.solver.Initial
	s.Solver.Linear = d.solver.Linear
	return warn
}

// finishSettingsCommit marks the study dirty, refreshes browser/glyphs, and reports notices.
func (e *Engine) finishSettingsCommit(studyID, warn string) {
	e.markStudyDirty(studyID)
	e.refreshTree()
	e.refreshGlyphs()
	if warn != "" {
		e.reportStatus("GetDP: " + warn)
	}
}
