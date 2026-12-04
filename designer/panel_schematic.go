// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/part-designer/designer/catalog"
)

// schematicHeightPx is the logical pixel height of the 2D Parametric Callout canvas.
const schematicHeightPx = 168

// dimCallout positions one dimension callout line and label inside a 280x156 schematic SVG.
type dimCallout struct {
	col            catalog.Column
	x1, y1, x2, y2 float64
	tx, ty         float64
	anchor         string
}

// BuildFamilySchematic constructs a Pure SVG 1.1 Dual-Theme PanelCanvas2DSpec illustrating
// the key parametric dimensions (e.g. d, dk, k, s, l) and interactive callout hotspots for
// the selected standard part family and member.
//
//	canvas := designer.BuildFamilySchematic(fam, member)
func BuildFamilySchematic(fam *catalog.Family, member catalog.Member) *wire.PanelCanvas2DSpec {
	if fam == nil {
		return emptySchematicSpec()
	}
	geomSVG, callouts := layoutSchematic(fam)
	calloutSVG, hotspots := renderCallouts(fam, member, callouts)
	title := schematicTitle(fam, member)
	return &wire.PanelCanvas2DSpec{
		Kind:       types.Canvas2DSchematicSVG,
		Title:      title,
		SVG:        wrapSchematicSVG(title, fam.Standard, geomSVG+calloutSVG),
		Hotspots:   hotspots,
		HeightPx:   schematicHeightPx,
		LockAspect: true,
	}
}

// emptySchematicSpec returns a valid Pure SVG 1.1 placeholder when no family is selected.
func emptySchematicSpec() *wire.PanelCanvas2DSpec {
	body := `<text x="140" y="82" text-anchor="middle" font-family="sans-serif" font-size="11" class="f-icon-body-front" fill="#9EA6B8">Select a part family to inspect dimensions</text>`
	return &wire.PanelCanvas2DSpec{
		Kind:       types.Canvas2DSchematicSVG,
		Title:      "No Family Selected",
		SVG:        wrapSchematicSVG("No Family Selected", "Standard Parts", body),
		HeightPx:   schematicHeightPx,
		LockAspect: true,
	}
}

// schematicTitle formats the caption shown above the 2D Parametric Callout diagram.
func schematicTitle(fam *catalog.Family, member catalog.Member) string {
	lbl := familyLabel(fam)
	if sz := sizeLabel(fam, member); sz != "" {
		return lbl + " (" + sz + ")"
	}
	return lbl
}

// wrapSchematicSVG wraps geometry and callouts in a Pure SVG 1.1 root element with title/desc.
func wrapSchematicSVG(title, standard, inner string) string {
	escTitle := html.EscapeString(title)
	escDesc := html.EscapeString("Parametric 2D dimension callout for " + standard)
	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 280 156" width="280" height="156" role="img" aria-label="%s">`+
			`<title>%s</title><desc>%s</desc>`+
			`<rect x="2" y="2" width="276" height="152" rx="6" class="f-icon-cutout s-icon-body-stroke" fill="#121317" stroke="#181B22" stroke-width="1"/>`+
			`%s</svg>`,
		escTitle, escTitle, escDesc, inner,
	)
}

// layoutSchematic selects the orthographic geometry template and callout anchors for fam.
func layoutSchematic(fam *catalog.Family) (string, []dimCallout) {
	switch fam.Generator {
	case "hex_bolt", "socket_screw", "clevis_pin":
		return headedGeometrySVG(), headedCallouts(fam)
	case "hex_nut", "washer", "circlip", "ball_bearing", "roller_bearing",
		"angular_contact", "tapered_roller", "thrust_bearing", "thrust_self_aligning", "plain_bush":
		return ringGeometrySVG(), ringCallouts(fam)
	case "i_beam", "channel", "channel_taper", "tee", "angle", "hollow_rect", "hollow_round", "flat_bar":
		return profileGeometrySVG(), profileCallouts(fam)
	default:
		return shaftGeometrySVG(), shaftCallouts(fam)
	}
}

