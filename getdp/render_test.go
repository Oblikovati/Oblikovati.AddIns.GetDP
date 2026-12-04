// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/getdp/getdp/femmodel"
)

func twoFacetMesh() (*TetMesh, map[int]float64) {
	mesh := &TetMesh{
		Nodes: []Node{
			{ID: 1}, {ID: 2}, {ID: 3},
			{ID: 4}, {ID: 5}, {ID: 6},
		},
		Surface: []BoundaryFacet{
			{Corners: [3]int{1, 2, 3}, Physical: 4},
			{Corners: [3]int{4, 5, 6}, Physical: outerBoundaryTag},
		},
	}
	return mesh, map[int]float64{1: 1, 2: 0.5, 3: 0, 4: 0, 5: 0, 6: 0}
}

func TestSurfaceRenderDataHidesOuterBoxForAirStudies(t *testing.T) {
	mesh, field := twoFacetMesh()

	coords, indices, _ := surfaceRenderData(mesh, field, true)
	if len(indices) != 3 || len(coords) != 9 {
		t.Errorf("hideOuter render = %d indices / %d coords, want 3-node part facet", len(indices), len(coords))
	}

	allCoords, allIndices, _ := surfaceRenderData(mesh, field, false)
	if len(allIndices) != 6 || len(allCoords) != 18 {
		t.Errorf("confined render = %d indices / %d coords, want both facets", len(allIndices), len(allCoords))
	}
}

func TestSurfaceRenderDataHidesInnerSphereForShellStudies(t *testing.T) {
	mesh := &TetMesh{
		Nodes: []Node{
			{ID: 1}, {ID: 2}, {ID: 3},
			{ID: 4}, {ID: 5}, {ID: 6},
			{ID: 7}, {ID: 8}, {ID: 9},
		},
		Surface: []BoundaryFacet{
			{Corners: [3]int{1, 2, 3}, Physical: 4},
			{Corners: [3]int{4, 5, 6}, Physical: shellInnerTag},
			{Corners: [3]int{7, 8, 9}, Physical: outerBoundaryTag},
		},
	}
	field := map[int]float64{1: 1, 2: 0.5, 3: 0}
	coords, indices, _ := surfaceRenderData(mesh, field, true)
	if len(indices) != 3 || len(coords) != 9 {
		t.Errorf("shell render = %d indices / %d coords, want only 3-node part facet", len(indices), len(coords))
	}
}

func TestRenderScalarFieldUsesPerceptualColormapsAnd2DLegend(t *testing.T) {
	cases := []struct {
		physics femmodel.PhysicsKind
		label   string
		unit    string
		mapper  string
	}{
		{femmodel.PhysicsElectrokinetics, "electric potential", "V", types.ColormapCoolWarm},
		{femmodel.PhysicsThermalSteady, "temperature", "K", types.ColormapPlasma},
		{femmodel.PhysicsMagnetostatics, "magnetic flux density |B|", "T", types.ColormapViridis},
	}
	mesh, values := twoFacetMesh()
	for _, tc := range cases {
		h := &recordingHost{}
		e := NewEngine(h)
		out := FieldOutput{Label: tc.label, Unit: tc.unit}
		if err := e.renderScalarField(tc.physics, out, mesh, values, -5, 12.5, true); err != nil {
			t.Fatalf("renderScalarField(%s): %v", tc.physics, err)
		}
		if len(h.graphicsSets) != 1 || h.graphicsSets[0].Nodes[0].Primitives[0].MapperName != tc.mapper {
			t.Errorf("%s flood plot mapper = %+v, want %q", tc.physics, h.graphicsSets, tc.mapper)
		}
		if len(h.legends) != 1 {
			t.Fatalf("%s legends = %d, want 1", tc.physics, len(h.legends))
		}
		leg := h.legends[0]
		if leg.Placement != types.LegendLowerRight || !leg.ShowPeak || leg.MapperName != tc.mapper {
			t.Errorf("%s legend = %+v", tc.physics, leg)
		}
		if leg.PeakValue == nil || *leg.PeakValue != 12.5 || leg.Unit != tc.unit {
			t.Errorf("%s legend peak/unit = %+v", tc.physics, leg)
		}
	}

	// Uniform field (hi == lo) widens Max span while keeping exact PeakValue.
	leg := fieldLegendSpec(FieldOutput{Label: "T", Unit: "K"}, types.ColormapPlasma, 300, 300)
	if leg.Max <= leg.Min || leg.PeakValue == nil || *leg.PeakValue != 300 {
		t.Errorf("uniform field legend = %+v", leg)
	}
}
