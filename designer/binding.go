// SPDX-License-Identifier: GPL-2.0-only

package designer

// bindActiveDocument reconciles the inspector state with whichever document just became active:
// when it is a stamped Part Designer part, the selection switches to its family and size and
// enters Change-Size mode; otherwise it unbinds. To honor StartupOnDemand, it refreshes the
// host dockable window only if the inspector is already open.
func (e *Engine) bindActiveDocument() {
	familyID, memberKey, ok := e.activeStampedPart()
	e.mu.Lock()
	if ok {
		e.sel = panelState{familyID: familyID, memberKey: memberKey}
	}
	e.bound = ok
	open := e.panelOpen
	e.mu.Unlock()
	if open {
		_, _ = e.ShowPanel()
	}
}

// activeStampedPart returns the family and member of the active document when it carries a valid
// Part Designer stamp for a family present in the catalogue.
func (e *Engine) activeStampedPart() (familyID, memberKey string, ok bool) {
	docID, isPart, err := e.activePart()
	if err != nil || !isPart {
		return "", "", false
	}
	familyID, memberKey, stamped, err := e.readStamp(docID)
	if err != nil || !stamped {
		return "", "", false
	}
	if _, _, err := e.resolve(familyID, memberKey); err != nil {
		return "", "", false
	}
	return familyID, memberKey, true
}
