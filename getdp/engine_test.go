// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"oblikovati.org/api/wire"
)

// recordingHost is a named fake HostCaller that records outbound wire methods and
// decoded UI/graphics payloads without requiring a live host process.
type recordingHost struct {
	mu                sync.Mutex
	calls             []string
	statusTexts       []string
	createdCmds       []wire.CreateCommandArgs
	registeredEnvs    []wire.EnvironmentSpec
	shownModals       []wire.ModalDialogSpec
	updatedModals     []wire.ModalDialogSpec
	shownTaskPanels   []wire.TaskPanelSpec
	updatedTaskPanels []wire.TaskPanelSpec
	browserPanes      []wire.BrowserPaneSpec
	dockWindows       []wire.DockableWindowSpec
	legends           []wire.ViewportLegendSpec
	graphicsSets      []wire.SetClientGraphicsArgs
}

func (h *recordingHost) Call(method string, payload []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, method)
	h.recordPayload(method, payload)
	return []byte(`{"ok":true}`), nil
}

func (h *recordingHost) recordPayload(method string, payload []byte) {
	switch method {
	case wire.MethodCommandsCreate:
		var a wire.CreateCommandArgs
		if json.Unmarshal(payload, &a) == nil {
			h.createdCmds = append(h.createdCmds, a)
		}
	case wire.MethodStatusSetText:
		var s struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(payload, &s) == nil {
			h.statusTexts = append(h.statusTexts, s.Text)
		}
	case wire.MethodUIRegisterParallelEnvironment:
		var a wire.RegisterParallelEnvironmentArgs
		if json.Unmarshal(payload, &a) == nil {
			h.registeredEnvs = append(h.registeredEnvs, a.Environment)
		}
	default:
		h.recordSurfacePayload(method, payload)
	}
}

func (h *recordingHost) recordSurfacePayload(method string, payload []byte) {
	switch method {
	case wire.MethodDialogsShowModal:
		var a wire.ShowModalDialogArgs
		if json.Unmarshal(payload, &a) == nil {
			h.shownModals = append(h.shownModals, a.Dialog)
		}
	case wire.MethodDialogsUpdateModal:
		var a wire.UpdateModalDialogArgs
		if json.Unmarshal(payload, &a) == nil {
			h.updatedModals = append(h.updatedModals, a.Dialog)
		}
	case wire.MethodTaskPanelShow:
		var a wire.ShowTaskPanelArgs
		if json.Unmarshal(payload, &a) == nil {
			h.shownTaskPanels = append(h.shownTaskPanels, a.Panel)
		}
	case wire.MethodTaskPanelUpdate:
		var a wire.UpdateTaskPanelArgs
		if json.Unmarshal(payload, &a) == nil {
			h.updatedTaskPanels = append(h.updatedTaskPanels, a.Panel)
		}
	default:
		h.recordWorkspacePayload(method, payload)
	}
}

func (h *recordingHost) recordWorkspacePayload(method string, payload []byte) {
	switch method {
	case wire.MethodBrowserSetPane:
		var a wire.SetBrowserPaneArgs
		if json.Unmarshal(payload, &a) == nil {
			h.browserPanes = append(h.browserPanes, a.Pane)
		}
	case wire.MethodDockableWindowsSet:
		var a wire.SetDockableWindowArgs
		if json.Unmarshal(payload, &a) == nil {
			h.dockWindows = append(h.dockWindows, a.Window)
		}
	case wire.MethodClientGraphicsSetLegend:
		var a wire.SetViewportLegendArgs
		if json.Unmarshal(payload, &a) == nil {
			h.legends = append(h.legends, a.Legend)
		}
	case wire.MethodClientGraphicsSet:
		var a wire.SetClientGraphicsArgs
		if json.Unmarshal(payload, &a) == nil {
			h.graphicsSets = append(h.graphicsSets, a)
		}
	}
}

func (h *recordingHost) createdCommandsByID() map[string]wire.CreateCommandArgs {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]wire.CreateCommandArgs, len(h.createdCmds))
	for _, a := range h.createdCmds {
		out[a.ID] = a
	}
	return out
}

func (h *recordingHost) createdCommandTabs() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	tabs := make(map[string]string, len(h.createdCmds))
	for _, a := range h.createdCmds {
		tabs[a.ID] = a.Tab
	}
	return tabs
}

func (h *recordingHost) saw(method string) bool {
	return h.count(method) > 0
}

func (h *recordingHost) callCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.calls)
}

func (h *recordingHost) count(method string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, m := range h.calls {
		if m == method {
			n++
		}
	}
	return n
}

func (h *recordingHost) lastStatus() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.statusTexts) == 0 {
		return ""
	}
	return h.statusTexts[len(h.statusTexts)-1]
}

func (h *recordingHost) lastModal() (wire.ModalDialogSpec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.updatedModals) > 0 {
		return h.updatedModals[len(h.updatedModals)-1], true
	}
	if len(h.shownModals) > 0 {
		return h.shownModals[len(h.shownModals)-1], true
	}
	return wire.ModalDialogSpec{}, false
}

