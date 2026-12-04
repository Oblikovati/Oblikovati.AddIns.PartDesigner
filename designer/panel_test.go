// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"errors"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/part-designer/designer/catalog"
)

// controlByID recursively searches controls and nested container Children by control ID.
func controlByID(controls []wire.PanelControlSpec, id string) (wire.PanelControlSpec, bool) {
	for _, c := range controls {
		if c.ID == id {
			return c, true
		}
		if found, ok := controlByID(c.Children, id); ok {
			return found, true
		}
	}
	return wire.PanelControlSpec{}, false
}

// countKinds recursively tallies PanelControlKind counts across nested containers.
func countKinds(controls []wire.PanelControlSpec, counts map[types.PanelControlKind]int) {
	for _, c := range controls {
		counts[c.Kind]++
		countKinds(c.Children, counts)
	}
}

// TestPanelShowsBrowseSurface checks ShowPanel renders the three Tier 3 PanelAccordion
// sections (Filter & Family, 2D Parametric Callout, Standard Designations & Parameters)
// plus the pinned Place Standard Part footer.
func TestPanelShowsBrowseSurface(t *testing.T) {
	host := newFakeHost()
	e := NewEngine(host)
	if _, err := e.ShowPanel(); err != nil {
		t.Fatalf("ShowPanel error = %v", err)
	}
	win := host.windows[0]
	controls := win.Controls
	if len(controls) != 3 {
		t.Fatalf("top-level controls = %d, want 3 PanelAccordion sections", len(controls))
	}
	wantTitles := []string{"Filter & Family", "2D Parametric Callout", "Standard Designations & Parameters"}
	for i, want := range wantTitles {
		if controls[i].Kind != types.PanelAccordion || controls[i].Title != want {
			t.Errorf("accordion[%d] = {%v %q}, want PanelAccordion %q", i, controls[i].Kind, controls[i].Title, want)
		}
	}

	std, ok := controlByID(controls, standardControlID)
	if !ok || !contains(std.Options, "ISO") || !contains(std.Options, "DIN") {
		t.Errorf("standard options = %v, want All + ISO + DIN", std.Options)
	}
	tree, ok := controlByID(controls, catalogControlID)
	if !ok || len(tree.Nodes) == 0 || tree.Value == "" {
		t.Fatalf("catalog tree missing, empty, or unselected: ok=%v nodes=%d val=%q", ok, len(tree.Nodes), tree.Value)
	}
	canvas, ok := controlByID(controls, schematicControlID)
	if !ok || canvas.Canvas == nil || canvas.Canvas.Kind != types.Canvas2DSchematicSVG {
		t.Fatalf("schematic canvas missing or wrong kind: %+v", canvas)
	}
	table, ok := controlByID(controls, membersControlID)
	if !ok || len(table.TableRows) == 0 || table.Value == "" {
		t.Errorf("members table empty or unselected: rows=%d value=%q", len(table.TableRows), table.Value)
	}
	if win.Footer == nil || win.Footer.PrimaryCommandID != PlaceCommandID || win.Footer.PrimaryLabel != "Place Standard Part" {
		t.Errorf("footer = %+v, want Place Standard Part wired to %q", win.Footer, PlaceCommandID)
	}
}

// TestWasherTextSizeColumn checks a family keyed on a text "size" column renders its sizes as
// nominal designations (M6..M12) in the members table rather than numeric labels.
func TestWasherTextSizeColumn(t *testing.T) {
	e := NewEngine(newFakeHost())
	e.applySelection(catalogControlID, "din125-washer")
	if e.sel.familyID != "din125-washer" {
		t.Fatalf("selected family = %q, want din125-washer", e.sel.familyID)
	}
	fam := mustFamily(t, e)
	rows := tableRows(fam)
	if len(rows) == 0 || !strings.HasPrefix(rows[0].Cells[0], "M") {
		t.Errorf("first washer row = %+v, want an \"M…\" size designation", rows)
	}
	if !anyRowCellEquals(rows, "M6") || !anyRowCellEquals(rows, "M12") {
		t.Errorf("washer table rows = %+v, want both M6 and M12 rows", rows)
	}
}

