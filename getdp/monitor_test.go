// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func TestRunMonitorProgressLogViewAndLogScaleResidualPlot(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	sampleLog := strings.Join([]string{
		"Info    : 0  1.000000e+00",
		"Info    : 1  4.200000e-03",
		"Warning : Coarse boundary layer",
		"Info    : 2  8.500000e-09",
		"Error   : Sample diagnostic line",
	}, "\n")
	e.recordSolverLog(sampleLog)
	e.showMonitor("solving with GetDP…", []string{
		"Info    : 1  4.200000e-03",
		"Warning : Coarse boundary layer",
		"Error   : Sample diagnostic line",
	})

	win, ok := h.lastDockWindow()
	if !ok {
		t.Fatal("expected MonitorWindowID DockableWindows.Set call")
	}
	if win.ID != MonitorWindowID || win.Dock != types.DockBottom || !win.Visible {
		t.Fatalf("monitor window = %+v", win)
	}
	if win.Placement == nil || win.Placement.EnvironmentID != ParallelEnvironmentID ||
		win.Placement.Startup != types.StartupWithEnvironment {
		t.Errorf("monitor placement = %+v", win.Placement)
	}
	if len(win.Controls) != 3 {
		t.Fatalf("monitor controls = %d, want 3 (progress, plot, log)", len(win.Controls))
	}

	prog := win.Controls[0]
	if prog.Kind != types.PanelProgressBar || prog.CommandID != StopSolveCommandID || prog.Progress != 0.5 {
		t.Errorf("progress control = %+v", prog)
	}

	plotCtrl := win.Controls[1]
	if plotCtrl.Kind != types.PanelPlot || plotCtrl.Plot == nil {
		t.Fatalf("plot control = %+v", plotCtrl)
	}
	if plotCtrl.Plot.YAxis.Scale != types.PlotScaleLog10 {
		t.Errorf("YAxis.Scale = %q, want %q", plotCtrl.Plot.YAxis.Scale, types.PlotScaleLog10)
	}
	gotSeries := plotCtrl.Plot.Series[0]
	if !reflect.DeepEqual(gotSeries.X, []float64{0, 1, 2}) ||
		!reflect.DeepEqual(gotSeries.Y, []float64{1, 4.2e-3, 8.5e-9}) {
		t.Errorf("residual series = %+v", gotSeries)
	}

	logCtrl := win.Controls[2]
	if logCtrl.Kind != types.PanelLogView || len(logCtrl.LogLines) != 4 {
		t.Fatalf("log control = %+v", logCtrl)
	}
	if logCtrl.LogLines[2].Severity != types.SeverityWarning ||
		logCtrl.LogLines[3].Severity != types.SeverityError {
		t.Errorf("log severities = %+v", logCtrl.LogLines)
	}
}

func TestShowMonitorCommandAndPhaseProgress(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(ShowMonitorCommandID))
	waitFor(t, func() bool { return h.saw(wire.MethodDockableWindowsSet) })
	if phaseProgress("idle") != 0 || phaseProgress("meshing…") != 0.2 ||
		phaseProgress("post-processing…") != 0.85 || phaseProgress("done: ok") != 1 {
		t.Error("unexpected phaseProgress mapping")
	}
}
