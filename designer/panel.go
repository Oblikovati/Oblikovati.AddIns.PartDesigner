// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"sort"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/part-designer/designer/catalog"
)

// PanelID is the stable Right Dock inspector window identifier owned by Part Designer.
const PanelID = "com.oblikovati.part-designer.panel"

// InspectorDefaultWidth is the preferred logical pixel width of the Right Dock inspector.
const InspectorDefaultWidth = 320

// Accordion and control identifiers surfaced in DockableWindowSpec.Controls.
const (
	filterAccordionID     = "section.filter"
	calloutAccordionID    = "section.callout"
	parametersAccordionID = "section.parameters"
	categoryControlID     = "category"
	standardControlID     = "standard"
	searchControlID       = "search"
	catalogControlID      = "catalog"
	schematicControlID    = "schematic"
	membersControlID      = "members"
)

// ShowPanel creates or refreshes the Part Designer Right Dock inspector window on demand
// with three collapsible PanelAccordion sections and a pinned Place Standard Part footer.
//
//	_, err := eng.ShowPanel()
func (e *Engine) ShowPanel() (wire.OKResult, error) {
	e.mu.Lock()
	e.panelOpen = true
	sel := e.sel.clone()
	bound := e.bound
	e.mu.Unlock()
	return e.api.DockableWindows().Set(e.buildWindowSpec(sel, bound))
}

// buildWindowSpec assembles the complete Tier 3 Right Dock inspector specification.
func (e *Engine) buildWindowSpec(sel panelState, bound bool) wire.DockableWindowSpec {
	fam, member := e.selectedFamilyMember(sel)
	return wire.DockableWindowSpec{
		ID:          PanelID,
		Title:       "Part Designer",
		IconSVG:     windowIconSVG(fam),
		Dock:        types.DockRight,
		Placement:   inspectorPlacementSpec(),
		Visible:     true,
		Breadcrumbs: panelBreadcrumbs(fam, member),
		Controls:    e.inspectorControls(sel, fam, member, bound),
		Footer:      panelFooter(sel, e.catalog != nil),
	}
}

// inspectorPlacementSpec declares the on-demand Right Dock placement policy (320px preferred).
func inspectorPlacementSpec() *wire.DockPlacementSpec {
	return &wire.DockPlacementSpec{
		Slot:           types.DockRight,
		PreferredWidth: InspectorDefaultWidth,
		MinWidth:       280,
		MaxWidth:       420,
		Startup:        types.StartupOnDemand,
	}
}

// panelFooter builds the pinned bottom action bar wired to PlaceCommandID.
func panelFooter(sel panelState, catalogLoaded bool) *wire.PanelFooterSpec {
	disabled := !catalogLoaded || sel.familyID == "" || sel.memberKey == "" || len(sel.paramErrors) > 0
	return &wire.PanelFooterSpec{
		PrimaryLabel:     "Place Standard Part",
		PrimaryCommandID: PlaceCommandID,
		PrimaryDisabled:  disabled,
		HelpContextID:    "part-designer.inspector",
	}
}

// windowIconSVG selects the 16x16 Dual-Theme category icon for the active family.
func windowIconSVG(fam *catalog.Family) string {
	if fam != nil && len(fam.Category) > 0 {
		return CategoryIconSVG(fam.Category[0])
	}
	return LauncherIconSVG()
}

// panelBreadcrumbs renders the active category, family standard, and size trail in the header.
func panelBreadcrumbs(fam *catalog.Family, member catalog.Member) []wire.BreadcrumbItem {
	if fam == nil {
		return nil
	}
	crumbs := make([]wire.BreadcrumbItem, 0, 3)
	if len(fam.Category) > 0 {
		crumbs = append(crumbs, wire.BreadcrumbItem{ID: "cat", Label: fam.Category[0]})
	}
	crumbs = append(crumbs, wire.BreadcrumbItem{ID: fam.ID, Label: familyLabel(fam)})
	if sz := sizeLabel(fam, member); sz != "" && member.Key != "" {
		crumbs = append(crumbs, wire.BreadcrumbItem{ID: member.Key, Label: sz})
	}
	return crumbs
}

// selectedFamilyMember resolves the currently-selected family and member (zero value if unset).
func (e *Engine) selectedFamilyMember(sel panelState) (*catalog.Family, catalog.Member) {
	fam, ok := e.family(sel.familyID)
	if !ok {
		return nil, catalog.Member{}
	}
	member, _ := fam.Member(sel.memberKey)
	return fam, member
}

// panelControls builds the inspector controls from a snapshot of the engine's current state.
func (e *Engine) panelControls() []wire.PanelControlSpec {
	e.mu.Lock()
	sel := e.sel.clone()
	bound := e.bound
	e.mu.Unlock()
	fam, member := e.selectedFamilyMember(sel)
	return e.inspectorControls(sel, fam, member, bound)
}