// anyRowCellEquals reports whether any row has a cell equal to want.
func anyRowCellEquals(rows []wire.TableRow, want string) bool {
	for _, r := range rows {
		if contains(r.Cells, want) {
			return true
		}
	}
	return false
}

// familyIDs extracts family ids for readable assertions.
func familyIDs(fams []*catalog.Family) []string {
	out := make([]string, len(fams))
	for i, f := range fams {
		out[i] = f.ID
	}
	return out
}

// TestSelectionCascade checks standard filtering, family tree selection, and member table selection.
func TestSelectionCascade(t *testing.T) {
	e := NewEngine(newFakeHost())

	e.applySelection(standardControlID, "ISO")
	if e.sel.standard != "ISO" {
		t.Fatalf("standard = %q, want ISO", e.sel.standard)
	}
	if !contains(familyIDs(e.filteredFamilies(e.sel)), "iso4017-hex-bolt") {
		t.Errorf("ISO filtered families = %v, want to include the hex bolt", familyIDs(e.filteredFamilies(e.sel)))
	}

	e.applySelection(catalogControlID, "iso4017-hex-bolt")
	e.applySelection(membersControlID, "d=12,l=60")
	if e.sel.familyID != "iso4017-hex-bolt" || e.sel.memberKey != "d=12,l=60" {
		t.Errorf("selection = %q/%q, want iso4017-hex-bolt / d=12,l=60", e.sel.familyID, e.sel.memberKey)
	}

	e.applySelection(standardControlID, allOption)
	if got := len(e.filteredFamilies(e.sel)); got != e.catalog.Len() {
		t.Errorf("filtered families after clearing filter = %d, want all %d", got, e.catalog.Len())
	}
}

// TestSearchNarrowsAndSelects checks search filtering and automatic family selection.
func TestSearchNarrowsAndSelects(t *testing.T) {
	e := NewEngine(newFakeHost())

	e.applySelection(searchControlID, "6205")
	fams := e.filteredFamilies(e.sel)
	if len(fams) != 1 || fams[0].ID != "iso15-deep-groove-ball-bearing" {
		t.Fatalf("search 6205 filtered families = %v, want just the ISO 15 ball bearing", familyIDs(fams))
	}
	if e.sel.familyID != "iso15-deep-groove-ball-bearing" {
		t.Errorf("family after search = %q, want the ball bearing", e.sel.familyID)
	}
	if !anyRowCellEquals(tableRows(mustFamily(t, e)), "6205") {
		t.Errorf("table rows after 6205 search = %+v, want a 6205 row", tableRows(mustFamily(t, e)))
	}

	e.applySelection(searchControlID, "")
	if got := len(e.filteredFamilies(e.sel)); got != e.catalog.Len() {
		t.Errorf("filtered families after clearing search = %d, want all %d", got, e.catalog.Len())
	}
}

// mustFamily returns the engine's currently-selected family or fails.
func mustFamily(t *testing.T, e *Engine) *catalog.Family {
	t.Helper()
	fam, ok := e.family(e.sel.familyID)
	if !ok {
		t.Fatalf("no family selected (%q)", e.sel.familyID)
	}
	return fam
}

