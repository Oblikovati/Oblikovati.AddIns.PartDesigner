// SPDX-License-Identifier: GPL-2.0-only

// Package designer is the cgo-free engine of the oblikovati-part-designer add-in. It owns
// the standards catalogue and the procedural part generators, and drives the host over the
// Apache-2.0 api/client transport to realize a placed standard part as parameters +
// sketches + features. Keeping it cgo-free makes it unit-testable on every OS with a fake
// host; the cgo shell (package main) supplies the real transport at Activate.
package designer

import (
	"encoding/json"
	"fmt"
	"sync"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
	"oblikovati.org/part-designer/designer/build"
	"oblikovati.org/part-designer/designer/catalog"
)

// legacyShowCommandID preserves event routing if an older script dispatches PartDesigner.Show.
const legacyShowCommandID = "PartDesigner.Show"

// HostCaller is the transport the engine talks to the host through — the api/client
// Caller contract supplied by the cgo or WASM shell at Activate (or a fake in tests).
type HostCaller interface {
	Call(method string, req []byte) ([]byte, error)
}

// Engine drives the host to browse and place standard parts: it owns the standards
// catalogue and generator registry, registers the Tier 3 Inspector commands on startup,
// and opens the Right Dock inspector on demand when invoked.
type Engine struct {
	host    HostCaller
	api     *client.Client
	catalog *catalog.Catalog
	catErr  error
	gens    *build.Registry

	mu        sync.Mutex
	sel       panelState
	bound     bool // active document is a stamped Part Designer part (Change-Size mode)
	panelOpen bool // true once the Right Dock inspector has been opened on demand
}

// NewEngine binds the engine to the host transport, loading the embedded standards catalogue
// and the built-in generator registry without making any eager host RPC calls.
//
//	eng := designer.NewEngine(caller)
func NewEngine(host HostCaller) *Engine {
	cat, err := catalog.Load()
	e := &Engine{
		host: host, api: client.New(host),
		catalog: cat, catErr: err, gens: build.DefaultRegistry(),
	}
	e.sel = e.defaultSelection()
	return e
}

// Catalog exposes the loaded standards catalogue (nil if it failed to load).
//
//	cat := eng.Catalog()
func (e *Engine) Catalog() *catalog.Catalog { return e.catalog }

// API exposes the underlying typed host client.
//
//	cli := eng.API()
func (e *Engine) API() *client.Client { return e.api }

// Start registers the add-in's ribbon launcher and panel action commands without eagerly
// creating or showing the dockable inspector window (StartupOnDemand).
//
//	err := eng.Start()
func (e *Engine) Start() error {
	return e.RegisterCommands()
}

// Setup performs the one-time host-facing initialization off the session goroutine,
// delegating to Start so commands register without cold-startup dock clutter.
//
//	err := eng.Setup()
func (e *Engine) Setup() error {
	return e.Start()
}

// Notify receives host push events (command execution, panel control edits, document
// activation, and dockable window visibility changes) and dispatches any host RPC work
// onto a separate goroutine so the host session goroutine never blocks.
//
//	eng.Notify(rawEventJSON)
func (e *Engine) Notify(ev []byte) {
	var hdr struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(ev, &hdr) != nil {
		return
	}
	switch hdr.Type {
	case wire.EventCommandStarted:
		e.handleCommand(ev)
	case wire.EventPanelValueChanged:
		e.handlePanelEdit(ev)
	case wire.EventDockableWindowChanged:
		e.handleWindowVisibility(ev)
	case wire.EventDocumentActivated:
		go e.bindActiveDocument()
	}
}

// handleCommand routes OpenCommandID (and legacy Show) to ShowPanel and PlaceCommandID to placement.
func (e *Engine) handleCommand(ev []byte) {
	var c struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(ev, &c) != nil {
		return
	}
	switch c.Command {
	case OpenCommandID, legacyShowCommandID:
		go func() { _, _ = e.ShowPanel() }()
	case PlaceCommandID:
		go e.placeSelection()
	}
}

// handleWindowVisibility tracks whether the Right Dock inspector is currently open.
func (e *Engine) handleWindowVisibility(ev []byte) {
	var chg wire.DockableWindowChangedEvent
	if json.Unmarshal(ev, &chg) != nil || chg.ID != PanelID {
		return
	}
	e.mu.Lock()
	e.panelOpen = chg.Visible
	e.mu.Unlock()
}

// handlePanelEdit applies a filter, tree, table, or parameter edit and refreshes the inspector.
func (e *Engine) handlePanelEdit(ev []byte) {
	var p struct {
		WindowID  string `json:"windowId"`
		ControlID string `json:"controlId"`
		Value     string `json:"value"`
	}
	if json.Unmarshal(ev, &p) != nil || p.WindowID != PanelID {
		return
	}
	e.mu.Lock()
	e.applySelection(p.ControlID, p.Value)
	resize := e.bound && p.ControlID == membersControlID
	memberKey := e.sel.memberKey
	e.mu.Unlock()
	go e.refreshAfterEdit(resize, memberKey)
}

// refreshAfterEdit re-drives a bound document when its size row changed, then updates the panel.
func (e *Engine) refreshAfterEdit(resize bool, memberKey string) {
	if resize {
		_ = e.ChangeSize(memberKey)
	}
	_, _ = e.ShowPanel()
}

// placeSelection places the inspector's current family, member, and parameter overrides.
func (e *Engine) placeSelection() {
	sel := e.snapshotSelection()
	if msg := validatePlaceableSelection(sel); msg != "" {
		_, _ = e.api.Status().SetText(msg)
		return
	}
	res, err := e.placeWithOverrides(sel.familyID, sel.memberKey, sel.overrides)
	if err != nil {
		_, _ = e.api.Status().SetText("Part Designer: " + err.Error())
		return
	}
	_, _ = e.api.Status().SetText(placedStatusMessage(sel, res))
	e.bindActiveDocument()
}

// snapshotSelection returns an immutable copy of the current panel state under the engine lock.
func (e *Engine) snapshotSelection() panelState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sel.clone()
}

// validatePlaceableSelection returns a status-bar diagnostic when placement cannot proceed.
func validatePlaceableSelection(sel panelState) string {
	if sel.familyID == "" || sel.memberKey == "" {
		return "Part Designer: choose a part and size first"
	}
	if len(sel.paramErrors) > 0 {
		return "Part Designer: fix invalid parameter values before placing"
	}
	return ""
}

// placedStatusMessage formats the confirmation shown on the host status bar after placement.
func placedStatusMessage(sel panelState, res PlaceResult) string {
	msg := fmt.Sprintf("Part Designer: placed %s %s", sel.familyID, sel.memberKey)
	if res.Occurrence {
		msg += " (occurrence added to the active assembly)"
	}
	return msg
}
