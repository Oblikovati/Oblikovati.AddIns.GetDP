// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/getdp/getdp/femmodel"
)

const fakeBoxMSH = `$MeshFormat
2.2 0 8
$EndMeshFormat
$Nodes
8
1 0 0 0
2 20 0 0
3 20 1 0
4 0 1 0
5 0 0 1
6 20 0 1
7 20 1 1
8 0 1 1
$EndNodes
$Elements
9
1 2 2 1 1 1 4 8
2 2 2 1 1 1 8 5
3 2 2 2 2 2 3 7
4 2 2 2 2 2 7 6
5 4 2 1 100 1 2 3 6
6 4 2 1 100 1 3 4 8
7 4 2 1 100 1 6 3 8
8 4 2 1 100 1 5 6 8
9 4 2 1 100 3 6 7 8
$EndElements
`

const fakeAirMSH = `$MeshFormat
2.2 0 8
$EndMeshFormat
$Nodes
8
1 0 0 0
2 20 0 0
3 20 1 0
4 0 1 0
5 0 0 1
6 20 0 1
7 20 1 1
8 0 1 1
$EndNodes
$Elements
9
1 2 2 3 1 1 4 8
2 2 2 3 1 1 8 5
3 2 2 4 2 2 3 7
4 2 2 4 2 2 7 6
5 4 2 1 1 1 2 3 6
6 4 2 1 1 1 3 4 8
7 4 2 1 2 1 6 3 8
8 4 2 1 2 1 5 6 8
9 4 2 1 2 3 6 7 8
$EndElements
`