// headedGeometrySVG renders a Pure SVG 1.1 side view + hex/socket medallion for bolts/screws/pins.
func headedGeometrySVG() string {
	return `<g id="part-geometry">` +
		`<polygon points="34,54 48,62 48,78 34,86 20,78 20,62" class="f-icon-mod-front s-icon-mod-stroke" fill="#8172FA" stroke="#1D1840" stroke-width="1.2" stroke-linejoin="round"/>` +
		`<polygon points="34,62 41,66 41,74 34,78 27,74 27,66" class="f-icon-void-side s-icon-body-stroke" fill="#3A404F" stroke="#181B22" stroke-width="1.0" stroke-linejoin="round"/>` +
		`<rect x="78" y="42" width="32" height="56" rx="2" class="f-icon-mod-front s-icon-mod-stroke" fill="#8172FA" stroke="#1D1840" stroke-width="1.3"/>` +
		`<rect x="110" y="54" width="112" height="32" rx="1.5" class="f-icon-body-front s-icon-body-stroke" fill="#9EA6B8" stroke="#181B22" stroke-width="1.3"/>` +
		`<path d="M150,54 V86 M164,54 V86 M178,54 V86 M192,54 V86 M206,54 V86" class="s-icon-body-stroke" stroke="#181B22" stroke-width="1.0"/>` +
		`<line x1="70" y1="70" x2="230" y2="70" stroke="#677084" stroke-width="0.9" stroke-dasharray="5,3"/>` +
		`</g>`
}

// headedCallouts maps d, dk, k, s, l columns onto the headed-fastener schematic coordinates.
func headedCallouts(fam *catalog.Family) []dimCallout {
	used := map[string]bool{}
	var out []dimCallout
	addCallout(&out, fam, used, []string{"dk", "A", "s", "F"}, 66, 42, 66, 98, 63, 36, "end")
	addCallout(&out, fam, used, []string{"s", "J"}, 27, 66, 41, 66, 34, 102, "middle")
	addCallout(&out, fam, used, []string{"k", "H"}, 78, 28, 110, 28, 94, 22, "middle")
	addCallout(&out, fam, used, []string{"d", "D"}, 236, 54, 236, 86, 242, 73, "start")
	addCallout(&out, fam, used, []string{"l"}, 110, 122, 222, 122, 166, 138, "middle")
	return out
}

// ringGeometrySVG renders an axial ring/bearing/nut cross-section in Pure SVG 1.1.
func ringGeometrySVG() string {
	return `<g id="part-geometry">` +
		`<circle cx="54" cy="74" r="34" class="f-icon-body-front s-icon-body-stroke" fill="#9EA6B8" stroke="#181B22" stroke-width="1.3"/>` +
		`<circle cx="54" cy="74" r="16" class="f-icon-void-side s-icon-body-stroke" fill="#3A404F" stroke="#181B22" stroke-width="1.2"/>` +
		`<rect x="132" y="40" width="52" height="20" rx="1.5" class="f-icon-mod-front s-icon-mod-stroke" fill="#8172FA" stroke="#1D1840" stroke-width="1.2"/>` +
		`<rect x="132" y="88" width="52" height="20" rx="1.5" class="f-icon-mod-front s-icon-mod-stroke" fill="#8172FA" stroke="#1D1840" stroke-width="1.2"/>` +
		`<circle cx="158" cy="59" r="6" class="f-icon-body-top s-icon-body-stroke" fill="#D2D7E2" stroke="#181B22" stroke-width="1.0"/>` +
		`<circle cx="158" cy="89" r="6" class="f-icon-body-top s-icon-body-stroke" fill="#D2D7E2" stroke="#181B22" stroke-width="1.0"/>` +
		`<line x1="120" y1="74" x2="196" y2="74" stroke="#677084" stroke-width="0.9" stroke-dasharray="5,3"/>` +
		`</g>`
}

