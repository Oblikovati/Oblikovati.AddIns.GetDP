// SPDX-License-Identifier: GPL-2.0-only

// Package getdp is the host-facing core of the GetDP multiphysics add-in: it turns
// host bodies into finite-element studies (surface mesh → volume mesh with physical
// groups → GetDP .pro problem definition → solve → field/table render) using only
// the Apache-2.0 oblikovati.org/api client.
package getdp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

// HostCaller is the transport the engine talks to the host through — matching the
// api/client Caller contract, supplied by the cgo shell at Activate or a fake in tests.
type HostCaller interface {
	Call(method string, req []byte) ([]byte, error)
}

type studyRunState struct {
	running  bool
	solved   bool
	elements int
}

// Engine runs GetDP simulation studies against a live host.
type Engine struct {
	host HostCaller
	api  *client.Client

	mu           sync.Mutex
	analysis     *femmodel.Analysis
	panel        *openPanel
	modal        *settingsDraft
	studyStates  map[string]studyRunState
	residuals    residualSeries
	selectedNode string
	running      bool
	cancelRun    context.CancelFunc

	runStudy func(ctx context.Context) (*StudyResult, error)
}

// NewEngine binds the engine to the host transport with a default study model.
//
//	eng := getdp.NewEngine(caller)
func NewEngine(host HostCaller) *Engine {
	e := &Engine{
		host:        host,
		api:         client.New(host),
		analysis:    femmodel.NewAnalysis(),
		studyStates: make(map[string]studyRunState),
	}
	e.runStudy = e.RunStudyOnHost
	return e
}

// Notify receives host push-event JSON payloads. Handlers that make host calls spawn
// separate goroutines so the host's session goroutine never blocks.
//
//	eng.Notify(eventPayload)
func (e *Engine) Notify(ev []byte) {
	var hdr struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(ev, &hdr) != nil {
		return
	}
	if e.dispatchDialogEvent(hdr.Type, ev) {
		return
	}
	switch hdr.Type {
	case wire.EventCommandStarted:
		e.onCommandStarted(ev)
	case wire.EventBrowserNode:
		e.onBrowserNode(ev)
	}
}

// dispatchDialogEvent routes panel, task-panel, and modal push events, returning true when matched.
func (e *Engine) dispatchDialogEvent(kind string, ev []byte) bool {
	switch kind {
	case wire.EventPanelValueChanged:
		e.onPanelValueChanged(ev)
	case wire.EventPanelReferencesChanged:
		e.onPanelReferencesChanged(ev)
	case wire.EventTaskPanelClosed:
		e.onTaskPanelClosed(ev)
	case wire.EventTaskPanelApplied:
		e.onTaskPanelApplied(ev)
	case wire.EventModalDialogClosed:
		e.onModalDialogClosed(ev)
	case wire.EventModalDialogAction:
		e.onModalDialogAction(ev)
	default:
		return false
	}
	return true
}

// onPanelValueChanged routes a control edit to either the open modal or open task panel.
func (e *Engine) onPanelValueChanged(ev []byte) {
	var p struct {
		WindowId  string `json:"windowId"`
		ControlId string `json:"controlId"`
		Value     string `json:"value"`
	}
	if json.Unmarshal(ev, &p) != nil {
		return
	}
	if p.WindowId == settingsModalID {
		e.applyModalEdit(p.ControlId, p.Value)
		return
	}
	e.applyPanelEdit(p.WindowId, p.ControlId, p.Value)
}

// onPanelReferencesChanged routes a referenceList edit into the open spatial task panel.
func (e *Engine) onPanelReferencesChanged(ev []byte) {
	var p wire.PanelReferencesChangedEvent
	if json.Unmarshal(ev, &p) == nil {
		e.applyPanelReferences(p.WindowId, p.ControlId, p.Refs)
	}
}

