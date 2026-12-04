// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

func TestStudyNodesProjection(t *testing.T) {
	a := femmodel.NewAnalysis()
	s2 := a.AddStudy(femmodel.PhysicsThermalSteady)
	if _, err := s2.AddConstraint(femmodel.ConstraintObject{Kind: femmodel.KindTemperature, Value: 300}); err != nil {
		t.Fatal(err)
	}
	nodes := studyNodes(a)
	if len(nodes) != 1 || nodes[0].ID != "studies" {
		t.Fatalf("root = %+v, want one studies node", nodes)
	}
	kids := nodes[0].Children
	if len(kids) != 2 {
		t.Fatalf("studies children = %d, want 2", len(kids))
	}
	if strings.Contains(kids[0].Label, "[active]") || !strings.Contains(kids[1].Label, "[active]") {
		t.Errorf("active suffix on wrong study: %q / %q", kids[0].Label, kids[1].Label)
	}
	assertPrereqFlags(t, kids)
}

func assertPrereqFlags(t *testing.T, kids []wire.BrowserNodeSpec) {
	t.Helper()
	bcs1 := childByPrefix(t, kids[0], "bcs:")
	if !strings.Contains(bcs1.Label, "[!]") || bcs1.Status != types.BrowserStatusWarning {
		t.Errorf("empty BC section not flagged: %+v", bcs1)
	}
	bcs2 := childByPrefix(t, kids[1], "bcs:")
	if len(bcs2.Children) != 1 || !strings.Contains(bcs2.Children[0].Label, "[!] no faces") ||
		bcs2.Children[0].Status != types.BrowserStatusWarning {
		t.Errorf("faceless BC not flagged: %+v", bcs2.Children)
	}
}

func TestBrowserNodeStatusesBadgesVisibilityAndHighlights(t *testing.T) {
	a := femmodel.NewAnalysis()
	s := a.Active()
	r := s.Regions()[0]
	r.Bodies = []int{0}
	if err := s.UpdateRegion(r); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddConstraint(femmodel.ConstraintObject{
		Kind: femmodel.KindVoltage, Name: "V+", Faces: []string{"faceA"}, Value: 24,
	}); err != nil {
		t.Fatal(err)
	}

	// Configured, unsolved -> BrowserStatusStale ("Dirty").
	dirtyStudy := studyNodesWithState(a, nil)[0].Children[0]
	if dirtyStudy.Status != types.BrowserStatusStale || dirtyStudy.BadgeText != "Dirty" {
		t.Errorf("dirty study = %v / %q, want stale / Dirty", dirtyStudy.Status, dirtyStudy.BadgeText)
	}
	if dirtyStudy.Visible == nil || !*dirtyStudy.Visible {
		t.Errorf("active study Visible = %v, want true", dirtyStudy.Visible)
	}
	bcNode := childByPrefix(t, dirtyStudy, "bcs:").Children[0]
	wantRefs := []string{encodeFaceRef("faceA")}
	if bcNode.Status != types.BrowserStatusValid || bcNode.BadgeText != "24 V" ||
		!reflect.DeepEqual(bcNode.HighlightRefs, wantRefs) || bcNode.Visible == nil || !*bcNode.Visible {
		t.Errorf("bc node = %+v", bcNode)
	}
	regNode := childByPrefix(t, dirtyStudy, "regions:").Children[0]
	if !reflect.DeepEqual(regNode.HighlightRefs, []string{encodeBodyRef("body0")}) {
		t.Errorf("region HighlightRefs = %v", regNode.HighlightRefs)
	}

	// Running -> BrowserStatusActive ("Running").
	runningStates := map[string]studyRunState{s.ID(): {running: true}}
	runStudy := studyNodesWithState(a, runningStates)[0].Children[0]
	if runStudy.Status != types.BrowserStatusActive || runStudy.BadgeText != "Running" {
		t.Errorf("running study = %v / %q, want active / Running", runStudy.Status, runStudy.BadgeText)
	}

	// Solved -> BrowserStatusValid ("Solved"), mesh badge reports elements.
	solvedStates := map[string]studyRunState{s.ID(): {solved: true, elements: 128}}
	solvedStudy := studyNodesWithState(a, solvedStates)[0].Children[0]
	if solvedStudy.Status != types.BrowserStatusValid || solvedStudy.BadgeText != "Solved" {
		t.Errorf("solved study = %v / %q, want valid / Solved", solvedStudy.Status, solvedStudy.BadgeText)
	}
	mesh := childByPrefix(t, solvedStudy, "mesh:")
	if mesh.Status != types.BrowserStatusValid || mesh.BadgeText != "128 el" {
		t.Errorf("solved mesh = %+v", mesh)
	}
}