func (h *recordingHost) lastTaskPanel() (wire.TaskPanelSpec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.updatedTaskPanels) > 0 {
		return h.updatedTaskPanels[len(h.updatedTaskPanels)-1], true
	}
	if len(h.shownTaskPanels) > 0 {
		return h.shownTaskPanels[len(h.shownTaskPanels)-1], true
	}
	return wire.TaskPanelSpec{}, false
}

func (h *recordingHost) lastBrowserPane() (wire.BrowserPaneSpec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.browserPanes) == 0 {
		return wire.BrowserPaneSpec{}, false
	}
	return h.browserPanes[len(h.browserPanes)-1], true
}

func (h *recordingHost) lastDockWindow() (wire.DockableWindowSpec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.dockWindows) == 0 {
		return wire.DockableWindowSpec{}, false
	}
	return h.dockWindows[len(h.dockWindows)-1], true
}

func TestSetupRegistersEnvironmentCommandsMonitorAndTree(t *testing.T) {
	h := &recordingHost{}
	if err := NewEngine(h).Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	for _, want := range []string{
		wire.MethodUIRegisterParallelEnvironment,
		wire.MethodCommandsCreate,
		wire.MethodDockableWindowsSet,
		wire.MethodBrowserSetPane,
	} {
		if !h.saw(want) {
			t.Errorf("Setup never called %q (calls: %v)", want, h.calls)
		}
	}
}

func TestRegisteredCommandsLandOnGetDPTab(t *testing.T) {
	h := &recordingHost{}
	if err := NewEngine(h).RegisterCommands(); err != nil {
		t.Fatalf("RegisterCommands: %v", err)
	}
	got := h.createdCommandTabs()
	for _, id := range []string{RunStudyCommandID, DemosCommandID, FinishGetDPCommandID} {
		if got[id] != RibbonTab {
			t.Errorf("command %q on tab %q, want %q", id, got[id], RibbonTab)
		}
	}
}

func TestRunStudyOnHostErrorsWithoutSolver(t *testing.T) {
	t.Setenv("OBK_GETDP_BIN", "/nowhere")
	t.Setenv("OBK_GMSH_BIN", "/nowhere")
	if _, err := NewEngine(&recordingHost{}).RunStudyOnHost(context.Background()); err == nil {
		t.Fatal("RunStudyOnHost should error when the solvers are unavailable")
	}
}

func TestNotifyCommandStartedRunsStudy(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(RunStudyCommandID))
	waitIdle(e)
	if !h.saw(wire.MethodStatusSetText) {
		t.Errorf("study run never reported status (calls: %v)", h.calls)
	}
	if got := h.lastStatus(); !strings.Contains(got, "GetDP study failed") {
		t.Errorf("status = %q, want failure surfaced", got)
	}
}

func TestNotifyStopCommandCancelsInFlightStudy(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	started := make(chan struct{})
	e.runStudy = func(ctx context.Context) (*StudyResult, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	e.launchStudy()
	<-started
	e.Notify(commandStartedEvent(StopSolveCommandID))
	waitIdle(e)
	if !strings.Contains(h.lastStatus(), "canceled") {
		t.Errorf("status = %q, want canceled notice", h.lastStatus())
	}
}

func TestNotifyIgnoresForeignCommand(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent("SomeOtherAddIn.DoThing"))
	waitIdle(e)
	if n := h.callCount(); n != 0 {
		t.Errorf("foreign command triggered %d host calls, want 0", n)
	}
}

func TestNotifyPanelAndBrowserEventsAreSafe(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify([]byte(`{"type":"` + wire.EventPanelValueChanged + `","windowId":"other.panel","controlId":"x","value":"1"}`))
	e.Notify([]byte(`{"type":"` + wire.EventBrowserNode + `","pane":"other.tree","node":"n","gesture":"select"}`))
	e.Notify([]byte(`not json`))
	if n := h.callCount(); n != 0 {
		t.Errorf("panel/browser events triggered %d host calls, want 0", n)
	}
}

func TestRunAndReportRecoversPanic(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.runStudy = func(context.Context) (*StudyResult, error) { panic("mesh exploded") }
	e.Notify(commandStartedEvent(RunStudyCommandID))
	waitIdle(e)
	if got := h.lastStatus(); !strings.Contains(got, "GetDP study crashed") || !strings.Contains(got, "mesh exploded") {
		t.Errorf("status = %q, want the recovered panic surfaced", got)
	}
}

func TestLaunchStudyCoalescesOverlappingTriggers(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	release := make(chan struct{})
	started := make(chan struct{})
	e.runStudy = func(context.Context) (*StudyResult, error) {
		close(started)
		<-release
		return &StudyResult{Physics: "electrokinetics", Elements: 42, FieldLabel: "V", FieldUnit: "V"}, nil
	}
	e.launchStudy()
	<-started
	e.launchStudy()
	close(release)
	waitIdle(e)
	if runs := h.count(wire.MethodStatusSetText); runs != 1 {
		t.Errorf("got %d study reports, want 1", runs)
	}
}

func waitIdle(e *Engine) {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		e.mu.Lock()
		running := e.running
		e.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("waitFor: condition not satisfied within 2 s")
}

func commandStartedEvent(id string) []byte {
	ev, _ := json.Marshal(map[string]string{"type": wire.EventCommandStarted, "command": id})
	return ev
}