// browserControls builds the three-accordion inspector hierarchy for a given selection state.
func (e *Engine) browserControls(sel panelState) []wire.PanelControlSpec {
	fam, member := e.selectedFamilyMember(sel)
	return e.inspectorControls(sel, fam, member, false)
}

// inspectorControls constructs the three collapsible PanelAccordion sections (or error banner).
func (e *Engine) inspectorControls(sel panelState, fam *catalog.Family, member catalog.Member, bound bool) []wire.PanelControlSpec {
	if e.catalog == nil {
		return catalogErrorControls(e.catErr)
	}
	effective := effectiveMember(fam, member, sel.overrides)
	return []wire.PanelControlSpec{
		e.filterAccordion(sel),
		calloutAccordion(fam, effective),
		parametersAccordion(fam, effective, sel, bound),
	}
}

// filterAccordion builds Accordion 1 ("Filter & Family"): Category, Standard, Search, and PanelTree.
func (e *Engine) filterAccordion(sel panelState) wire.PanelControlSpec {
	nodes := e.treeNodes(sel)
	children := []wire.PanelControlSpec{
		filterDropdown(categoryControlID, "Category", e.categoryOptions(), orAll(sel.category), "Filter families by mechanical category."),
		filterDropdown(standardControlID, "Standard", e.standardOptions(), orAll(sel.standard), "Filter families by standards body (ISO, DIN, ASME, EN, AISC)."),
		searchFilterBox(sel.search),
		client.PanelTree(catalogControlID, nodes, sel.familyID),
	}
	if len(nodes) == 0 {
		children = append(children, wire.PanelControlSpec{
			Kind: types.PanelCallout, ID: "filter.empty", CalloutSeverity: types.CalloutInfo,
			Text: "No standard part families match the active filter.",
		})
	}
	return wire.PanelControlSpec{Kind: types.PanelAccordion, ID: filterAccordionID, Title: "Filter & Family", Children: children}
}

// filterDropdown creates a PanelDropdown with a hover tooltip.
func filterDropdown(id, label string, options []string, value, tooltip string) wire.PanelControlSpec {
	ctrl := client.PanelDropdown(id, label, options, value)
	ctrl.Tooltip = tooltip
	return ctrl
}

// searchFilterBox creates the free-text search input with placeholder and tooltip metadata.
func searchFilterBox(query string) wire.PanelControlSpec {
	ctrl := client.PanelTextBox(searchControlID, "Search", query)
	ctrl.Placeholder = "ISO 4017, M8, 6205..."
	ctrl.Tooltip = "Search standard numbers, family names, or size designations."
	return ctrl
}

// calloutAccordion builds Accordion 2 ("2D Parametric Callout") containing the SVG schematic.
func calloutAccordion(fam *catalog.Family, member catalog.Member) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:  types.PanelAccordion,
		ID:    calloutAccordionID,
		Title: "2D Parametric Callout",
		Children: []wire.PanelControlSpec{{
			Kind:   types.PanelCanvas2D,
			ID:     schematicControlID,
			Canvas: BuildFamilySchematic(fam, member),
		}},
	}
}

// treeNodes builds the filtered category-to-family tree for the PanelTree control.
func (e *Engine) treeNodes(sel panelState) []wire.TreeNode {
	return familyTreeNodes(e.filteredTree(sel))
}

// catalogErrorControls renders a structured error banner when the embedded catalogue is unavailable.
func catalogErrorControls(err error) []wire.PanelControlSpec {
	msg := "Standard-parts catalogue failed to load."
	if err != nil {
		msg = "Catalogue error: " + err.Error()
	}
	return []wire.PanelControlSpec{{
		Kind: types.PanelCallout, ID: "err", CalloutSeverity: types.CalloutError, Text: msg,
	}}
}

// categoryOptions lists "All" followed by the sorted distinct top-level categories.
func (e *Engine) categoryOptions() []string {
	seen := map[string]bool{}
	var segs []string
	for _, f := range e.catalog.Families() {
		if len(f.Category) > 0 && !seen[f.Category[0]] {
			seen[f.Category[0]] = true
			segs = append(segs, f.Category[0])
		}
	}
	sort.Strings(segs)
	return append([]string{allOption}, segs...)
}

// standardOptions lists "All" followed by the catalogue's standards bodies.
func (e *Engine) standardOptions() []string {
	return append([]string{allOption}, e.catalog.Standards()...)
}

// orAll renders an empty filter string as the "All" sentinel.
func orAll(value string) string {
	if value == "" {
		return allOption
	}
	return value
}
