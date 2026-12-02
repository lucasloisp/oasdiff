package schemawalk

import (
	"fmt"
	"maps"
	"slices"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/oasdiff/oasdiff/diff"
)

// walker recurses over a schema diff's sub-schemas once, so that a walk
// using it supplies only the part that differs: what it emits, and where.
type walker struct {
	// enter is called for the node itself, before its name is appended to the
	// path, so a caller receives the two separately.
	enter func(property Property, schemaDiff *diff.SchemaDiff)
	// properties is called for a node's own properties, after its name is
	// appended, so the path already names the node they belong to.
	properties func(propertyPath string, schemaDiff *diff.SchemaDiff, underAllOf bool, negated bool)
	// A schema that several references reach is walked once, through the
	// first: walking it once per reference would multiply at every level of a
	// nested spec. NewReferences records the others.
	seen map[walkVisit]struct{}
	// arrive is called every time the walk reaches a schema, with the path it
	// took, including when the schema was already visited and the walk does
	// not go into it again.
	arrive func(path string, visit walkVisit)
	// composition, if set, records every schema the walk reaches through a
	// keyword that applies it to the same instance, with each schema that
	// reached it that way, including on an arrival that does not go into the
	// schema again.
	composition composition
}

type walkVisit struct {
	schemaDiff *diff.SchemaDiff
	underAllOf bool
	// negated is set under an odd number of `not` keywords, where a change
	// has the opposite effect on the values the schema accepts. A schema
	// reached both ways is walked once for each.
	negated bool
}

// run visits the sub-schemas of schemaDiff, starting from the schema itself.
func (w walker) run(schemaDiff *diff.SchemaDiff) {
	w.walk("", "", schemaDiff, nil, composedIn{}, false, false)
}