// ringCallouts maps bore (d/d1/di), outer diameter (D/d2/do/s), width (B/T/H/m/h), and angle (alpha).
func ringCallouts(fam *catalog.Family) []dimCallout {
	used := map[string]bool{}
	var out []dimCallout
	addCallout(&out, fam, used, []string{"d", "d1", "di", "D"}, 198, 60, 198, 88, 204, 77, "start")
	addCallout(&out, fam, used, []string{"D", "d2", "do", "s", "F"}, 118, 40, 118, 108, 114, 34, "end")
	addCallout(&out, fam, used, []string{"B", "T", "H", "m", "h", "s", "L"}, 132, 124, 184, 124, 158, 140, "middle")
	addCallout(&out, fam, used, []string{"alpha", "Z"}, 146, 26, 170, 26, 158, 20, "middle")
	return out
}

// profileGeometrySVG renders a flanged structural cross-section + length bar in Pure SVG 1.1.
func profileGeometrySVG() string {
	return `<g id="part-geometry">` +
		`<path d="M56,38 H116 V50 H92 V98 H116 V110 H56 V98 H80 V50 H56 Z" class="f-icon-surf-front s-icon-surf-stroke" fill="#F59E0B" stroke="#2E1D05" stroke-width="1.3" stroke-linejoin="round"/>` +
		`<rect x="156" y="56" width="82" height="36" rx="2" class="f-icon-body-front s-icon-body-stroke" fill="#9EA6B8" stroke="#181B22" stroke-width="1.2"/>` +
		`<line x1="156" y1="64" x2="238" y2="64" class="s-icon-body-stroke" stroke="#181B22" stroke-width="0.9"/>` +
		`<line x1="156" y1="84" x2="238" y2="84" class="s-icon-body-stroke" stroke="#181B22" stroke-width="0.9"/>` +
		`</g>`
}

// profileCallouts maps height (h/d/a), flange width (b/bf), web/wall (tw/t), flange (tf/taper), and length (l).
func profileCallouts(fam *catalog.Family) []dimCallout {
	used := map[string]bool{}
	var out []dimCallout
	addCallout(&out, fam, used, []string{"h", "d", "a"}, 42, 38, 42, 110, 38, 32, "start")
	addCallout(&out, fam, used, []string{"b", "bf"}, 56, 24, 116, 24, 86, 18, "middle")
	addCallout(&out, fam, used, []string{"tw", "t", "a"}, 80, 74, 92, 74, 126, 77, "start")
	addCallout(&out, fam, used, []string{"tf", "taper", "r", "r1"}, 122, 38, 122, 50, 128, 47, "start")
	addCallout(&out, fam, used, []string{"l"}, 156, 122, 238, 122, 197, 138, "middle")
	return out
}

// shaftGeometrySVG renders a cylindrical/prismatic shaft, pin, stud, or key profile in Pure SVG 1.1.
func shaftGeometrySVG() string {
	return `<g id="part-geometry">` +
		`<rect x="64" y="54" width="152" height="36" rx="3" class="f-icon-body-front s-icon-body-stroke" fill="#9EA6B8" stroke="#181B22" stroke-width="1.3"/>` +
		`<path d="M64,58 H96 M64,86 H96 M184,58 H216 M184,86 H216" class="s-icon-mod-stroke" stroke="#1D1840" stroke-width="1.0"/>` +
		`<line x1="52" y1="72" x2="228" y2="72" stroke="#677084" stroke-width="0.9" stroke-dasharray="5,3"/>` +
		`</g>`
}

// shaftCallouts maps diameter/width (d/b), height/span (h/b1), secondary feature, and length (l).
func shaftCallouts(fam *catalog.Family) []dimCallout {
	used := map[string]bool{}
	var out []dimCallout
	addCallout(&out, fam, used, []string{"d", "b"}, 48, 54, 48, 90, 44, 48, "end")
	addCallout(&out, fam, used, []string{"h", "b1", "a"}, 64, 34, 112, 34, 88, 26, "middle")
	addCallout(&out, fam, used, []string{"h2", "b2", "c", "P"}, 168, 34, 216, 34, 192, 26, "middle")
	addCallout(&out, fam, used, []string{"l"}, 64, 118, 216, 118, 140, 134, "middle")
	return out
}