// TestSelectFamilyAndCategory covers picking a family by ID and filtering by category.
func TestSelectFamilyAndCategory(t *testing.T) {
	e := NewEngine(newFakeHost())

	e.applySelection(categoryControlID, "Fasteners")
	if e.sel.category != "Fasteners" || len(e.filteredFamilies(e.sel)) != 17 {
		t.Fatalf("category=Fasteners: cat=%q families=%v", e.sel.category, familyIDs(e.filteredFamilies(e.sel)))
	}

	e.applySelection(catalogControlID, "iso4017-hex-bolt")
	if e.sel.familyID != "iso4017-hex-bolt" {
		t.Errorf("family after tree select = %q, want iso4017-hex-bolt", e.sel.familyID)
	}
	if e.sel.memberKey != "d=1.6,l=8" {
		t.Errorf("member after family switch = %q, want the first size d=1.6,l=8", e.sel.memberKey)
	}

	e.applySelection(categoryControlID, "Nonexistent")
	if e.sel.familyID != "" {
		t.Errorf("family under empty category = %q, want none", e.sel.familyID)
	}
}

// TestPlaceSelection places the current selection through the same path the footer button uses.
func TestPlaceSelection(t *testing.T) {
	host := newFakeHost()
	e, _ := engineWith(t, host, "hex_bolt")
	e.applySelection(catalogControlID, "iso4017-hex-bolt")

	e.placeSelection()

	if len(host.docs) != 1 || host.docs[0].Type != "part" {
		t.Fatalf("docs = %+v, want one placed part", host.docs)
	}
	if got := host.attrs[attrKey(host.docs[0].ID, attrSet, familyAttr)]; got != "iso4017-hex-bolt" {
		t.Errorf("stamped family = %q, want iso4017-hex-bolt", got)
	}
	if !strings.HasPrefix(host.status, "Part Designer: placed") {
		t.Errorf("status = %q, want a placed-confirmation", host.status)
	}
}

// TestPlaceSelectionReportsGeneratorGap surfaces a missing generator on the status bar.
func TestPlaceSelectionReportsGeneratorGap(t *testing.T) {
	host := newFakeHost()
	e, _ := engineWith(t, host, "hex_bolt")
	e.applySelection(catalogControlID, "din934-hex-nut")
	e.placeSelection()
	if !strings.Contains(host.status, "not registered") {
		t.Errorf("status = %q, want a generator-not-registered message", host.status)
	}
}

// TestCatalogErrorControls renders a visible error callout when the catalogue is unavailable.
func TestCatalogErrorControls(t *testing.T) {
	controls := catalogErrorControls(nil)
	if _, ok := controlByID(controls, "err"); !ok {
		t.Error("catalogErrorControls(nil) has no error control")
	}
	withErr := catalogErrorControls(errors.New("corrupt json"))
	errCtrl, ok := controlByID(withErr, "err")
	if !ok || !strings.Contains(errCtrl.Text, "corrupt json") {
		t.Errorf("catalogErrorControls(err) = %+v, want error message included", errCtrl)
	}
}

// contains reports whether xs includes s.
func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// TestBrowserControlsHasAccordionsCanvasTreeAndTable verifies the nested inspector vocabulary.
func TestBrowserControlsHasAccordionsCanvasTreeAndTable(t *testing.T) {
	e, _ := engineWith(t, newFakeHost())
	controls := e.browserControls(e.defaultSelection())
	kinds := map[types.PanelControlKind]int{}
	countKinds(controls, kinds)
	if kinds[types.PanelAccordion] != 3 {
		t.Fatalf("accordions = %d, want 3", kinds[types.PanelAccordion])
	}
	if kinds[types.PanelTree] != 1 || kinds[types.PanelTable] != 1 || kinds[types.PanelCanvas2D] != 1 {
		t.Fatalf("want 1 tree, 1 table, 1 canvas2d; got tree=%d table=%d canvas=%d",
			kinds[types.PanelTree], kinds[types.PanelTable], kinds[types.PanelCanvas2D])
	}
	if kinds[types.PanelDropdown] < 2 || kinds[types.PanelValueEditor] < 1 {
		t.Fatalf("want >=2 dropdowns and >=1 numeric valueEditor, got dropdown=%d valueEditor=%d",
			kinds[types.PanelDropdown], kinds[types.PanelValueEditor])
	}
}