// walk visits schemaDiff and its sub-schemas. in is the schema whose allOf,
// anyOf, oneOf, then or else beside an if, or dependentSchemas reached
// schemaDiff, which applies wherever schemaDiff does; it is zero for any
// other subschema, which describes another instance (a property, items),
// does not require what it lists (not, if), or does not apply at all (then
// or else without an if).
func (w walker) walk(propertyPath string, propertyName string, schemaDiff *diff.SchemaDiff, parentDiff *diff.SchemaDiff, in composedIn, underAllOf bool, negated bool) {
	if w.composition != nil && in.schemaDiff != nil {
		w.composition[schemaDiff] = append(w.composition[schemaDiff], in)
	}
	if w.seen == nil {
		w.seen = make(map[walkVisit]struct{})
	}
	nodePath := propertyPath
	if propertyName != "" {
		nodePath = propertyFullName(propertyPath, propertyName)
	}

	visit := walkVisit{schemaDiff: schemaDiff, underAllOf: underAllOf, negated: negated}
	if w.arrive != nil {
		w.arrive(nodePath, visit)
	}
	if _, ok := w.seen[visit]; ok {
		return
	}
	w.seen[visit] = struct{}{}

	if w.enter != nil && (propertyName != "" || propertyPath != "") {
		w.enter(Property{Path: propertyPath, Name: propertyName, Parent: parentDiff, UnderAllOf: underAllOf, Negated: negated}, schemaDiff)
	}

	propertyPath = nodePath

	if schemaDiff.AllOfDiff != nil {
		for _, v := range schemaDiff.AllOfDiff.Modified {
			w.walk(propertyFullName(propertyPath, fmt.Sprintf("allOf[%s]", v)), "", v.Diff, schemaDiff, composedIn{schemaDiff, true}, true, negated)
		}
	}

	if schemaDiff.AnyOfDiff != nil {
		for _, v := range schemaDiff.AnyOfDiff.Modified {
			w.walk(propertyFullName(propertyPath, fmt.Sprintf("anyOf[%s]", v)), "", v.Diff, schemaDiff, composedIn{schemaDiff, false}, underAllOf, negated)
		}
	}

	if schemaDiff.OneOfDiff != nil {
		for _, v := range schemaDiff.OneOfDiff.Modified {
			w.walk(propertyFullName(propertyPath, fmt.Sprintf("oneOf[%s]", v)), "", v.Diff, schemaDiff, composedIn{schemaDiff, false}, underAllOf, negated)
		}
	}

	if schemaDiff.ItemsDiff != nil {
		w.walk(propertyFullName(propertyPath, "items"), "", schemaDiff.ItemsDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	if schemaDiff.PropertiesDiff != nil {
		if w.properties != nil {
			w.properties(propertyPath, schemaDiff, underAllOf, negated)
		}
		for _, name := range slices.Sorted(maps.Keys(schemaDiff.PropertiesDiff.Modified)) {
			v := schemaDiff.PropertiesDiff.Modified[name]
			w.walk(propertyPath, name, v, schemaDiff, composedIn{}, underAllOf, negated)
		}
	}

	if schemaDiff.AdditionalPropertiesDiff != nil {
		w.walk(propertyFullName(propertyPath, "additionalProperties"), "", schemaDiff.AdditionalPropertiesDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	// OpenAPI 3.1 / JSON Schema 2020-12 sub-schema fields
	if schemaDiff.PrefixItemsDiff != nil {
		for _, v := range schemaDiff.PrefixItemsDiff.Modified {
			w.walk(fmt.Sprintf("%s/prefixItems[%s]", propertyPath, v), "", v.Diff, schemaDiff, composedIn{}, underAllOf, negated)
		}
	}

	if schemaDiff.ContainsDiff != nil {
		w.walk(fmt.Sprintf("%s/contains", propertyPath), "", schemaDiff.ContainsDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	if schemaDiff.PropertyNamesDiff != nil {
		w.walk(fmt.Sprintf("%s/propertyNames", propertyPath), "", schemaDiff.PropertyNamesDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	if schemaDiff.UnevaluatedItemsDiff != nil {
		w.walk(fmt.Sprintf("%s/unevaluatedItems", propertyPath), "", schemaDiff.UnevaluatedItemsDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	if schemaDiff.UnevaluatedPropertiesDiff != nil {
		w.walk(fmt.Sprintf("%s/unevaluatedProperties", propertyPath), "", schemaDiff.UnevaluatedPropertiesDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	if schemaDiff.IfDiff != nil {
		w.walk(fmt.Sprintf("%s/if", propertyPath), "", schemaDiff.IfDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	// then and else apply only beside an if (JSON Schema 2020-12, 10.2.2), and
	// RequiredInBase reads the base
	conditionalIn := composedIn{}
	if schemaDiff.Base != nil && schemaDiff.Base.If != nil {
		conditionalIn = composedIn{schemaDiff, false}
	}

	if schemaDiff.ThenDiff != nil {
		w.walk(fmt.Sprintf("%s/then", propertyPath), "", schemaDiff.ThenDiff, schemaDiff, conditionalIn, underAllOf, negated)
	}

	if schemaDiff.ElseDiff != nil {
		w.walk(fmt.Sprintf("%s/else", propertyPath), "", schemaDiff.ElseDiff, schemaDiff, conditionalIn, underAllOf, negated)
	}

	if schemaDiff.NotDiff != nil {
		w.walk(fmt.Sprintf("%s/not", propertyPath), "", schemaDiff.NotDiff, schemaDiff, composedIn{}, underAllOf, !negated)
	}

	if schemaDiff.ContentSchemaDiff != nil {
		w.walk(fmt.Sprintf("%s/contentSchema", propertyPath), "", schemaDiff.ContentSchemaDiff, schemaDiff, composedIn{}, underAllOf, negated)
	}

	if schemaDiff.PatternPropertiesDiff != nil {
		for _, i := range slices.Sorted(maps.Keys(schemaDiff.PatternPropertiesDiff.Modified)) {
			v := schemaDiff.PatternPropertiesDiff.Modified[i]
			w.walk(fmt.Sprintf("%s/patternProperties[%s]", propertyPath, i), "", v, schemaDiff, composedIn{}, underAllOf, negated)
		}
	}

	if schemaDiff.DependentSchemasDiff != nil {
		for _, i := range slices.Sorted(maps.Keys(schemaDiff.DependentSchemasDiff.Modified)) {
			v := schemaDiff.DependentSchemasDiff.Modified[i]
			w.walk(fmt.Sprintf("%s/dependentSchemas[%s]", propertyPath, i), "", v, schemaDiff, composedIn{schemaDiff, false}, underAllOf, negated)
		}
	}
}

// ModifiedProperties invokes processor for every modified sub-schema under
// schemaDiff.
func ModifiedProperties(schemaDiff *diff.SchemaDiff, processor func(property Property, propertyDiff *diff.SchemaDiff)) {
	if schemaDiff == nil {
		return
	}

	walker{enter: processor}.run(schemaDiff)
}

// AddedProperties invokes processor for every property added under schemaDiff.
func AddedProperties(schemaDiff *diff.SchemaDiff, processor func(property Property, added *openapi3.Schema)) {
	walkAddedOrDeleted(schemaDiff, processor, func(sd *diff.SchemaDiff) ([]string, openapi3.Schemas) {
		return sd.PropertiesDiff.Added, sd.Revision.Properties
	})
}

// DeletedProperties invokes processor for every property removed under
// schemaDiff.
func DeletedProperties(schemaDiff *diff.SchemaDiff, processor func(property Property, deleted *openapi3.Schema)) {
	walkAddedOrDeleted(schemaDiff, processor, func(sd *diff.SchemaDiff) ([]string, openapi3.Schemas) {
		return sd.PropertiesDiff.Deleted, sd.Base.Properties
	})
}

// walkAddedOrDeleted invokes processor for the properties names selects in
// each schema under schemaDiff. It does so once the walk is done, so that
// Property.RequiredInBase sees every schema a shared one is composed into,
// not only those the walk reached before it.
func walkAddedOrDeleted(schemaDiff *diff.SchemaDiff, processor func(Property, *openapi3.Schema), names func(*diff.SchemaDiff) ([]string, openapi3.Schemas)) {
	if schemaDiff == nil {
		return
	}

	type found struct {
		property Property
		schema   *openapi3.Schema
	}
	var result []found
	c := composition{}
	walker{composition: c, properties: func(propertyPath string, sd *diff.SchemaDiff, underAllOf bool, negated bool) {
		selected, schemas := names(sd)
		for _, name := range selected {
			result = append(result, found{Property{Path: propertyPath, Name: name, Parent: sd, UnderAllOf: underAllOf, Negated: negated, composition: c}, schemas[name].Value})
		}
	}}.run(schemaDiff)

	for _, f := range result {
		processor(f.property, f.schema)
	}
}
