// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"fmt"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

// StudyBrowserPaneID is GetDP's left browser pane holding the study tree.
const StudyBrowserPaneID = "com.oblikovati.getdp.tree"

// ShowStudyTree declares or replaces the GetDP Study browser pane from the aggregate
// and live study run states, outside the model lock.
//
//	err := eng.ShowStudyTree()
func (e *Engine) ShowStudyTree() error {
	e.mu.Lock()
	states := copyStudyStates(e.studyStates)
	nodes := studyNodesWithState(e.analysis, states)
	e.mu.Unlock()
	_, err := e.api.Browser().SetPane(wire.BrowserPaneSpec{
		ID: StudyBrowserPaneID, Title: "GetDP Study", Nodes: nodes,
	})
	return err
}

func copyStudyStates(src map[string]studyRunState) map[string]studyRunState {
	out := make(map[string]studyRunState, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// refreshTree redraws the tree after a model or run-state mutation.
func (e *Engine) refreshTree() { _ = e.ShowStudyTree() }

// studyNodes projects the aggregate into browser nodes with default unsolved states.
func studyNodes(a *femmodel.Analysis) []wire.BrowserNodeSpec {
	return studyNodesWithState(a, nil)
}

// studyNodesWithState projects the aggregate and per-study run states into the tree.
func studyNodesWithState(a *femmodel.Analysis, states map[string]studyRunState) []wire.BrowserNodeSpec {
	kids := make([]wire.BrowserNodeSpec, 0, len(a.Studies()))
	for _, s := range a.Studies() {
		kids = append(kids, studyNode(s, s == a.Active(), states[s.ID()]))
	}
	return []wire.BrowserNodeSpec{{
		ID:        "studies",
		Label:     "Studies",
		IconSVG:   iconSVG("cmd-getdp-newstudy-32"),
		BadgeText: fmt.Sprintf("%d", len(kids)),
		Expanded:  true,
		Menu:      []wire.BrowserMenuItem{{ID: "newstudy", Label: "New Study…"}},
		Children:  kids,
	}}
}

// studyNode renders one study with its status badge, visibility flag, and child sections.
func studyNode(s *femmodel.Study, active bool, st studyRunState) wire.BrowserNodeSpec {
	label := s.Name()
	if active {
		label += "  [active]"
	}
	status, badge := classifyStudyStatus(s, st)
	vis := active
	return wire.BrowserNodeSpec{
		ID:        "study:" + s.ID(),
		Label:     label,
		IconSVG:   physicsIcon(s.Solver.Physics),
		Status:    status,
		BadgeText: badge,
		Visible:   &vis,
		Selected:  active,
		Expanded:  active,
		Menu:      studyMenu(),
		Children:  studySectionNodes(s, st),
	}
}

// studySectionNodes builds the five child sections of one study node.
func studySectionNodes(s *femmodel.Study, st studyRunState) []wire.BrowserNodeSpec {
	return []wire.BrowserNodeSpec{
		physicsNode(s),
		regionsNode(s),
		constraintsNode(s),
		meshNode(s, st),
		solverNode(s, st),
	}
}

// classifyStudyStatus maps a study's prerequisites and solve state onto BrowserNodeStatus + BadgeText.
func classifyStudyStatus(s *femmodel.Study, st studyRunState) (types.BrowserNodeStatus, string) {
	if st.running {
		return types.BrowserStatusActive, "Running"
	}
	if !studyPrerequisitesMet(s) {
		return types.BrowserStatusWarning, "Incomplete"
	}
	if st.solved {
		return types.BrowserStatusValid, "Solved"
	}
	return types.BrowserStatusStale, "Dirty"
}

// studyPrerequisitesMet reports whether a study has bound excitations/BCs ready to solve.
func studyPrerequisitesMet(s *femmodel.Study) bool {
	if s.Solver.Physics == femmodel.PhysicsMagnetostatics {
		return len(s.Coils()) > 0
	}
	if len(s.Constraints()) == 0 {
		return false
	}
	for _, c := range s.Constraints() {
		if len(c.Faces) == 0 {
			return false
		}
	}
	return true
}

func physicsNode(s *femmodel.Study) wire.BrowserNodeSpec {
	return wire.BrowserNodeSpec{
		ID:        "physics:" + s.ID(),
		Label:     "Physics: " + string(s.Solver.Physics),
		IconSVG:   iconSVG("cmd-getdp-settings-16"),
		Status:    types.BrowserStatusValid,
		BadgeText: string(s.Solver.Physics),
		Menu:      editMenu(),
	}
}

func meshNode(s *femmodel.Study, st studyRunState) wire.BrowserNodeSpec {
	status, badge := types.BrowserStatusStale, "Dirty"
	if st.elements > 0 {
		status, badge = types.BrowserStatusValid, fmt.Sprintf("%d el", st.elements)
	}
	return wire.BrowserNodeSpec{
		ID:        "mesh:" + s.ID(),
		Label:     meshLabel(s.Mesh),
		IconSVG:   iconSVG("cmd-getdp-settings-16"),
		Status:    status,
		BadgeText: badge,
		Menu:      editMenu(),
	}
}

func solverNode(s *femmodel.Study, st studyRunState) wire.BrowserNodeSpec {
	status, badge := types.BrowserStatusStale, "Dirty"
	if st.running {
		status, badge = types.BrowserStatusActive, "Running"
	} else if st.solved {
		status, badge = types.BrowserStatusValid, "Solved"
	}
	return wire.BrowserNodeSpec{
		ID:        "solver:" + s.ID(),
		Label:     "Solver",
		IconSVG:   iconSVG("cmd-getdp-settings-16"),
		Status:    status,
		BadgeText: badge,
		Menu:      editMenu(),
	}
}

// regionsNode lists body regions plus the surrounding air domain for open-boundary EM studies.
func regionsNode(s *femmodel.Study) wire.BrowserNodeSpec {
	kids := make([]wire.BrowserNodeSpec, 0, len(s.Regions())+1)
	for _, r := range s.Regions() {
		kids = append(kids, regionChildNode(r))
	}
	if femmodel.NeedsAir(s.Solver.Physics) {
		kids = append(kids, airChildNode(s))
	}
	return wire.BrowserNodeSpec{
		ID:        "regions:" + s.ID(),
		Label:     "Regions",
		IconSVG:   iconSVG("cmd-getdp-regions-32"),
		Status:    types.BrowserStatusValid,
		BadgeText: fmt.Sprintf("%d", len(kids)),
		Expanded:  true,
		Children:  kids,
	}
}

func regionChildNode(r femmodel.RegionObject) wire.BrowserNodeSpec {
	vis := true
	return wire.BrowserNodeSpec{
		ID:            "region:" + r.ID,
		Label:         fmt.Sprintf("%s (%s)", r.Name, r.Material.Name),
		IconSVG:       iconSVG("cmd-getdp-materials-16"),
		Status:        types.BrowserStatusValid,
		BadgeText:     r.Material.Name,
		Visible:       &vis,
		HighlightRefs: encodedBodyHighlightRefs(r.Bodies),
		Menu:          editMenu(),
	}
}

func airChildNode(s *femmodel.Study) wire.BrowserNodeSpec {
	air := s.Solver.Air
	vis := air.Mode != femmodel.AirNone
	status := types.BrowserStatusValid
	if air.Mode == femmodel.AirNone || (air.Mode == femmodel.AirManualBodies && len(air.Bodies) == 0) {
		status = types.BrowserStatusWarning
	}
	return wire.BrowserNodeSpec{
		ID:            "air:" + s.ID(),
		Label:         airLabel(air),
		IconSVG:       iconSVG("cmd-getdp-airbox-16"),
		Status:        status,
		BadgeText:     airBadge(air),
		Visible:       &vis,
		HighlightRefs: encodedBodyHighlightRefs(air.Bodies),
		Menu:          editMenu(),
	}
}

func airLabel(air femmodel.AirRegion) string {
	switch air.Mode {
	case femmodel.AirAutomaticBox:
		if air.Truncation == femmodel.TruncationInfiniteShell {
			return "Air: automatic ∞-shell"
		}
		return fmt.Sprintf("Air: automatic box (pad %g×)", air.PaddingFactor)
	case femmodel.AirManualBodies:
		return "Air: manual bodies"
	default:
		return "Air: none"
	}
}

func airBadge(air femmodel.AirRegion) string {
	switch air.Mode {
	case femmodel.AirAutomaticBox:
		if air.Truncation == femmodel.TruncationInfiniteShell {
			return "∞-shell"
		}
		return fmt.Sprintf("%g×", air.PaddingFactor)
	case femmodel.AirManualBodies:
		return fmt.Sprintf("%d body", len(air.Bodies))
	default:
		return "Off"
	}
}

// constraintsNode lists the study's BCs with Warning/Valid status, unit badges, and face highlights.
func constraintsNode(s *femmodel.Study) wire.BrowserNodeSpec {
	label := "Boundary Conditions"
	status := types.BrowserStatusValid
	if len(s.Constraints()) == 0 {
		label += "  [!]"
		status = types.BrowserStatusWarning
	}
	kids := make([]wire.BrowserNodeSpec, 0, len(s.Constraints()))
	for _, c := range s.Constraints() {
		child := constraintChildNode(c)
		if child.Status == types.BrowserStatusWarning {
			status = types.BrowserStatusWarning
		}
		kids = append(kids, child)
	}
	return wire.BrowserNodeSpec{
		ID:        "bcs:" + s.ID(),
		Label:     label,
		IconSVG:   iconSVG("cmd-getdp-bc-32"),
		Status:    status,
		BadgeText: fmt.Sprintf("%d", len(kids)),
		Expanded:  true,
		Children:  kids,
	}
}

func constraintChildNode(c femmodel.ConstraintObject) wire.BrowserNodeSpec {
	vis := true
	status := types.BrowserStatusValid
	if len(c.Faces) == 0 {
		status = types.BrowserStatusWarning
	}
	return wire.BrowserNodeSpec{
		ID:            "bc:" + c.ID,
		Label:         constraintLabel(c),
		IconSVG:       constraintIcon(c.Kind),
		Status:        status,
		BadgeText:     constraintBadge(c),
		Visible:       &vis,
		HighlightRefs: encodedFaceHighlightRefs(c.Faces),
		Menu:          append(editMenu(), wire.BrowserMenuItem{ID: "delete", Label: "Delete"}),
	}
}

func constraintLabel(c femmodel.ConstraintObject) string {
	if len(c.Faces) == 0 {
		return c.Name + "  [!] no faces"
	}
	return fmt.Sprintf("%s — %d face(s)", c.Name, len(c.Faces))
}

func constraintBadge(c femmodel.ConstraintObject) string {
	switch c.Kind {
	case femmodel.KindVoltage:
		return fmt.Sprintf("%g V", c.Value)
	case femmodel.KindCurrent:
		return fmt.Sprintf("%g A", c.Value)
	case femmodel.KindTemperature:
		return fmt.Sprintf("%g K", c.Value)
	case femmodel.KindHeatFlux:
		return fmt.Sprintf("%g W/m²", c.Value)
	case femmodel.KindConvection:
		return fmt.Sprintf("%g W/m²·K", c.H)
	default:
		return ""
	}
}

func encodedFaceHighlightRefs(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	refs := make([]string, len(keys))
	for i, k := range keys {
		refs[i] = encodeFaceRef(k)
	}
	return refs
}

func encodedBodyHighlightRefs(bodies []int) []string {
	if len(bodies) == 0 {
		return nil
	}
	refs := make([]string, len(bodies))
	for i, idx := range bodies {
		refs[i] = encodeBodyRef(fmt.Sprintf("body%d", idx))
	}
	return refs
}

func meshLabel(m femmodel.MeshObject) string {
	size := "auto"
	if m.SizeModelUnits > 0 {
		size = fmt.Sprintf("%g mm", m.SizeModelUnits)
	}
	order := "1st order"
	if m.SecondOrder {
		order = "2nd order"
	}
	return fmt.Sprintf("Mesh: %s, %s", size, order)
}

func physicsIcon(p femmodel.PhysicsKind) string {
	switch p {
	case femmodel.PhysicsThermalSteady, femmodel.PhysicsThermalTransient:
		return iconSVG("cmd-getdp-thermal-16")
	default:
		return iconSVG("cmd-getdp-elekin-16")
	}
}

func constraintIcon(k femmodel.ConstraintKind) string {
	switch k {
	case femmodel.KindVoltage, femmodel.KindCurrent:
		return iconSVG("cmd-getdp-elekin-16")
	default:
		return iconSVG("cmd-getdp-thermal-16")
	}
}

func studyMenu() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{
		{ID: "run", Label: "Run Study"},
		{ID: "setactive", Label: "Set Active"},
		{ID: "duplicate", Label: "Duplicate"},
		{ID: "delete", Label: "Delete"},
	}
}

func editMenu() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{{ID: "edit", Label: "Edit…"}}
}