// addCallout appends a dimCallout for the first unused numeric column matching candidates.
func addCallout(dst *[]dimCallout, fam *catalog.Family, used map[string]bool, candidates []string, x1, y1, x2, y2, tx, ty float64, anchor string) {
	col, ok := findUnusedColumn(fam, used, candidates)
	if !ok {
		return
	}
	used[col.Param] = true
	*dst = append(*dst, dimCallout{col: col, x1: x1, y1: y1, x2: x2, y2: y2, tx: tx, ty: ty, anchor: anchor})
}

// findUnusedColumn returns the first numeric column on fam whose Name matches one of names.
func findUnusedColumn(fam *catalog.Family, used map[string]bool, names []string) (catalog.Column, bool) {
	for _, want := range names {
		for _, col := range fam.Columns {
			if col.Name == want && col.Type.Numeric() && col.Param != "" && !used[col.Param] {
				return col, true
			}
		}
	}
	return catalog.Column{}, false
}

// renderCallouts renders every dimCallout as an ID-tagged SVG group and matching CanvasCalloutHotspot.
func renderCallouts(fam *catalog.Family, member catalog.Member, callouts []dimCallout) (string, []wire.CanvasCalloutHotspot) {
	var sb strings.Builder
	hotspots := make([]wire.CanvasCalloutHotspot, 0, len(callouts))
	for _, c := range callouts {
		elemID := "callout-" + c.col.Param
		label := formatCalloutText(fam, member, c.col)
		sb.WriteString(calloutGroupSVG(elemID, label, c))
		hotspots = append(hotspots, wire.CanvasCalloutHotspot{
			ParameterID: paramControlID(c.col.Param),
			ElementID:   elemID,
		})
	}
	return sb.String(), hotspots
}

// formatCalloutText formats one callout label as "<symbol> = <value> <unit>" (or "<symbol>").
func formatCalloutText(fam *catalog.Family, member catalog.Member, col catalog.Column) string {
	val, ok := member.Values[col.Name]
	if !ok {
		return col.Name
	}
	num := strconv.FormatFloat(val, 'g', -1, 64)
	if u := columnUnit(fam, col); u != "" {
		return fmt.Sprintf("%s = %s %s", col.Name, num, u)
	}
	return fmt.Sprintf("%s = %s", col.Name, num)
}

// calloutGroupSVG formats one Pure SVG 1.1 dimension line, ticks, and text group.
func calloutGroupSVG(elemID, label string, c dimCallout) string {
	dx, dy := tickOffset(c.x1, c.y1, c.x2, c.y2)
	return fmt.Sprintf(
		`<g id="%s">`+
			`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" class="s-accent-selection-bright" stroke="#2DD4BF" stroke-width="1.2" stroke-linecap="round"/>`+
			`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" class="s-accent-selection-bright" stroke="#2DD4BF" stroke-width="1.2" stroke-linecap="round"/>`+
			`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" class="s-accent-selection-bright" stroke="#2DD4BF" stroke-width="1.2" stroke-linecap="round"/>`+
			`<text x="%.1f" y="%.1f" text-anchor="%s" font-family="sans-serif" font-size="9.5" class="f-accent-selection-bright" fill="#2DD4BF">%s</text>`+
			`</g>`,
		html.EscapeString(elemID),
		c.x1, c.y1, c.x2, c.y2,
		c.x1-dx, c.y1-dy, c.x1+dx, c.y1+dy,
		c.x2-dx, c.y2-dy, c.x2+dx, c.y2+dy,
		c.tx, c.ty, c.anchor, html.EscapeString(label),
	)
}

// tickOffset computes perpendicular 3px end-tick offsets for horizontal or vertical callouts.
func tickOffset(x1, y1, x2, y2 float64) (float64, float64) {
	if x1 == x2 {
		return 3, 0
	}
	if y1 == y2 {
		return 0, 3
	}
	return 2, 2
}
