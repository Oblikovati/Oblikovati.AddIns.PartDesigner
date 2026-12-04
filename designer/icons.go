// SPDX-License-Identifier: GPL-2.0-only

package designer

import _ "embed"

var (
	//go:embed icons/cmd-part-designer-32.svg
	cmdPartDesigner32SVG string

	//go:embed icons/ctl-place-part-16.svg
	ctlPlacePart16SVG string

	//go:embed icons/tree-fasteners-16.svg
	treeFasteners16SVG string

	//go:embed icons/tree-bearings-16.svg
	treeBearings16SVG string

	//go:embed icons/tree-profiles-16.svg
	treeProfiles16SVG string
)

// LauncherIconSVG returns the 32x32 Dual-Theme SVG glyph for the primary Part Designer
// ribbon launcher button.
//
//	svg := designer.LauncherIconSVG()
func LauncherIconSVG() string {
	return cmdPartDesigner32SVG
}

// PlaceActionIconSVG returns the 16x16 Dual-Theme SVG glyph for the secondary Place
// Standard Part panel action command.
//
//	svg := designer.PlaceActionIconSVG()
func PlaceActionIconSVG() string {
	return ctlPlacePart16SVG
}

// CategoryIconSVG returns the 16x16 Dual-Theme SVG glyph for a top-level catalogue
// category (Fasteners, Bearings, Shaft Parts, or Structural), falling back to the
// launcher icon when the category is empty or unrecognized.
//
//	svg := designer.CategoryIconSVG("Fasteners")
func CategoryIconSVG(category string) string {
	switch category {
	case "Fasteners":
		return treeFasteners16SVG
	case "Bearings", "Shaft Parts":
		return treeBearings16SVG
	case "Structural":
		return treeProfiles16SVG
	default:
		return cmdPartDesigner32SVG
	}
}
