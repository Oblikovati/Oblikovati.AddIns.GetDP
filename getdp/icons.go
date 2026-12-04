// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"embed"
	"strings"
)

// iconFS bundles the GetDP add-in's Pure SVG 1.1 Dual-Theme ribbon, browser-tree, and
// dockable-window master icons under icons/.
//
//go:embed icons/*.svg
var iconFS embed.FS

// iconFiles maps semantic icon keys onto their embedded Pure SVG 1.1 Dual-Theme master
// filenames under icons/. Direct master filenames (with or without .svg) also resolve.
var iconFiles = map[string]string{
	"newstudy":          "cmd-getdp-newstudy-32.svg",
	"regions":           "cmd-getdp-regions-32.svg",
	"boundarycondition": "cmd-getdp-bc-32.svg",
	"bc":                "cmd-getdp-bc-32.svg",
	"meshgen":           "cmd-getdp-mesh-32.svg",
	"mesh":              "cmd-getdp-mesh-32.svg",
	"solve":             "cmd-getdp-solve-32.svg",
	"demos":             "cmd-getdp-demos-32.svg",
	"elekin":            "cmd-getdp-elekin-16.svg",
	"thermal":           "cmd-getdp-thermal-16.svg",
	"thermaltransient":  "cmd-getdp-thermal-16.svg",
	"materials":         "cmd-getdp-materials-16.svg",
	"airregion":         "cmd-getdp-airbox-16.svg",
	"airbox":            "cmd-getdp-airbox-16.svg",
	"stop":              "cmd-getdp-stop-16.svg",
	"settings":          "cmd-getdp-settings-16.svg",
	"studysettings":     "cmd-getdp-settings-16.svg",
	"meshsettings":      "cmd-getdp-settings-16.svg",
	"solversettings":    "cmd-getdp-settings-16.svg",
	"tree":              "cmd-getdp-tree-16.svg",
	"duplicate":         "cmd-getdp-tree-16.svg",
	"setactive":         "cmd-getdp-tree-16.svg",
	"monitor":           "cmd-getdp-monitor-16.svg",
	"finish":            "cmd-finish-getdp-32.svg",
}

// iconSVG returns the inline Pure SVG 1.1 Dual-Theme markup for key, or "" when key is
// empty or unknown. Callers may pass either a semantic key ("solve") or a master stem
// ("cmd-getdp-solve-32" / "cmd-getdp-solve-32.svg").
func iconSVG(key string) string {
	if key == "" {
		return ""
	}
	file := resolveIconFile(key)
	b, err := iconFS.ReadFile("icons/" + file)
	if err != nil {
		return ""
	}
	return string(b)
}

// resolveIconFile maps a semantic alias or direct stem onto its icons/*.svg filename.
func resolveIconFile(key string) string {
	if mapped, ok := iconFiles[key]; ok {
		return mapped
	}
	if strings.HasSuffix(key, ".svg") {
		return key
	}
	return key + ".svg"
}
