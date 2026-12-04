// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// assertPureDualThemeSVG validates that raw is well-formed XML with a root <svg> matching
// wantViewBox and contains no forbidden CSS/script constructs.
func assertPureDualThemeSVG(t *testing.T, name, raw, wantViewBox string) {
	t.Helper()
	if strings.TrimSpace(raw) == "" {
		t.Fatalf("%s SVG is empty", name)
	}
	for _, forbidden := range []string{"<style", "var(", "rgba(", "<script", "<foreignObject", "<image"} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("%s SVG contains forbidden token %q", name, forbidden)
		}
	}
	dec := xml.NewDecoder(strings.NewReader(raw))
	seenRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s SVG failed XML parse: %v", name, err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok || seenRoot {
			continue
		}
		seenRoot = true
		if start.Name.Local != "svg" {
			t.Fatalf("%s root element = <%s>, want <svg>", name, start.Name.Local)
		}
		gotVB := attrVal(start.Attr, "viewBox")
		if wantViewBox != "" && gotVB != wantViewBox {
			t.Errorf("%s viewBox = %q, want %q", name, gotVB, wantViewBox)
		}
	}
	if !seenRoot {
		t.Fatalf("%s SVG had no root element", name)
	}
}

func attrVal(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func TestManifestMetadataAndRootIcon(t *testing.T) {
	rawManifest, err := os.ReadFile("../manifest.json")
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var m wire.AddInManifest
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	if m.ID != "com.oblikovati.part-designer" {
		t.Errorf("manifest ID = %q, want com.oblikovati.part-designer", m.ID)
	}
	if m.UITier != types.UITierInspector {
		t.Errorf("manifest UITier = %q, want %q", m.UITier, types.UITierInspector)
	}
	if m.APICompat != "0.168" {
		t.Errorf("manifest APICompat = %q, want 0.168", m.APICompat)
	}
	if m.IconSVG != "icon.svg" {
		t.Errorf("manifest IconSVG = %q, want icon.svg", m.IconSVG)
	}

	rawIcon, err := os.ReadFile("../icon.svg")
	if err != nil {
		t.Fatalf("read icon.svg: %v", err)
	}
	assertPureDualThemeSVG(t, "root icon.svg", string(rawIcon), "0 0 64 64")
}

func TestEmbeddedIconAssetsValidPureSVG(t *testing.T) {
	assertPureDualThemeSVG(t, "cmd-part-designer-32.svg", LauncherIconSVG(), "0 0 32 32")
	assertPureDualThemeSVG(t, "ctl-place-part-16.svg", PlaceActionIconSVG(), "0 0 16 16")
	assertPureDualThemeSVG(t, "tree-fasteners-16.svg", CategoryIconSVG("Fasteners"), "0 0 16 16")
	assertPureDualThemeSVG(t, "tree-bearings-16.svg", CategoryIconSVG("Bearings"), "0 0 16 16")
	assertPureDualThemeSVG(t, "tree-bearings-16.svg (shaft)", CategoryIconSVG("Shaft Parts"), "0 0 16 16")
	assertPureDualThemeSVG(t, "tree-profiles-16.svg", CategoryIconSVG("Structural"), "0 0 16 16")
	if got := CategoryIconSVG("Other"); got != LauncherIconSVG() {
		t.Error("CategoryIconSVG fallback did not return LauncherIconSVG")
	}
}

func TestStartupOnDemandLifecycleAndCloseTracking(t *testing.T) {
	host := newFakeHost()
	host.seedActivePart("ColdStartPart")
	e := NewEngine(host)
	if err := e.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if len(host.windows) != 0 {
		t.Fatalf("windows after Start() = %d, want 0", len(host.windows))
	}

	// Activating a document before the user opens Part Designer must NOT pop open the dock.
	e.bindActiveDocument()
	if len(host.windows) != 0 {
		t.Fatalf("windows after cold bindActiveDocument() = %d, want 0", len(host.windows))
	}

	// Legacy PartDesigner.Show command also opens the inspector cleanly.
	openEv, _ := json.Marshal(map[string]string{"type": wire.EventCommandStarted, "command": "PartDesigner.Show"})
	e.Notify(openEv)
	waitFor(t, func() bool { return host.called(wire.MethodDockableWindowsSet) }, "panel did not open on command")

	// While open, bindActiveDocument refreshes the inspector.
	host.mu.Lock()
	beforeOpenRefresh := len(host.windows)
	host.mu.Unlock()
	e.bindActiveDocument()
	host.mu.Lock()
	afterOpenRefresh := len(host.windows)
	host.mu.Unlock()
	if afterOpenRefresh != beforeOpenRefresh+1 {
		t.Errorf("windows after open bindActiveDocument = %d, want %d", afterOpenRefresh, beforeOpenRefresh+1)
	}

	// Closing the window marks panelOpen=false so subsequent document activations stay silent.
	closeEv, _ := json.Marshal(wire.DockableWindowChangedEvent{
		Type: wire.EventDockableWindowChanged, ID: PanelID, Visible: false,
	})
	e.Notify(closeEv)
	e.bindActiveDocument()
	host.mu.Lock()
	afterClosedBind := len(host.windows)
	host.mu.Unlock()
	if afterClosedBind != afterOpenRefresh {
		t.Errorf("closed inspector reopened on document activation: got %d sets, want %d", afterClosedBind, afterOpenRefresh)
	}
}

func TestSchematicGenerationAndHotspotsAcrossAllCatalogFamilies(t *testing.T) {
	empty := BuildFamilySchematic(nil, mustFamily(t, NewEngine(newFakeHost())).Members[0])
	assertPureDualThemeSVG(t, "empty schematic", empty.SVG, "0 0 280 156")

	e := NewEngine(newFakeHost())
	fams := e.Catalog().Families()
	if len(fams) == 0 {
		t.Fatal("catalogue has no families")
	}
	for _, fam := range fams {
		e.mu.Lock()
		e.applySelection(catalogControlID, fam.ID)
		sel := e.sel.clone()
		e.mu.Unlock()

		controls := e.browserControls(sel)
		canvasCtrl, ok := controlByID(controls, schematicControlID)
		if !ok || canvasCtrl.Canvas == nil {
			t.Fatalf("family %s missing schematic canvas", fam.ID)
		}
		cv := canvasCtrl.Canvas
		assertPureDualThemeSVG(t, fam.ID, cv.SVG, "0 0 280 156")
		if cv.Kind != types.Canvas2DSchematicSVG || !cv.LockAspect || cv.HeightPx <= 0 {
			t.Errorf("family %s canvas spec = %+v, want Canvas2DSchematicSVG with LockAspect", fam.ID, cv)
		}
		if len(cv.Hotspots) == 0 {
			t.Errorf("family %s produced zero callout hotspots", fam.ID)
		}
		for _, hs := range cv.Hotspots {
			if !strings.Contains(cv.SVG, `id="`+hs.ElementID+`"`) {
				t.Errorf("family %s hotspot element %q missing from SVG", fam.ID, hs.ElementID)
			}
			if _, ok := controlByID(controls, hs.ParameterID); !ok {
				t.Errorf("family %s hotspot parameter control %q missing from Accordion 3", fam.ID, hs.ParameterID)
			}
		}
	}

	// Socket head cap screw must dynamically illustrate all five d, dk, k, s, l callouts.
	sockFam, ok := e.Catalog().Family("iso4762-socket-screw")
	if !ok {
		for _, f := range fams {
			if f.Generator == "socket_screw" && f.Units == "mm" {
				sockFam = f
				break
			}
		}
	}
	if sockFam == nil {
		t.Fatal("no metric socket_screw family found")
	}
	sockCanvas := BuildFamilySchematic(sockFam, sockFam.Members[0])
	for _, sym := range []string{"d =", "dk =", "k =", "s =", "l ="} {
		if !strings.Contains(sockCanvas.SVG, sym) {
			t.Errorf("socket screw schematic missing %q callout in SVG: %s", sym, sockCanvas.SVG)
		}
	}
}

func TestParameterUnitsOverridesAndValidation(t *testing.T) {
	host := newFakeHost()
	e, _ := engineWith(t, host, "hex_bolt")
	e.sel = e.defaultSelection()

	// Metric family: length parameters carry Unit="mm".
	e.applySelection(catalogControlID, "iso4017-hex-bolt")
	e.applySelection(membersControlID, "d=8,l=40")
	controls := e.panelControls()
	lenCtrl, ok := controlByID(controls, "param.length")
	if !ok || lenCtrl.Unit != "mm" || lenCtrl.Value != "40" {
		t.Fatalf("iso4017 param.length = %+v, want Value=40 Unit=mm", lenCtrl)
	}

	// Angular column carries Unit="deg", count column carries Unit="".
	e.applySelection(catalogControlID, "upn-en10279")
	upnControls := e.panelControls()
	taperCtrl, ok := controlByID(upnControls, "param.flange_taper")
	if !ok || taperCtrl.Unit != "deg" {
		t.Fatalf("upn param.flange_taper = %+v, want Unit=deg", taperCtrl)
	}
	e.applySelection(catalogControlID, "iso15-deep-groove-ball-bearing")
	brgControls := e.panelControls()
	ballsCtrl, ok := controlByID(brgControls, "param.ball_count")
	if !ok || ballsCtrl.Unit != "" {
		t.Fatalf("bearing param.ball_count = %+v, want dimensionless Unit=\"\"", ballsCtrl)
	}
	// Fractional count triggers integer validation error.
	e.applySelection("param.ball_count", "7.5")
	badCount, _ := controlByID(e.panelControls(), "param.ball_count")
	if badCount.ValidationText == "" || badCount.CalloutSeverity != types.CalloutError {
		t.Errorf("fractional count validation = %+v, want CalloutError", badCount)
	}

	// Imperial family carries Unit="in".
	e.applySelection(catalogControlID, "ansi-b18-2-1-hex-bolt")
	inLen, ok := controlByID(e.panelControls(), "param.length")
	if !ok || inLen.Unit != "in" {
		t.Fatalf("ansi param.length = %+v, want Unit=in", inLen)
	}

	// Live numeric override updates schematic callout and drives placement; invalid input blocks placement.
	e.applySelection(catalogControlID, "iso4017-hex-bolt")
	e.applySelection(membersControlID, "d=8,l=40")

	badEv, _ := json.Marshal(wire.PanelValueChangedEvent{
		Type: wire.EventPanelValueChanged, WindowId: PanelID,
		ControlId: "param.length", Value: "-10",
	})
	e.Notify(badEv)
	waitFor(t, func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return len(host.windows) > 0 && host.windows[len(host.windows)-1].Footer.PrimaryDisabled
	}, "invalid parameter did not disable footer CTA")

	e.placeSelection()
	if !strings.Contains(host.status, "invalid parameter") {
		t.Errorf("status on invalid placement = %q, want invalid parameter refusal", host.status)
	}

	goodEv, _ := json.Marshal(wire.PanelValueChangedEvent{
		Type: wire.EventPanelValueChanged, WindowId: PanelID,
		ControlId: "param.length", Value: "55 mm",
	})
	e.Notify(goodEv)
	waitFor(t, func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		if len(host.windows) == 0 {
			return false
		}
		last := host.windows[len(host.windows)-1]
		cv, ok := controlByID(last.Controls, schematicControlID)
		return ok && !last.Footer.PrimaryDisabled && strings.Contains(cv.Canvas.SVG, "l = 55 mm")
	}, "valid override did not update schematic to l = 55 mm and re-enable footer")

	e.placeSelection()
	if !hasParam(host.added, "length", "55 mm") {
		t.Errorf("placed params = %+v, want overridden length=55 mm", host.added)
	}
}

func TestEmptyFilterAndNoCatalogWindowSpec(t *testing.T) {
	host := newFakeHost()
	e := NewEngine(host)
	e.applySelection(searchControlID, "zzzz-no-match-9999")
	if _, err := e.ShowPanel(); err != nil {
		t.Fatalf("ShowPanel error = %v", err)
	}
	win := host.windows[len(host.windows)-1]
	if _, ok := controlByID(win.Controls, "filter.empty"); !ok {
		t.Error("expected filter.empty callout when search matches zero families")
	}
	if !win.Footer.PrimaryDisabled {
		t.Error("expected Footer.PrimaryDisabled when no family matches")
	}

	e.placeSelection()
	if !strings.Contains(host.status, "choose a part and size first") {
		t.Errorf("status on empty selection = %q, want choose-first message", host.status)
	}
}
