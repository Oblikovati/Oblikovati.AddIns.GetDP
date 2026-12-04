// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

// applyPanelEdit routes one control edit into the open spatial TaskPanel draft.
func (e *Engine) applyPanelEdit(windowID, controlID, value string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.panel == nil || e.panel.id != windowID {
		return
	}
	switch windowID {
	case tpRegionID:
		e.panel.applyRegionEdit(controlID, value)
	case tpConstraintID:
		e.panel.applyConstraintEdit(controlID, value)
	case tpAirID:
		if e.panel.applyAirEdit(controlID, value) {
			go e.reshowAirPanel()
		}
	}
}

// applyPanelReferences routes a PanelReferenceList update into the open spatial TaskPanel draft.
func (e *Engine) applyPanelReferences(windowID, controlID string, refs []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.panel == nil || e.panel.id != windowID {
		return
	}
	switch {
	case windowID == tpConstraintID && controlID == "faces":
		e.panel.constraint.Faces = decodeSelectedFaces(refs)
	case windowID == tpRegionID && controlID == "bodies":
		e.panel.region.Bodies = decodeSelectedBodies(refs, e.panel.solids)
	case windowID == tpAirID && controlID == "bodies":
		e.panel.air.Bodies = decodeSelectedBodies(refs, e.panel.solids)
	}
}

// applyRegionEdit mutates the Region TaskPanel draft.
func (p *openPanel) applyRegionEdit(controlID, value string) {
	switch controlID {
	case "name":
		p.region.Name = value
	case "material":
		p.region.Material.Name = value
	case "sigma":
		setNum(&p.region.Material.Sigma, value)
	case "k":
		setNum(&p.region.Material.K, value)
	case "rho":
		setNum(&p.region.Material.Rho, value)
	case "cp":
		setNum(&p.region.Material.Cp, value)
	}
}

// applyConstraintEdit mutates the Boundary Condition TaskPanel draft.
func (p *openPanel) applyConstraintEdit(controlID, value string) {
	switch controlID {
	case "name":
		p.constraint.Name = value
	case "value":
		setNum(&p.constraint.Value, value)
	case "h":
		setNum(&p.constraint.H, value)
	case "tinf":
		setNum(&p.constraint.TInf, value)
	}
}

// applyAirEdit mutates the Air Region TaskPanel draft and reports whether visible controls changed.
func (p *openPanel) applyAirEdit(controlID, value string) bool {
	switch controlID {
	case "mode":
		if m := parseAirMode(value); m != p.air.Mode {
			p.air.Mode = m
			return true
		}
	case "padding":
		setNum(&p.air.PaddingFactor, value)
	case "infshell":
		return p.applyAirShellToggle(value == "true")
	case "rint":
		setNum(&p.air.ShellRint, value)
	case "rext":
		setNum(&p.air.ShellRext, value)
	}
	return false
}

// applyAirShellToggle updates the infinite-shell truncation mode and reports whether it changed.
func (p *openPanel) applyAirShellToggle(enabled bool) bool {
	want := femmodel.TruncationPaddedBox
	if enabled {
		want = femmodel.TruncationInfiniteShell
	}
	if want == p.air.Truncation {
		return false
	}
	p.air.Truncation = want
	return true
}

// setNum parses a numeric edit (with optional trailing unit suffix) into dst.
func setNum(dst *float64, value string) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) == 0 {
		return
	}
	if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
		*dst = v
	}
}

// setInt parses an integer edit into dst, preserving the prior value on invalid input.
func setInt(dst *int, value string) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) == 0 {
		return
	}
	if v, err := strconv.Atoi(fields[0]); err == nil {
		*dst = v
	}
}

// closePanel commits (accepted) or discards the open TaskPanel draft, then refreshes tree and glyphs.
func (e *Engine) closePanel(windowID string, accepted bool) {
	e.mu.Lock()
	p := e.panel
	if p == nil || p.id != windowID {
		e.mu.Unlock()
		return
	}
	e.panel = nil
	var err error
	if accepted {
		err = commitPanel(e.analysis, p)
	}
	e.mu.Unlock()
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	if accepted {
		e.markStudyDirty(p.studyID)
		e.refreshTree()
		e.refreshGlyphs()
	}
}

// applyAndContinuePanel commits a new BC via "+" and resets its face list for the next pick.
func (e *Engine) applyAndContinuePanel(windowID string) {
	e.mu.Lock()
	p := e.panel
	if p == nil || p.id != windowID || p.id != tpConstraintID || !p.isNew {
		e.mu.Unlock()
		return
	}
	err := commitPanel(e.analysis, p)
	studyID := p.studyID
	p.constraint.Faces = nil
	spec := wire.TaskPanelSpec{
		ID:            tpConstraintID,
		Title:         fmt.Sprintf("Boundary Condition — %s", p.constraint.Kind),
		ApplyNewLabel: "+",
		Controls:      constraintControls(p.constraint),
	}
	e.mu.Unlock()
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	e.markStudyDirty(studyID)
	e.refreshTree()
	e.refreshGlyphs()
	_, _ = e.api.TaskPanels().Update(spec)
}

// commitPanel folds an accepted spatial TaskPanel draft into the aggregate (caller holds lock).
func commitPanel(a *femmodel.Analysis, p *openPanel) error {
	s, err := a.StudyByID(p.studyID)
	if err != nil {
		return err
	}
	switch p.id {
	case tpRegionID:
		return s.UpdateRegion(p.region)
	case tpConstraintID:
		return commitConstraintDraft(s, p)
	case tpAirID:
		s.Solver.Air = p.air
		return nil
	default:
		return fmt.Errorf("unknown task panel id %q (expected region, constraint, or air)", p.id)
	}
}

// commitConstraintDraft appends or updates the BC draft.
func commitConstraintDraft(s *femmodel.Study, p *openPanel) error {
	if p.isNew {
		_, err := s.AddConstraint(p.constraint)
		return err
	}
	return s.UpdateConstraint(p.constraint)
}