// handleStudyNode routes context-menu actions and double-click gestures on tree nodes.
func (e *Engine) handleStudyNode(node, gesture, menuItem string) {
	action := menuItem
	if gesture == "double" || gesture == "doubleclick" || gesture == "open" {
		action = "edit"
	}
	switch action {
	case "run":
		e.launchStudy()
	case "newstudy":
		e.reportStatus("Pick a physics under the ribbon's New Study flyout.")
	case "setactive", "duplicate", "delete":
		e.mutateStudyFromNode(node, action)
	case "edit":
		e.openEditorForNode(node)
	}
}

// mutateStudyFromNode applies a study-level tree action or BC delete and redraws.
func (e *Engine) mutateStudyFromNode(node, action string) {
	if action == "delete" && strings.HasPrefix(node, "bc:") {
		e.deleteConstraintFromNode(strings.TrimPrefix(node, "bc:"))
		return
	}
	id, ok := strings.CutPrefix(node, "study:")
	if !ok {
		return
	}
	err := e.applyStudyMutation(id, action)
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	e.refreshTree()
}

func (e *Engine) applyStudyMutation(id, action string) error {
	var err error
	e.withAnalysis(func(a *femmodel.Analysis) {
		switch action {
		case "setactive":
			err = a.SetActive(id)
		case "duplicate":
			_, err = a.DuplicateStudy(id)
		case "delete":
			err = a.RemoveStudy(id)
		}
	})
	return err
}

func (e *Engine) deleteConstraintFromNode(constraintID string) {
	studyID, _, _ := strings.Cut(constraintID, "/")
	var err error
	e.withAnalysis(func(a *femmodel.Analysis) {
		if s, findErr := a.StudyByID(studyID); findErr == nil {
			err = s.RemoveConstraint(constraintID)
		} else {
			err = findErr
		}
	})
	if err != nil {
		e.reportStatus("GetDP: " + err.Error())
		return
	}
	e.markStudyDirty(studyID)
	e.refreshTree()
	e.refreshGlyphs()
}

// openEditorForNode routes global settings to ShowModal and spatial scoping to TaskPanels.
func (e *Engine) openEditorForNode(node string) {
	kind, id, ok := strings.Cut(node, ":")
	if !ok {
		return
	}
	switch kind {
	case "physics", "study":
		e.openStudySettingsModal(id)
	case "mesh":
		e.openMeshSettingsModal(id)
	case "solver":
		e.openSolverSettingsModal(id)
	case "region":
		e.openRegionPanel(id)
	case "air":
		e.openAirPanel(id)
	case "bc":
		e.openConstraintPanel(id)
	}
}