// onTaskPanelClosed commits or discards the open spatial task panel draft.
func (e *Engine) onTaskPanelClosed(ev []byte) {
	var p wire.TaskPanelClosedEvent
	if json.Unmarshal(ev, &p) == nil {
		go e.closePanel(p.ID, p.Accepted)
	}
}

// onTaskPanelApplied commits the current BC draft and resets the picker for the next BC.
func (e *Engine) onTaskPanelApplied(ev []byte) {
	var p wire.TaskPanelAppliedEvent
	if json.Unmarshal(ev, &p) == nil {
		go e.applyAndContinuePanel(p.ID)
	}
}

// onBrowserNode routes gestures on GetDP's browser pane.
func (e *Engine) onBrowserNode(ev []byte) {
	var b wire.BrowserNodeEvent
	if json.Unmarshal(ev, &b) == nil && b.Pane == StudyBrowserPaneID {
		e.rememberSelection(b.Node)
		go e.handleStudyNode(b.Node, b.Gesture, b.MenuItem)
	}
}

// rememberSelection records the last-clicked tree node.
func (e *Engine) rememberSelection(node string) {
	e.mu.Lock()
	e.selectedNode = node
	e.mu.Unlock()
}

// launchStudy starts one study goroutine, coalescing overlapping triggers.
func (e *Engine) launchStudy() {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	studyID := e.analysis.Active().ID()
	e.running, e.cancelRun = true, cancel
	st := e.studyStates[studyID]
	st.running = true
	e.studyStates[studyID] = st
	e.mu.Unlock()
	go e.runAndReport(ctx, studyID)
}

// stopStudy cancels the in-flight solve, if any.
func (e *Engine) stopStudy() {
	e.mu.Lock()
	cancel := e.cancelRun
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// runAndReport runs one study, updates browser status, and reports its outcome.
func (e *Engine) runAndReport(ctx context.Context, studyID string) {
	defer e.finishStudyRun(studyID)
	e.refreshTree()
	res, err := e.runStudy(ctx)
	if err != nil {
		e.markStudyDirty(studyID)
		e.refreshTree()
		e.reportStatus("GetDP study failed: " + err.Error())
		return
	}
	e.markStudySolved(studyID, res.Elements)
	e.refreshTree()
	e.reportStatus(res.Summary())
}

// finishStudyRun surfaces any unexpected panic on the status bar before clearing running state.
func (e *Engine) finishStudyRun(studyID string) {
	if r := recover(); r != nil {
		e.markStudyDirty(studyID)
		e.refreshTree()
		e.reportStatus(fmt.Sprintf("GetDP study crashed: %v", r))
	}
	e.mu.Lock()
	e.running, e.cancelRun = false, nil
	st := e.studyStates[studyID]
	st.running = false
	e.studyStates[studyID] = st
	e.mu.Unlock()
}

// markStudyDirty marks a study's solved results stale after an edit.
func (e *Engine) markStudyDirty(studyID string) {
	e.mu.Lock()
	st := e.studyStates[studyID]
	st.running, st.solved = false, false
	e.studyStates[studyID] = st
	e.mu.Unlock()
}

// markStudyMeshed records a completed mesh element count on the study state.
func (e *Engine) markStudyMeshed(studyID string, elements int) {
	e.mu.Lock()
	st := e.studyStates[studyID]
	st.elements, st.solved = elements, false
	e.studyStates[studyID] = st
	e.mu.Unlock()
}

// markStudySolved marks a study solved with its final element count.
func (e *Engine) markStudySolved(studyID string, elements int) {
	e.mu.Lock()
	e.studyStates[studyID] = studyRunState{solved: true, elements: elements}
	e.mu.Unlock()
}

// reportStatus surfaces an outcome on the host status bar.
func (e *Engine) reportStatus(msg string) { _, _ = e.api.Status().SetText(msg) }

// withAnalysis runs fn under the model lock.
func (e *Engine) withAnalysis(fn func(a *femmodel.Analysis)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	fn(e.analysis)
}
