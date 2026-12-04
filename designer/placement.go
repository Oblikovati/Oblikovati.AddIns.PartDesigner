// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"fmt"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/part-designer/designer/build"
	"oblikovati.org/part-designer/designer/catalog"
)

// PlaceResult reports the outcome of placing a standard part.
type PlaceResult struct {
	DocumentID uint64 // the generated part document
	Occurrence bool   // whether an occurrence was also placed into an active assembly
}

// Place generates and places one standard part from its catalogue family ID and member key,
// creating a DOF-0 parametric part document and, when an assembly is active, nesting an
// occurrence of that part into the assembly.
//
//	res, err := eng.Place("iso4017-hex-bolt", "d=8,l=40")
func (e *Engine) Place(familyID, memberKey string) (PlaceResult, error) {
	return e.placeWithOverrides(familyID, memberKey, nil)
}

// placeWithOverrides generates and places one standard part with optional numeric overrides.
func (e *Engine) placeWithOverrides(familyID, memberKey string, overrides map[string]float64) (PlaceResult, error) {
	fam, member, gen, err := e.resolvePlaceTarget(familyID, memberKey)
	if err != nil {
		return PlaceResult{}, err
	}
	asmID, hasAsm, err := e.activeAssembly()
	if err != nil {
		return PlaceResult{}, err
	}
	effective := effectiveMember(fam, member, overrides)
	return e.realizeAndStampPart(fam, effective, gen, asmID, hasAsm)
}

// resolvePlaceTarget resolves the family, member, and registered PartGenerator for placement.
func (e *Engine) resolvePlaceTarget(familyID, memberKey string) (*catalog.Family, catalog.Member, build.PartGenerator, error) {
	fam, member, err := e.resolve(familyID, memberKey)
	if err != nil {
		return nil, catalog.Member{}, nil, err
	}
	gen, ok := e.gens.Get(fam.Generator)
	if !ok {
		return nil, catalog.Member{}, nil, fmt.Errorf("family %q needs generator %q, which is not registered", familyID, fam.Generator)
	}
	return fam, member, gen, nil
}

// realizeAndStampPart builds the parametric part, stamps its provenance, and places any assembly occurrence.
func (e *Engine) realizeAndStampPart(fam *catalog.Family, member catalog.Member, gen build.PartGenerator, asmID uint64, hasAsm bool) (PlaceResult, error) {
	docID, name, err := e.generatePart(fam, member, gen)
	if err != nil {
		return PlaceResult{DocumentID: docID}, err
	}
	if err := e.stampPart(docID, fam.ID, member.Key); err != nil {
		return PlaceResult{DocumentID: docID}, err
	}
	res := PlaceResult{DocumentID: docID}
	if hasAsm {
		if err := e.placeOccurrence(asmID, docID, name); err != nil {
			return res, err
		}
		res.Occurrence = true
	}
	return res, nil
}

// generatePart creates + activates a new part document and runs the generator on the member.
func (e *Engine) generatePart(fam *catalog.Family, member catalog.Member, gen build.PartGenerator) (uint64, string, error) {
	name := partName(fam, member)
	docID, err := e.createPart(name)
	if err != nil {
		return 0, name, err
	}
	builder := build.NewPartBuilder(e.api, fam.Units)
	if err := gen.Build(builder, build.ResolvedMember{Family: fam, Member: member}); err != nil {
		return docID, name, fmt.Errorf("generate %s %s: %w", fam.ID, member.Key, err)
	}
	return docID, name, nil
}

// ChangeSize re-drives the active stamped Part Designer document to a different member of its
// family in place by updating its published parameters and recomputing the model.
//
//	err := eng.ChangeSize("d=12,l=60")
func (e *Engine) ChangeSize(newMemberKey string) error {
	docID, familyID, err := e.activeStampedIdentity()
	if err != nil {
		return err
	}
	fam, member, err := e.resolve(familyID, newMemberKey)
	if err != nil {
		return err
	}
	builder := build.NewPartBuilder(e.api, fam.Units)
	if err := builder.PublishParams(build.ResolvedMember{Family: fam, Member: member}); err != nil {
		return err
	}
	if _, err := e.api.Documents().Update(true); err != nil {
		return fmt.Errorf("recompute after resize: %w", err)
	}
	return e.stampPart(docID, familyID, newMemberKey)
}