func childByPrefix(t *testing.T, node wire.BrowserNodeSpec, prefix string) wire.BrowserNodeSpec {
	t.Helper()
	for _, c := range node.Children {
		if strings.HasPrefix(c.ID, prefix) {
			return c
		}
	}
	t.Fatalf("node %q has no %q child (children: %+v)", node.ID, prefix, node.Children)
	return wire.BrowserNodeSpec{}
}

func TestRegionsNodeShowsAirForEMStudies(t *testing.T) {
	a := femmodel.NewAnalysis()
	a.AddStudy(femmodel.PhysicsElectrostatics)
	kids := studyNodes(a)[0].Children
	esRegions := childByPrefix(t, kids[len(kids)-1], "regions:")
	air := childByPrefix(t, esRegions, "air:")
	if !strings.Contains(air.Label, "automatic box") || air.Status != types.BrowserStatusValid {
		t.Errorf("air node = %+v, want valid automatic-box summary", air)
	}
	ekRegions := childByPrefix(t, kids[0], "regions:")
	for _, c := range ekRegions.Children {
		if strings.HasPrefix(c.ID, "air:") {
			t.Errorf("confined study must not show an air node: %+v", c)
		}
	}
}

func TestTreeMenuMutationsAndDoubleClickRouting(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	var firstID, bcID string
	e.withAnalysis(func(a *femmodel.Analysis) {
		firstID = a.Active().ID()
		var err error
		bcID, err = a.Active().AddConstraint(femmodel.ConstraintObject{
			Kind: femmodel.KindVoltage, Name: "V+", Faces: []string{"faceA"}, Value: 5,
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	e.Notify(browserEvent("bc:"+bcID, "double", ""))
	waitFor(t, func() bool { return h.saw(wire.MethodTaskPanelShow) })
	e.Notify(panelClosedEvent(tpConstraintID, false))
	waitFor(t, func() bool { return openPanelIsNil(e) })

	e.Notify(browserEvent("mesh:"+firstID, "double", ""))
	waitFor(t, func() bool { return h.saw(wire.MethodDialogsShowModal) })
	e.Notify(modalClosedEvent(settingsModalID, false))
	waitFor(t, func() bool { return openModalIsNil(e) })

	e.Notify(browserEvent("bc:"+bcID, "menu", "delete"))
	waitFor(t, func() bool {
		var n int
		e.withAnalysis(func(a *femmodel.Analysis) { n = len(a.Active().Constraints()) })
		return n == 0
	})

	e.Notify(browserEvent("study:"+firstID, "menu", "duplicate"))
	waitFor(t, func() bool { return countStudies(e) == 2 })
	e.Notify(browserEvent("study:"+firstID, "menu", "setactive"))
	waitFor(t, func() bool { return activeID(e) == firstID })
	e.Notify(browserEvent("study:"+firstID, "menu", "delete"))
	waitFor(t, func() bool { return countStudies(e) == 1 })
	pane, ok := h.lastBrowserPane()
	if !ok || pane.Title != "GetDP Study" {
		t.Errorf("pane = %+v, want Title GetDP Study", pane)
	}
}

func browserEvent(node, gesture, menuItem string) []byte {
	return []byte(`{"type":"browser.node","pane":"` + StudyBrowserPaneID + `","node":"` + node +
		`","gesture":"` + gesture + `","menuItem":"` + menuItem + `"}`)
}

func countStudies(e *Engine) int {
	n := 0
	e.withAnalysis(func(a *femmodel.Analysis) { n = len(a.Studies()) })
	return n
}

func activeID(e *Engine) string {
	var id string
	e.withAnalysis(func(a *femmodel.Analysis) { id = a.Active().ID() })
	return id
}
