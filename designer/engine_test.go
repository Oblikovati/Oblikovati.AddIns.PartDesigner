// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"encoding/json"
	"slices"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// TestSetupRegistersCommandsWithoutEagerPanel verifies Tier 3 StartupOnDemand behavior:
// Setup() registers the Tools > Content Library ribbon launcher (PartDesigner.Open) and
// the PlacementPanelAction command (PartDesigner.Place), without eagerly popping open
// the Right Dock inspector window on cold startup.
func TestSetupRegistersCommandsWithoutEagerPanel(t *testing.T) {
	host := newFakeHost()
	if err := NewEngine(host).Setup(); err != nil {
		t.Fatalf("Setup() error = %v", err)
	}

	if len(host.commands) != 2 {
		t.Fatalf("commands registered = %d, want 2 (Open + Place) (%v)", len(host.commands), host.methods)
	}
	openCmd := host.commands[0]
	if openCmd.ID != OpenCommandID {
		t.Errorf("launcher ID = %q, want %q", openCmd.ID, OpenCommandID)
	}
	if openCmd.DisplayName != "Part Designer" {
		t.Errorf("launcher DisplayName = %q, want %q", openCmd.DisplayName, "Part Designer")
	}
	if openCmd.Tab != "Tools" || openCmd.Category != "Content Library" {
		t.Errorf("launcher placement = %q / %q, want Tools / Content Library", openCmd.Tab, openCmd.Category)
	}
	if openCmd.Ribbon != types.PartRibbon {
		t.Errorf("launcher Ribbon = %q, want %q", openCmd.Ribbon, types.PartRibbon)
	}
	wantRibbons := []types.RibbonKey{types.ZeroDocRibbon, types.PartRibbon, types.AssemblyRibbon}
	if !slices.Equal(openCmd.Ribbons, wantRibbons) {
		t.Errorf("launcher Ribbons = %v, want %v", openCmd.Ribbons, wantRibbons)
	}
	if openCmd.ButtonStyle != types.LargeIconButton || openCmd.Placement != types.PlacementRibbon {
		t.Errorf("launcher style/placement = %v / %v, want LargeIconButton / PlacementRibbon", openCmd.ButtonStyle, openCmd.Placement)
	}
	if openCmd.IconSVG == "" {
		t.Error("launcher IconSVG is empty; want embedded 32px SVG")
	}

	placeCmd := host.commands[1]
	if placeCmd.ID != PlaceCommandID {
		t.Errorf("action command ID = %q, want %q", placeCmd.ID, PlaceCommandID)
	}
	if placeCmd.Placement != types.PlacementPanelAction {
		t.Errorf("action command Placement = %v, want PlacementPanelAction", placeCmd.Placement)
	}
	if placeCmd.IconSVG == "" || placeCmd.IconSmallSVG == "" {
		t.Error("action command IconSVG / IconSmallSVG must ship embedded 16px SVG")
	}

	if len(host.windows) != 0 {
		t.Fatalf("dockable windows shown during Setup() = %d, want 0 (StartupOnDemand)", len(host.windows))
	}
}

// TestNotifyOpenCommandShowsRightDockInspector verifies clicking Part Designer creates and shows
// the Right Dock inspector with DockRight, PreferredWidth 320, StartupOnDemand, and pinned Footer.
func TestNotifyOpenCommandShowsRightDockInspector(t *testing.T) {
	host := newFakeHost()
	e := NewEngine(host)

	ev, err := json.Marshal(map[string]string{"type": wire.EventCommandStarted, "command": OpenCommandID})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	e.Notify(ev)

	waitFor(t, func() bool { return host.called(wire.MethodDockableWindowsSet) },
		"Notify(command.started PartDesigner.Open) never opened the inspector")

	host.mu.Lock()
	win := host.windows[0]
	host.mu.Unlock()

	if win.ID != PanelID || !win.Visible || win.Dock != types.DockRight {
		t.Errorf("window = {ID:%q Visible:%v Dock:%v}, want visible DockRight %q", win.ID, win.Visible, win.Dock, PanelID)
	}
	if win.Placement == nil || win.Placement.PreferredWidth != InspectorDefaultWidth || win.Placement.Startup != types.StartupOnDemand {
		t.Errorf("window Placement = %+v, want PreferredWidth=320 StartupOnDemand", win.Placement)
	}
	if win.Footer == nil || win.Footer.PrimaryLabel != "Place Standard Part" || win.Footer.PrimaryCommandID != PlaceCommandID {
		t.Errorf("window Footer = %+v, want Place Standard Part -> %s", win.Footer, PlaceCommandID)
	}
}

// TestNotifyIgnoresUnknownEvents ensures malformed events and unknown commands make no host calls.
func TestNotifyIgnoresUnknownEvents(t *testing.T) {
	host := newFakeHost()
	e := NewEngine(host)

	e.Notify([]byte(`not json`))
	e.Notify([]byte(`{"type":"command.started","command":"SomeOther.Command"}`))
	e.Notify([]byte(`{"type":"command.started","command":123}`))
	e.Notify([]byte(`{"type":"panel.valueChanged","windowId":"other.panel","controlId":"search","value":"M8"}`))
	e.Notify([]byte(`{"type":"dockableWindow.changed","id":"other.panel","visible":true}`))

	if len(host.methods) != 0 {
		t.Errorf("engine made host calls for unowned events: %v", host.methods)
	}
}