// activeStampedIdentity verifies the active document is a stamped Part Designer part.
func (e *Engine) activeStampedIdentity() (uint64, string, error) {
	docID, isPart, err := e.activePart()
	if err != nil {
		return 0, "", err
	}
	if !isPart {
		return 0, "", fmt.Errorf("no active part document to resize (got docID=%d)", docID)
	}
	familyID, _, stamped, err := e.readStamp(docID)
	if err != nil {
		return 0, "", err
	}
	if !stamped {
		return 0, "", fmt.Errorf("active document %d is not a stamped Part Designer part", docID)
	}
	return docID, familyID, nil
}

// resolve looks up a family and one of its members, surfacing a catalogue-load failure.
func (e *Engine) resolve(familyID, memberKey string) (*catalog.Family, catalog.Member, error) {
	if e.catalog == nil {
		return nil, catalog.Member{}, fmt.Errorf("catalogue unavailable: %w", e.catErr)
	}
	fam, ok := e.catalog.Family(familyID)
	if !ok {
		return nil, catalog.Member{}, fmt.Errorf("unknown family %q", familyID)
	}
	member, ok := fam.Member(memberKey)
	if !ok {
		return nil, catalog.Member{}, fmt.Errorf("family %q has no member %q", familyID, memberKey)
	}
	return fam, member, nil
}

// createPart creates a new part document and activates it.
func (e *Engine) createPart(name string) (uint64, error) {
	doc, err := e.api.Documents().Create(wire.CreateDocumentArgs{Type: "part", Name: name})
	if err != nil {
		return 0, fmt.Errorf("create part %q: %w", name, err)
	}
	if _, err := e.api.Documents().Activate(doc.ID); err != nil {
		return 0, fmt.Errorf("activate part %q: %w", name, err)
	}
	return doc.ID, nil
}

// placeOccurrence activates the assembly and nests the part into it at the origin.
func (e *Engine) placeOccurrence(assemblyID, partID uint64, name string) error {
	if _, err := e.api.Documents().Activate(assemblyID); err != nil {
		return fmt.Errorf("activate assembly: %w", err)
	}
	_, err := e.api.Assembly().Place(wire.PlaceOccurrenceArgs{
		Document: partID, Name: name, Transform: types.IdentityMatrix(),
	})
	if err != nil {
		return fmt.Errorf("place occurrence %q: %w", name, err)
	}
	return nil
}

// activeAssembly returns the active document's id when it is an assembly.
func (e *Engine) activeAssembly() (uint64, bool, error) {
	return e.activeOfType("assembly")
}

// activePart returns the active document's id when it is a part.
func (e *Engine) activePart() (uint64, bool, error) {
	return e.activeOfType("part")
}

// activeOfType returns the active document's id when its type matches.
func (e *Engine) activeOfType(docType string) (uint64, bool, error) {
	list, err := e.api.Documents().List()
	if err != nil {
		return 0, false, fmt.Errorf("list documents: %w", err)
	}
	for _, d := range list.Documents {
		if d.Active && d.Type == docType {
			return d.ID, true, nil
		}
	}
	return 0, false, nil
}

// partName formats the generated part document's name as "<Standard> <SizeLabel>".
func partName(fam *catalog.Family, m catalog.Member) string {
	if label := sizeLabel(fam, m); label != "" {
		return fam.Standard + " " + label
	}
	return fam.Standard
}

// sizeLabel joins the member's key-column values compactly (e.g. "8x40" for keys d,l).
func sizeLabel(fam *catalog.Family, m catalog.Member) string {
	parts := make([]string, 0, len(fam.KeyColumns))
	for _, col := range fam.KeyColumns {
		if s, ok := memberCellValue(m, col); ok {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "x")
}
