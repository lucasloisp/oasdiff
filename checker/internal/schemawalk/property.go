package schemawalk

import (
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/oasdiff/oasdiff/diff"
)

// Property is a property the walk found: where it is, and what is above it.
type Property struct {
	// Path is the path of the schema the property is in, and Name the
	// property's own name. Name is empty for a sub-schema that is not a
	// property, such as items, whose Path already names it.
	Path string
	Name string
	// Parent is the schema the property is in.
	Parent *diff.SchemaDiff
	// UnderAllOf is set under an allOf branch.
	UnderAllOf bool
	// Negated is set under an odd number of `not` keywords.
	Negated bool
	// composition is set by a walk that can answer RequiredInBase.
	composition composition
}

// composedIn is a schema that applies a subschema to the same instance,
// through allOf or through an alternative: anyOf, oneOf, then, else, or
// dependentSchemas.
type composedIn struct {
	schemaDiff *diff.SchemaDiff
	allOf      bool
}

// composition maps each schema a walk reached through allOf, anyOf, oneOf,
// then, else, or dependentSchemas to every schema that reached it so, each
// of which applies wherever the schema does. A shared schema has one entry
// per reference that composes it, or more.
type composition map[*diff.SchemaDiff][]composedIn

// RequiredInBase reports whether the property was required in the base by a
// schema that constrains the instances its declaration applies to:
//
//   - the schema declaring it, or one it is merged with by allOf, through
//     any of the references the walk reached it by, or any subschema of
//     those that applies to the same instance: an allOf branch, or an anyOf
//     or oneOf alternative, then, else, or a dependent schema, which requires
//     the property of the instances that take it;
//   - a schema the declaring one is an alternative of, and anything above
//     it, together with its allOf branches, but not its other alternatives:
//     a sibling variant's requirement holds only for instances the
//     declaration does not apply to, so a consumer could not rely on it.
//
// The allOf branches are merged into one scope, as --flatten-allof would.
func (p Property) RequiredInBase() bool {
	type node struct {
		schemaDiff *diff.SchemaDiff
		// below is set where the requirements of every subschema count
		below bool
	}
	// a schema checked in one mode can still be checked in the other
	seen := map[bool]map[*openapi3.Schema]bool{true: {}, false: {}}
	visited := map[node]bool{}
	pending := []node{{p.Parent, true}}
	for len(pending) > 0 {
		last := len(pending) - 1
		current := pending[last]
		pending = pending[:last]
		if current.schemaDiff == nil || visited[current] {
			continue
		}
		visited[current] = true
		if required(current.schemaDiff.Base, p.Name, current.below, seen[current.below]) {
			return true
		}
		for _, in := range p.composition[current.schemaDiff] {
			pending = append(pending, node{in.schemaDiff, current.below && in.allOf})
		}
	}
	return false
}

// required reports whether schema or one of its allOf branches, which apply
// wherever it does, lists name as required, or, if below is set, any
// subschema of it that applies to the same instance. The required lists under
// not and if do not require anything, nor do then and else without an if,
// which they apply beside (JSON Schema 2020-12, 10.2.2).
func required(schema *openapi3.Schema, name string, below bool, seen map[*openapi3.Schema]bool) bool {
	if schema == nil || seen[schema] {
		return false
	}
	seen[schema] = true
	if slices.Contains(schema.Required, name) {
		return true
	}
	branches := schema.AllOf
	if below {
		branches = slices.Concat(branches, schema.AnyOf, schema.OneOf)
		if schema.If != nil {
			branches = append(branches, schema.Then, schema.Else)
		}
		for _, ref := range schema.DependentSchemas {
			branches = append(branches, ref)
		}
	}
	return slices.ContainsFunc(branches, func(ref *openapi3.SchemaRef) bool {
		return ref != nil && required(ref.Value, name, below, seen)
	})
}

// propertyFullName appends property names to a path, separated by "/". It is
// how the walk names a sub-schema, so a check that names one in a message
// uses it too.
func propertyFullName(propertyPath string, propertyNames ...string) string {
	parts := make([]string, 0, len(propertyNames)+1)
	if propertyPath != "" {
		parts = append(parts, propertyPath)
	}
	for _, propertyName := range propertyNames {
		// A subschema is walked with a path and no name of its own.
		if propertyName != "" {
			parts = append(parts, propertyName)
		}
	}
	return strings.Join(parts, "/")
}

// FullName returns the path of the property from the schema the walk started
// from.
func (p Property) FullName() string {
	return propertyFullName(p.Path, p.Name)
}

// ChildName returns the path of a property or sub-schema of the property.
func (p Property) ChildName(name string) string {
	return propertyFullName(p.FullName(), name)
}
