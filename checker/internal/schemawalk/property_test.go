package schemawalk_test

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/oasdiff/oasdiff/checker/internal/schemawalk"
	"github.com/oasdiff/oasdiff/diff"
	"github.com/stretchr/testify/require"
)

func stringProp() *openapi3.SchemaRef { return openapi3.NewStringSchema().NewRef() }

func requiredOf(names ...string) *openapi3.SchemaRef {
	return (&openapi3.Schema{Required: names}).NewRef()
}

// deletedRequired walks root and maps each deleted property to whether it
// was required in the base.
func deletedRequired(root *diff.SchemaDiff) map[string]bool {
	required := map[string]bool{}
	schemawalk.DeletedProperties(root, func(property schemawalk.Property, _ *openapi3.Schema) {
		required[property.FullName()] = property.RequiredInBase()
	})
	return required
}

// A property is required in the base if a schema that constrains the
// instances its declaration applies to requires it. allOf merges the
// declaring branch with the schema it is in, so that schema's allOf branches,
// oneOf alternatives, and then count. A required list under if or not
// requires nothing, and one on an outer object does not apply to a nested
// object's properties.
func TestRequiredInBase(t *testing.T) {
	objBase := &openapi3.Schema{Properties: openapi3.Schemas{"a": stringProp()}}
	branchBase := &openapi3.Schema{Properties: openapi3.Schemas{"a": stringProp(), "h": stringProp(), "v": stringProp(), "c": stringProp(), "i": stringProp(), "n": stringProp(), "o": stringProp(), "obj": objBase.NewRef()}}
	rootBase := &openapi3.Schema{
		Required: []string{"h"},
		AllOf:    openapi3.SchemaRefs{branchBase.NewRef(), requiredOf("a")},
		OneOf:    openapi3.SchemaRefs{requiredOf("v")},
		If:       requiredOf("i"),
		Then:     requiredOf("c"),
		Not:      requiredOf("n"),
	}

	objDiff := &diff.SchemaDiff{Base: objBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"a"}}}
	branchDiff := &diff.SchemaDiff{Base: branchBase, PropertiesDiff: &diff.SchemasDiff{
		Deleted:  []string{"a", "h", "v", "c", "i", "n", "o"},
		Modified: diff.ModifiedSchemasMap{"obj": objDiff},
	}}
	rootDiff := &diff.SchemaDiff{Base: rootBase, AllOfDiff: &diff.SubschemasDiff{Modified: diff.ModifiedSubschemas{{Diff: branchDiff}}}}

	require.Equal(t, map[string]bool{
		"allOf[subschema #1]/a":     true,
		"allOf[subschema #1]/h":     true,
		"allOf[subschema #1]/v":     true,
		"allOf[subschema #1]/c":     true,
		"allOf[subschema #1]/i":     false,
		"allOf[subschema #1]/n":     false,
		"allOf[subschema #1]/o":     false,
		"allOf[subschema #1]/obj/a": false,
	}, deletedRequired(rootDiff))
}

