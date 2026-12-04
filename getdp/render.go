// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

// resultClientID is the client-graphics group the scalar field flood plot is pushed under.
const resultClientID = "getdp.result"

// resultLegendID is the 2D HUD ViewportLegend colorbar paired with resultClientID.
const resultLegendID = "com.oblikovati.getdp.legend"

// colormapForPhysics selects the calibrated host perceptual colormap for a study's physics:
// obk.plasma for thermal fields, obk.coolwarm for electric potential, and obk.viridis for
// magnetic flux density and general magnitude fields.
func colormapForPhysics(physics femmodel.PhysicsKind) string {
	switch physics {
	case femmodel.PhysicsThermalSteady, femmodel.PhysicsThermalTransient:
		return types.ColormapPlasma
	case femmodel.PhysicsElectrokinetics, femmodel.PhysicsElectrostatics:
		return types.ColormapCoolWarm
	default:
		return types.ColormapViridis
	}
}

// fieldLegendSpec builds the 2D screen-space ViewportLegendSpec anchored in the lower-right HUD.
func fieldLegendSpec(field FieldOutput, mapperName string, lo, hi float64) wire.ViewportLegendSpec {
	maxSpan := hi
	if maxSpan <= lo {
		maxSpan = lo + 1
	}
	peak, minVal, vis := hi, lo, true
	return wire.ViewportLegendSpec{
		ID:         resultLegendID,
		ClientID:   resultClientID,
		Title:      field.Label,
		Unit:       field.Unit,
		MapperName: mapperName,
		Min:        lo,
		Max:        maxSpan,
		TickCount:  5,
		ShowPeak:   true,
		PeakValue:  &peak,
		MinValue:   &minVal,
		Placement:  types.LegendLowerRight,
		Visible:    &vis,
	}
}

// renderScalarField paints a nodal scalar field over the mesh surface using the host's
// built-in perceptual colormap and pairs it with a 2D lower-right ViewportLegend HUD card.
func (e *Engine) renderScalarField(physics femmodel.PhysicsKind, field FieldOutput, mesh *TetMesh, values map[int]float64, lo, hi float64, hideOuter bool) error {
	coords, indices, scalars := surfaceRenderData(mesh, values, hideOuter)
	mapperName := colormapForPhysics(physics)
	if _, err := e.api.Graphics().AddNamedFloodPlot(resultClientID, coords, indices, scalars, mapperName, 1.0); err != nil {
		return err
	}
	_, err := e.api.Graphics().SetLegend(fieldLegendSpec(field, mapperName, lo, hi))
	return err
}

// surfaceRenderData flattens the mesh surface into (coords, triangle-indices, per-vertex scalar)
// arrays, hiding outer air/shell boundaries when hideOuter is true so the part surface shows through.
func surfaceRenderData(mesh *TetMesh, field map[int]float64, hideOuter bool) ([]float64, []int, []float64) {
	index := mesh.nodeByID()
	slot := make(map[int]int)
	var coords, scalars []float64
	var indices []int
	for _, bf := range mesh.Surface {
		if hideOuter && (bf.Physical == outerBoundaryTag || bf.Physical == shellInnerTag) {
			continue
		}
		for _, nid := range bf.Corners {
			if _, ok := slot[nid]; !ok {
				slot[nid] = len(coords) / 3
				n := index[nid]
				coords = append(coords, n.X, n.Y, n.Z)
				scalars = append(scalars, field[nid])
			}
			indices = append(indices, slot[nid])
		}
	}
	return coords, indices, scalars
}
