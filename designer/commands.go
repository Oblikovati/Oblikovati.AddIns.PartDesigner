// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// OpenCommandID is the Tier 3 Inspector ribbon launcher command that opens the
// Part Designer Right Dock inspector on demand.
const OpenCommandID = "PartDesigner.Open"

// ShowCommandID aliases OpenCommandID so legacy callers referencing ShowCommandID
// invoke the same on-demand inspector launcher.
const ShowCommandID = OpenCommandID

// PlaceCommandID places the inspector's current family, designation, and parameter
// values. Scoped to PlacementPanelAction so it serves the pinned panel footer and
// programmatic MCP execution without adding a second ribbon button.
const PlaceCommandID = "PartDesigner.Place"

// RegisterCommands registers the primary "Part Designer" ribbon launcher on the Tools
// tab ("Content Library" panel across ZeroDoc, Part, and Assembly ribbons) and the
// panel-scoped "Place Standard Part" action command.
//
//	err := eng.RegisterCommands()
func (e *Engine) RegisterCommands() error {
	if err := e.createOpenCommand(); err != nil {
		return err
	}
	return e.createPlaceCommand()
}

// createOpenCommand registers the single LargeIconButton launcher on the ribbon.
func (e *Engine) createOpenCommand() error {
	_, err := e.api.Commands().Create(wire.CreateCommandArgs{
		ID:           OpenCommandID,
		DisplayName:  "Part Designer",
		Ribbon:       types.PartRibbon,
		Ribbons:      []types.RibbonKey{types.ZeroDocRibbon, types.PartRibbon, types.AssemblyRibbon},
		Tab:          "Tools",
		Category:     "Content Library",
		TooltipTitle: "Part Designer",
		Tooltip:      "Open the Part Designer inspector to browse and place standard ISO, DIN, and ANSI parts.",
		IconSVG:      LauncherIconSVG(),
		ButtonStyle:  types.LargeIconButton,
		Placement:    types.PlacementRibbon,
	})
	return err
}

// createPlaceCommand registers the PlacementPanelAction command wired to the inspector footer.
func (e *Engine) createPlaceCommand() error {
	_, err := e.api.Commands().Create(wire.CreateCommandArgs{
		ID:           PlaceCommandID,
		DisplayName:  "Place Standard Part",
		Category:     "Content Library",
		TooltipTitle: "Place Standard Part",
		Tooltip:      "Place the standard part and size currently configured in the Part Designer inspector.",
		IconSVG:      PlaceActionIconSVG(),
		IconSmallSVG: PlaceActionIconSVG(),
		ButtonStyle:  types.SmallIconButton,
		Placement:    types.PlacementPanelAction,
	})
	return err
}