// In a discriminated oneOf, the variant that requires a property of its own
// says nothing about the variant the property was removed from.
func TestRequiredInBaseOneOfVariant(t *testing.T) {
	aBase := &openapi3.Schema{Properties: openapi3.Schemas{"value": stringProp()}}
	bBase := &openapi3.Schema{Required: []string{"value"}, Properties: openapi3.Schemas{"value": stringProp()}}
	rootBase := &openapi3.Schema{OneOf: openapi3.SchemaRefs{aBase.NewRef(), bBase.NewRef()}}

	aDiff := &diff.SchemaDiff{Base: aBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value"}}}
	rootDiff := &diff.SchemaDiff{Base: rootBase, OneOfDiff: &diff.SubschemasDiff{Modified: diff.ModifiedSubschemas{{Diff: aDiff}}}}

	require.Equal(t, map[string]bool{"oneOf[subschema #1]/value": false}, deletedRequired(rootDiff))
}

// A variant below the declaring schema restricts the instances the
// declaration applies to, so its requirement counts: removing the outer
// declaration leaves the variant requiring a property of any type. Above a
// variant, only what applies to every instance counts: the schema the
// variant is in and its allOf branches.
func TestRequiredInBaseChildVariant(t *testing.T) {
	outerBase := &openapi3.Schema{
		Properties: openapi3.Schemas{"value": stringProp()},
		OneOf:      openapi3.SchemaRefs{(&openapi3.Schema{}).NewRef(), requiredOf("value")},
	}
	outerDiff := &diff.SchemaDiff{Base: outerBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value"}}}
	require.Equal(t, map[string]bool{"value": true}, deletedRequired(outerDiff))

	aBase := &openapi3.Schema{Properties: openapi3.Schemas{"value": stringProp(), "id": stringProp()}}
	rootBase := &openapi3.Schema{
		AllOf: openapi3.SchemaRefs{requiredOf("id")},
		OneOf: openapi3.SchemaRefs{aBase.NewRef(), (&openapi3.Schema{OneOf: openapi3.SchemaRefs{requiredOf("value")}}).NewRef()},
	}
	aDiff := &diff.SchemaDiff{Base: aBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value", "id"}}}
	rootDiff := &diff.SchemaDiff{Base: rootBase, OneOfDiff: &diff.SubschemasDiff{Modified: diff.ModifiedSubschemas{{Diff: aDiff}}}}
	require.Equal(t, map[string]bool{
		"oneOf[subschema #1]/id":    true,
		"oneOf[subschema #1]/value": false,
	}, deletedRequired(rootDiff))
}

// then and else apply only beside an if, so without one their required lists
// require nothing, below the declaration or above it.
func TestRequiredInBaseThenWithoutIf(t *testing.T) {
	for _, withIf := range []bool{false, true} {
		outerBase := &openapi3.Schema{Properties: openapi3.Schemas{"value": stringProp()}, Then: requiredOf("value")}
		if withIf {
			outerBase.If = requiredOf("kind")
		}
		outerDiff := &diff.SchemaDiff{Base: outerBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value"}}}
		require.Equal(t, map[string]bool{"value": withIf}, deletedRequired(outerDiff), "below, if: %v", withIf)

		thenBase := &openapi3.Schema{Properties: openapi3.Schemas{"value": stringProp()}}
		rootBase := &openapi3.Schema{Required: []string{"value"}, Then: thenBase.NewRef()}
		if withIf {
			rootBase.If = requiredOf("kind")
		}
		thenDiff := &diff.SchemaDiff{Base: thenBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value"}}}
		rootDiff := &diff.SchemaDiff{Base: rootBase, ThenDiff: thenDiff}
		require.Equal(t, map[string]bool{"/then/value": withIf}, deletedRequired(rootDiff), "above, if: %v", withIf)
	}
}

// A shared schema is walked once, through the first reference the walk
// reaches, but its property is required if any schema it is composed into
// requires it, whichever reference comes first.
func TestRequiredInBaseSharedSchema(t *testing.T) {
	sharedBase := &openapi3.Schema{Properties: openapi3.Schemas{"value": stringProp()}}
	sharedDiff := &diff.SchemaDiff{Base: sharedBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value"}}}
	composed := func(branches ...*openapi3.SchemaRef) *diff.SchemaDiff {
		return &diff.SchemaDiff{
			Base:      &openapi3.Schema{AllOf: branches},
			AllOfDiff: &diff.SubschemasDiff{Modified: diff.ModifiedSubschemas{{Diff: sharedDiff}}},
		}
	}

	for _, names := range [][2]string{{"aOptional", "zRequired"}, {"zOptional", "aRequired"}} {
		optional, required := names[0], names[1]
		root := &diff.SchemaDiff{
			Base: &openapi3.Schema{},
			PropertiesDiff: &diff.SchemasDiff{Modified: diff.ModifiedSchemasMap{
				optional: composed(sharedBase.NewRef()),
				required: composed(sharedBase.NewRef(), requiredOf("value")),
			}},
		}
		result := deletedRequired(root)
		require.Len(t, result, 1, names)
		for _, r := range result {
			require.True(t, r, names)
		}
	}
}

// A schema checked through allOf alone, above a variant, is checked again in
// full where every subschema counts: there its variant's requirement applies.
// The shared schema is a oneOf variant of one schema and an allOf branch of
// another, both of which include x, and either can be reached first. It is
// reported through both, since only one is under allOf.
func TestRequiredInBaseSchemaInBothModes(t *testing.T) {
	sharedBase := &openapi3.Schema{Properties: openapi3.Schemas{"value": stringProp()}}
	sharedDiff := &diff.SchemaDiff{Base: sharedBase, PropertiesDiff: &diff.SchemasDiff{Deleted: []string{"value"}}}
	x := &openapi3.Schema{OneOf: openapi3.SchemaRefs{requiredOf("value")}}
	variantOf := &diff.SchemaDiff{
		Base:      &openapi3.Schema{OneOf: openapi3.SchemaRefs{sharedBase.NewRef()}, AllOf: openapi3.SchemaRefs{x.NewRef()}},
		OneOfDiff: &diff.SubschemasDiff{Modified: diff.ModifiedSubschemas{{Diff: sharedDiff}}},
	}
	branchOf := &diff.SchemaDiff{
		Base:      &openapi3.Schema{AllOf: openapi3.SchemaRefs{sharedBase.NewRef(), x.NewRef()}},
		AllOfDiff: &diff.SubschemasDiff{Modified: diff.ModifiedSubschemas{{Diff: sharedDiff}}},
	}

	for _, names := range [][2]string{{"aVariantOf", "zBranchOf"}, {"zVariantOf", "aBranchOf"}} {
		root := &diff.SchemaDiff{
			Base: &openapi3.Schema{},
			PropertiesDiff: &diff.SchemasDiff{Modified: diff.ModifiedSchemasMap{
				names[0]: variantOf,
				names[1]: branchOf,
			}},
		}
		result := deletedRequired(root)
		require.NotEmpty(t, result, names)
		for name, r := range result {
			require.True(t, r, "%v: %s", names, name)
		}
	}
}
