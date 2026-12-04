// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"maps"
	"strings"

	"oblikovati.org/part-designer/designer/catalog"
)

// panelState holds the inspector's current browse and parameter state: three filters
// narrow the category tree, a selected family + member identify the standard designation,
// and optional numeric overrides customize dimensional columns prior to placement.
type panelState struct {
	category    string             // top-level category segment; "" = all
	standard    string             // standards body (ISO/DIN/ASME/EN/AISC); "" = all
	search      string             // free-text query over family name and size; "" = no search
	familyID    string             // selected family leaf ID
	memberKey   string             // selected table row key
	overrides   map[string]float64 // user-edited numeric values keyed by Column.Name
	paramErrors map[string]string  // inline validation errors keyed by Column.Param
}

// allOption is the dropdown entry that clears a filter.
const allOption = "All"

// clone returns a deep copy of s so background goroutines read an immutable snapshot.
func (s panelState) clone() panelState {
	cp := s
	cp.overrides = maps.Clone(s.overrides)
	cp.paramErrors = maps.Clone(s.paramErrors)
	return cp
}

// applySelection updates the browse state or a numeric parameter override for one control edit.
// The caller must hold e.mu.
func (e *Engine) applySelection(controlID, value string) {
	if paramName, ok := strings.CutPrefix(controlID, paramControlPrefix); ok {
		e.applyParameterEdit(paramName, value)
		return
	}
	prevFam, prevMem := e.sel.familyID, e.sel.memberKey
	e.applyBrowseControl(controlID, value)
	e.sel = e.reconcile(e.sel)
	if e.sel.familyID != prevFam || e.sel.memberKey != prevMem {
		e.sel.overrides = nil
		e.sel.paramErrors = nil
	}
}

// applyBrowseControl mutates the filter, tree, or table field targeted by controlID.
func (e *Engine) applyBrowseControl(controlID, value string) {
	switch controlID {
	case categoryControlID:
		e.sel.category = clearAll(value)
	case standardControlID:
		e.sel.standard = clearAll(value)
	case searchControlID:
		e.sel.search = strings.TrimSpace(value)
	case catalogControlID:
		if _, ok := e.family(value); ok {
			e.sel.familyID = value
			e.sel.memberKey = ""
		}
	case membersControlID:
		e.sel.memberKey = value
	}
}

// reconcile ensures familyID and memberKey belong to the currently-filtered family set.
func (e *Engine) reconcile(sel panelState) panelState {
	wantMember := sel.memberKey
	fam := pickFamily(e.filteredFamilies(sel), sel.familyID)
	sel.familyID, sel.memberKey = "", ""
	if fam != nil {
		sel.familyID = fam.ID
		sel.memberKey = pickMember(fam, wantMember)
	}
	return sel
}

// defaultSelection returns the initial unfiltered selection (first family + first size).
func (e *Engine) defaultSelection() panelState { return e.reconcile(panelState{}) }

// filteredFamilies returns the families matching category, standard, and search in catalogue order.
func (e *Engine) filteredFamilies(sel panelState) []*catalog.Family {
	if e.catalog == nil {
		return nil
	}
	query := strings.ToLower(sel.search)
	var out []*catalog.Family
	for _, f := range e.catalog.Families() {
		if matchesFilters(f, sel.category, sel.standard, query) {
			out = append(out, f)
		}
	}
	return out
}

// matchesFilters reports whether f satisfies the active category, standard, and search filters.
func matchesFilters(f *catalog.Family, category, standard, query string) bool {
	if category != "" && (len(f.Category) == 0 || f.Category[0] != category) {
		return false
	}
	if standard != "" && f.Body() != standard {
		return false
	}
	return f.Matches(query)
}

// family resolves a family by id from the loaded catalogue.
func (e *Engine) family(id string) (*catalog.Family, bool) {
	if e.catalog == nil {
		return nil, false
	}
	return e.catalog.Family(id)
}

// pickFamily returns the family matching id, else the first candidate, else nil.
func pickFamily(fams []*catalog.Family, id string) *catalog.Family {
	for _, f := range fams {
		if f.ID == id {
			return f
		}
	}
	if len(fams) > 0 {
		return fams[0]
	}
	return nil
}

// pickMember returns key when present in fam, else fam's first member key, else "".
func pickMember(fam *catalog.Family, key string) string {
	for _, m := range fam.Members {
		if m.Key == key {
			return key
		}
	}
	if len(fam.Members) > 0 {
		return fam.Members[0].Key
	}
	return ""
}

// familyLabel formats a family's tree leaf caption as "<Standard> <LeafCategory>".
func familyLabel(f *catalog.Family) string {
	seg := ""
	if n := len(f.Category); n > 0 {
		seg = f.Category[n-1]
	}
	return strings.TrimSpace(f.Standard + " " + seg)
}

// clearAll maps the "All" sentinel to the empty (unfiltered) value.
func clearAll(value string) string {
	if value == allOption {
		return ""
	}
	return value
}
