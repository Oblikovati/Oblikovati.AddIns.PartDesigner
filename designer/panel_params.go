// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/part-designer/designer/catalog"
)

// paramControlPrefix namespaces editable numeric parameter inputs in Accordion 3.
const paramControlPrefix = "param."

// paramControlID returns the stable PanelValueEditor control ID for a published parameter.
func paramControlID(param string) string {
	return paramControlPrefix + param
}

// parametersAccordion builds Accordion 3 ("Standard Designations & Parameters"): the
// ISO/DIN designation PanelTable followed by unit-tagged numeric parameter inputs.
func parametersAccordion(fam *catalog.Family, member catalog.Member, sel panelState, bound bool) wire.PanelControlSpec {
	children := make([]wire.PanelControlSpec, 0, 8)
	if bound {
		children = append(children, wire.PanelControlSpec{
			Kind: types.PanelCallout, ID: "bound.status", CalloutSeverity: types.CalloutSuccess,
			Text: "Bound to active part — selecting a designation updates size in place.",
		})
	}
	children = append(children, client.PanelTable(membersControlID, tableColumns(fam), tableRows(fam), sel.memberKey))
	children = append(children, parameterValueControls(fam, member, sel.paramErrors)...)
	return wire.PanelControlSpec{
		Kind:     types.PanelAccordion,
		ID:       parametersAccordionID,
		Title:    "Standard Designations & Parameters",
		Children: children,
	}
}

// parameterValueControls builds one unit-bearing PanelValueEditor per numeric column on fam.
func parameterValueControls(fam *catalog.Family, member catalog.Member, paramErrors map[string]string) []wire.PanelControlSpec {
	if fam == nil {
		return nil
	}
	controls := make([]wire.PanelControlSpec, 0, len(fam.Columns))
	for _, col := range fam.Columns {
		if !col.Type.Numeric() {
			continue
		}
		controls = append(controls, parameterEditorSpec(fam, col, member.Values[col.Name], paramErrors[col.Param]))
	}
	return controls
}

// parameterEditorSpec builds one numeric PanelValueEditor with explicit physical Unit metadata.
func parameterEditorSpec(fam *catalog.Family, col catalog.Column, val float64, errMsg string) wire.PanelControlSpec {
	spec := wire.PanelControlSpec{
		Kind:    types.PanelValueEditor,
		ID:      paramControlID(col.Param),
		Text:    parameterFieldLabel(col),
		Value:   strconv.FormatFloat(val, 'g', -1, 64),
		Unit:    columnUnit(fam, col),
		Tooltip: fmt.Sprintf("Standard parameter %s (%s)", col.Param, col.Name),
	}
	if errMsg != "" {
		spec.ValidationText = errMsg
		spec.CalloutSeverity = types.CalloutError
	}
	return spec
}

// parameterFieldLabel combines the human-readable parameter header with its standards symbol.
func parameterFieldLabel(col catalog.Column) string {
	hdr := columnHeader(col)
	if col.Name == "" || strings.EqualFold(hdr, col.Name) {
		return hdr
	}
	return fmt.Sprintf("%s (%s)", hdr, col.Name)
}

// columnUnit returns the explicit physical unit symbol ("mm", "in", "deg", or "") for col.
func columnUnit(fam *catalog.Family, col catalog.Column) string {
	switch col.Type {
	case catalog.ColumnAngle:
		return "deg"
	case catalog.ColumnCount, catalog.ColumnText:
		return ""
	default:
		if fam != nil && fam.Units != "" {
			return string(fam.Units)
		}
		return string(catalog.UnitsMillimetre)
	}
}

// effectiveMember merges any active numeric overrides onto base without mutating catalogue data.
func effectiveMember(fam *catalog.Family, base catalog.Member, overrides map[string]float64) catalog.Member {
	if fam == nil || len(overrides) == 0 {
		return base
	}
	merged := base
	merged.Values = maps.Clone(base.Values)
	if merged.Values == nil {
		merged.Values = make(map[string]float64, len(overrides))
	}
	for _, col := range fam.Columns {
		if v, ok := overrides[col.Name]; ok && col.Type.Numeric() {
			merged.Values[col.Name] = v
		}
	}
	return merged
}

// applyParameterEdit validates and stores a user edit to a numeric parameter control.
func (e *Engine) applyParameterEdit(paramName, raw string) {
	fam, ok := e.family(e.sel.familyID)
	if !ok {
		return
	}
	col, found := numericColumnByParam(fam, paramName)
	if !found {
		return
	}
	val, err := parseDimensionInput(raw, columnUnit(fam, col), col.Type)
	e.recordParameterEdit(col, val, err)
}

// recordParameterEdit updates overrides or paramErrors from a parsed parameter value.
func (e *Engine) recordParameterEdit(col catalog.Column, val float64, err error) {
	if err != nil {
		if e.sel.paramErrors == nil {
			e.sel.paramErrors = map[string]string{}
		}
		e.sel.paramErrors[col.Param] = err.Error()
		return
	}
	delete(e.sel.paramErrors, col.Param)
	if e.sel.overrides == nil {
		e.sel.overrides = map[string]float64{}
	}
	e.sel.overrides[col.Name] = val
}

// numericColumnByParam finds the numeric Column on fam whose Param equals paramName.
func numericColumnByParam(fam *catalog.Family, paramName string) (catalog.Column, bool) {
	for _, col := range fam.Columns {
		if col.Param == paramName && col.Type.Numeric() {
			return col, true
		}
	}
	return catalog.Column{}, false
}

// parseDimensionInput parses a positive numeric value (with optional trailing unit symbol).
func parseDimensionInput(raw, unit string, kind catalog.ColumnType) (float64, error) {
	trimmed := trimOptionalUnit(strings.TrimSpace(raw), unit)
	val, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0, fmt.Errorf("invalid value %q: expected positive number%s", raw, unitSuffixHint(unit))
	}
	if kind == catalog.ColumnCount && math.Trunc(val) != val {
		return 0, fmt.Errorf("invalid count %q: expected positive integer", raw)
	}
	return val, nil
}

// trimOptionalUnit strips a trailing physical unit token (e.g. "40 mm" -> "40").
func trimOptionalUnit(s, unit string) string {
	for _, tok := range []string{unit, "mm", "in", "deg"} {
		if tok != "" && strings.HasSuffix(strings.ToLower(s), strings.ToLower(tok)) {
			return strings.TrimSpace(s[:len(s)-len(tok)])
		}
	}
	return s
}

// unitSuffixHint formats the expected unit suffix for validation error messages.
func unitSuffixHint(unit string) string {
	if unit == "" {
		return ""
	}
	return " in " + unit
}
