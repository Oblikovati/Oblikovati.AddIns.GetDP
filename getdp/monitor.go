// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"strconv"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// MonitorWindowID is the bottom-docked Run Monitor window displaying progress,
// streaming solver log lines, and log-scale residual convergence.
const MonitorWindowID = "com.oblikovati.getdp.monitor"

type residualSeries struct {
	x []float64
	y []float64
}

// initMonitor pre-registers the Run Monitor in the Bottom Dock with StartupWithEnvironment
// so entering GetDP's Parallel Environment mounts it cleanly without cold-startup clutter.
func (e *Engine) initMonitor() {
	e.pushMonitor("idle", nil, false)
}

// showMonitor updates and shows the Run Monitor with the current phase, log lines, and residual plot.
func (e *Engine) showMonitor(phase string, logTail []string) {
	e.pushMonitor(phase, logTail, true)
}

// pushMonitor builds and sends the Run Monitor DockableWindowSpec to the host.
func (e *Engine) pushMonitor(phase string, logTail []string, visible bool) {
	series := e.snapshotResiduals()
	controls := []wire.PanelControlSpec{
		monitorProgressControl(phase),
		monitorConvergenceControl(series),
		monitorLogControl(phase, logTail),
	}
	_, _ = e.api.DockableWindows().Set(wire.DockableWindowSpec{
		ID:               MonitorWindowID,
		Title:            "GetDP Run Monitor",
		IconSVG:          iconSVG("cmd-getdp-monitor-16"),
		Dock:             types.DockBottom,
		Visible:          visible,
		HeaderCommandIDs: []string{StopSolveCommandID},
		Placement: &wire.DockPlacementSpec{
			Slot:            types.DockBottom,
			PreferredHeight: 180,
			Startup:         types.StartupWithEnvironment,
			EnvironmentID:   ParallelEnvironmentID,
		},
		Controls: controls,
	})
}

// monitorProgressControl builds the inline PanelProgressBar with Stop trigger.
func monitorProgressControl(phase string) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:      types.PanelProgressBar,
		ID:        "progress",
		Text:      "Status: " + phase,
		Progress:  phaseProgress(phase),
		CommandID: StopSolveCommandID,
	}
}

// phaseProgress maps a pipeline stage onto a [0,1] fraction (-1 for indeterminate active stages).
func phaseProgress(phase string) float64 {
	switch {
	case phase == "idle":
		return 0
	case strings.HasPrefix(phase, "done:") || strings.HasPrefix(phase, "GetDP mesh:"):
		return 1
	case strings.HasPrefix(phase, "post-processing"):
		return 0.85
	case strings.HasPrefix(phase, "solving"):
		return 0.5
	case strings.HasPrefix(phase, "meshing"):
		return 0.2
	default:
		return -1
	}
}

// monitorConvergenceControl builds the 2D residual convergence PanelPlot on a log10 Y-axis.
func monitorConvergenceControl(series residualSeries) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelPlot,
		ID:   "convergence",
		Plot: &wire.PanelPlotSpec{
			Title: "Residual Convergence",
			XAxis: wire.PlotAxisSpec{Label: "Iteration", Scale: types.PlotScaleLinear},
			YAxis: wire.PlotAxisSpec{Label: "Relative Residual ||r||", Scale: types.PlotScaleLog10},
			Series: []wire.PlotSeriesSpec{{
				ID:    "residual",
				Label: "||r|| / ||b||",
				Kind:  types.PlotSeriesLine,
				X:     series.x,
				Y:     series.y,
			}},
			ReferenceLines: []wire.PlotReferenceLine{{
				Axis: "y", Value: 1e-8, Label: "Target tol",
			}},
			HeightPx:    140,
			AllowExport: true,
		},
	}
}

// monitorLogControl builds the virtualized monospace PanelLogView console.
func monitorLogControl(phase string, logTail []string) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:        types.PanelLogView,
		ID:          "log",
		Text:        "Solver Output",
		LogLines:    buildMonitorLogLines(phase, logTail),
		MaxLogLines: 500,
	}
}

// buildMonitorLogLines converts raw solver output lines into severity-graded LogLineSpec entries.
func buildMonitorLogLines(phase string, logTail []string) []wire.LogLineSpec {
	lines := make([]wire.LogLineSpec, 0, len(logTail)+1)
	lines = append(lines, wire.LogLineSpec{Text: "Stage: " + phase, Severity: types.SeverityInfo})
	for _, raw := range logTail {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" {
			lines = append(lines, wire.LogLineSpec{Text: trimmed, Severity: logLineSeverity(trimmed)})
		}
	}
	return lines
}

func logLineSeverity(line string) types.MessageSeverity {
	if strings.HasPrefix(line, "Error") {
		return types.SeverityError
	}
	if strings.HasPrefix(line, "Warning") {
		return types.SeverityWarning
	}
	return types.SeverityInfo
}

// recordSolverLog extracts positive iterative residuals from a GetDP log for the convergence plot.
func (e *Engine) recordSolverLog(log string) {
	xs, ys := parseResidualHistory(log)
	e.mu.Lock()
	e.residuals = residualSeries{x: xs, y: ys}
	e.mu.Unlock()
}

func (e *Engine) snapshotResiduals() residualSeries {
	e.mu.Lock()
	defer e.mu.Unlock()
	return residualSeries{
		x: append([]float64(nil), e.residuals.x...),
		y: append([]float64(nil), e.residuals.y...),
	}
}

// parseResidualHistory extracts (iteration, residual) pairs from GetDP/SPARSKIT solver output.
func parseResidualHistory(log string) ([]float64, []float64) {
	var xs, ys []float64
	for _, line := range strings.Split(log, "\n") {
		if iter, res, ok := parseResidualLine(line); ok {
			xs = append(xs, iter)
			ys = append(ys, res)
		}
	}
	return xs, ys
}

// parseResidualLine parses SPARSKIT `Info : <iter> <res>` or `Residual = <res>` lines with res > 0.
func parseResidualLine(line string) (float64, float64, bool) {
	clean := strings.TrimPrefix(strings.TrimSpace(line), "Info")
	clean = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(clean), ":"))
	fields := strings.Fields(clean)
	if len(fields) == 2 {
		iter, errI := strconv.Atoi(fields[0])
		res, errR := strconv.ParseFloat(fields[1], 64)
		if errI == nil && errR == nil && iter >= 0 && res > 0 {
			return float64(iter), res, true
		}
	}
	return 0, 0, false
}