func TestMain(m *testing.M) {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(os.Args[0])), ".exe")
	if base == "gmsh" {
		runFakeGmshHelper()
		os.Exit(0)
	}
	if base == "getdp" {
		runFakeGetDPHelper()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runFakeGmshHelper() {
	outPath := ""
	for i := 1; i+1 < len(os.Args); i++ {
		if os.Args[i] == "-o" {
			outPath = os.Args[i+1]
		}
	}
	if outPath != "" {
		_ = os.WriteFile(outPath, []byte(os.Getenv("OBK_FAKE_GMSH_MSH")), 0o600)
	}
}

func runFakeGetDPHelper() {
	posData := "View \"v\" {\nSS(0,0,0, 0.2,0,0, 0.2,0.01,0, 0,0.01,0){1,0,0,1};\nSS(0,0,0.01, 0.2,0,0.01, 0.2,0.01,0.01, 0,0.01,0.01){1,0,0,1};\n};\n"
	if ff := os.Getenv("OBK_FAKE_GETDP_FIELD"); ff != "" {
		_ = os.WriteFile(ff, []byte(posData), 0o600)
	}
	if tf := os.Getenv("OBK_FAKE_GETDP_TABLE"); tf != "" {
		_ = os.WriteFile(tf, []byte("0 29800\n"), 0o600)
	}
	fmt.Println("Info    : 0  1.000000e+00")
	fmt.Println("Info    : 1  2.500000e-09")
}

// installFakeSolverScripts stages cross-platform gmsh and getdp test-binary shims
// into t.TempDir() so pure-Go tests run identically on Linux, macOS, and Windows.
func installFakeSolverScripts(t *testing.T, mshText, fieldFile, tableFile string) {
	t.Helper()
	exePath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	rawExe, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatal(err)
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	binDir := t.TempDir()
	gmshPath := filepath.Join(binDir, "gmsh"+ext)
	getdpPath := filepath.Join(binDir, "getdp"+ext)
	if err := os.WriteFile(gmshPath, rawExe, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(getdpPath, rawExe, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OBK_FAKE_GMSH_MSH", mshText)
	t.Setenv("OBK_FAKE_GETDP_FIELD", fieldFile)
	t.Setenv("OBK_FAKE_GETDP_TABLE", tableFile)
	t.Setenv("OBK_GMSH_BIN", gmshPath)
	t.Setenv("OBK_GETDP_BIN", getdpPath)
}

func TestElectrokineticsAndThermalDeckBuildersPureGo(t *testing.T) {
	regions := newRegionTable([]string{"Busbar"})
	volTag, err := regions.VolumeTag(0)
	if err != nil {
		t.Fatal(err)
	}
	ekModel := &SolveModel{
		BoundPotentials: []BoundPotential{
			{Kind: KindVoltage, RegionTag: 2, Name: "V+", Value: 12},
			{Kind: KindVoltage, RegionTag: 3, Name: "GND", Value: 0},
		},
		BoundFluxes: []BoundFlux{
			{Kind: KindCurrent, RegionTag: 4, Name: "Iin", Value: 50},
		},
	}
	regions.Surfaces = []SurfaceRegion{
		{Tag: 2, Name: "V+", AreaModelUnits: 1},
		{Tag: 3, Name: "GND", AreaModelUnits: 1},
		{Tag: 4, Name: "Iin", AreaModelUnits: 1},
	}
	ekDeck, ekOuts, err := ElectrokineticsWriter{}.BuildDeck(DeckInput{
		Regions: regions, Model: ekModel, Materials: map[int]Material{volTag: {Sigma: 5.96e7}}, Order: 2,
	})
	if err != nil {
		t.Fatalf("ElectrokineticsWriter.BuildDeck: %v", err)
	}
	if !strings.Contains(ekDeck.Render(), "EleKin") || len(ekOuts.Fields) == 0 {
		t.Errorf("unexpected electrokinetics deck/outputs: %+v", ekOuts)
	}

	thModel := &SolveModel{
		BoundPotentials: []BoundPotential{{Kind: KindTemperature, RegionTag: 2, Name: "Hot", Value: 380}},
		BoundFluxes: []BoundFlux{
			{Kind: KindHeatFlux, RegionTag: 3, Name: "Flux", Value: 25},
			{Kind: KindConvection, RegionTag: 4, Name: "Film", H: 40, TInf: 295},
		},
	}
	thDeck, thOuts, err := (ThermalWriter{Transient: true}).BuildDeck(DeckInput{
		Regions:   regions,
		Model:     thModel,
		Materials: map[int]Material{volTag: {K: 205, Rho: 2700, Cp: 900}},
		Order:     1,
		Transient: &TransientSpec{TMax: 20, DT: 1, Theta: 1, Initial: 295},
	})
	if err != nil {
		t.Fatalf("ThermalWriter.BuildDeck: %v", err)
	}
	if !strings.Contains(thDeck.Render(), "TimeLoopTheta") || len(thOuts.Fields) == 0 {
		t.Errorf("unexpected transient thermal deck/outputs: %+v", thOuts)
	}
	if ElectrostaticsWriter.Physics(ElectrostaticsWriter{}) != PhysicsElectrostatics ||
		MagnetostaticsWriter.Physics(MagnetostaticsWriter{}) != PhysicsMagnetostatics {
		t.Error("unexpected writer Physics() identifiers")
	}
}

func TestRunStudyAndGenerateMeshWithFakeSolvers(t *testing.T) {
	installFakeSolverScripts(t, fakeBoxMSH, "v.pos", "current_Sur2.txt")
	b := newBoxHost()
	e := NewEngine(b)
	e.withAnalysis(func(a *femmodel.Analysis) {
		s := a.Active()
		mustAddBC(t, s, femmodel.ConstraintObject{Kind: femmodel.KindVoltage, Name: "V+", Faces: []string{inletFaceKey}, Value: 1})
		mustAddBC(t, s, femmodel.ConstraintObject{Kind: femmodel.KindVoltage, Name: "GND", Faces: []string{outletFaceKey}, Value: 0})
		s.Mesh.SecondOrder = true
	})

	e.Notify(commandStartedEvent(GenerateMeshCommandID))
	waitFor(t, func() bool { return b.saw(wire.MethodStatusSetText) })

	res, err := e.RunStudyOnHost(context.Background())
	if err != nil {
		t.Fatalf("RunStudyOnHost with fake solvers: %v", err)
	}
	if res.Elements != 5 || res.FieldMin != 0 || res.FieldMax != 1 {
		t.Errorf("StudyResult = %+v", res)
	}
	if !b.saw(wire.MethodClientGraphicsSet) || !b.saw(wire.MethodClientGraphicsSetLegend) {
		t.Error("expected flood plot and 2D legend calls")
	}

	// Also exercise MeshWithAir on an electrostatics study.
	installFakeSolverScripts(t, fakeAirMSH, "v.pos", "capacitance.txt")
	es := NewEngine(newBoxHost())
	es.withAnalysis(func(a *femmodel.Analysis) {
		s := a.AddStudy(femmodel.PhysicsElectrostatics)
		mustAddBC(t, s, femmodel.ConstraintObject{Kind: femmodel.KindVoltage, Name: "V+", Faces: []string{inletFaceKey}, Value: 5})
	})
	if _, err := es.RunStudyOnHost(context.Background()); err != nil {
		t.Fatalf("Electrostatics RunStudyOnHost with fake air mesh: %v", err)
	}
}

func TestDemoCommandsAndSetActiveStudyRoundTrip(t *testing.T) {
	h := newDemoHost()
	e := NewEngine(h)
	if _, err := e.RunDemo("GetDP.Demo.Unknown"); err == nil {
		t.Error("expected error for unknown demo id")
	}
	e.Notify(commandStartedEvent(DemoBusbarCommandID))
	waitFor(t, func() bool { return countStudies(e) == 2 })

	var firstID string
	e.withAnalysis(func(a *femmodel.Analysis) { firstID = a.Studies()[0].ID() })
	e.Notify(browserEvent("study:"+firstID, "select", ""))
	e.Notify(commandStartedEvent(SetActiveStudyCommandID))
	waitFor(t, func() bool { return activeID(e) == firstID })

	// Check browser badges across remaining constraint kinds.
	for _, kind := range []femmodel.ConstraintKind{
		femmodel.KindCurrent, femmodel.KindTemperature, femmodel.KindHeatFlux, femmodel.KindConvection,
	} {
		n := constraintChildNode(femmodel.ConstraintObject{Kind: kind, Name: "BC", Faces: []string{"f1"}, Value: 10, H: 25})
		if n.Status != types.BrowserStatusValid || n.BadgeText == "" {
			t.Errorf("constraintChildNode(%s) = %+v", kind, n)
		}
	}
}
