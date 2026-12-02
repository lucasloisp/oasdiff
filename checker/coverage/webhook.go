package coverage

import (
	"strings"

	"github.com/oasdiff/oasdiff/checker/metaschema"
)

// The checker merges each modified webhook into the paths diff and runs
// every path rule over it (with the request and response sides swapped, a
// judgment the metaschema leaves to the checker). So an edit inside a
// webhook's path item is covered, waived, or non-contract exactly as the same
// edit in a path is, and only adding or removing a webhook itself is judged
// at its own location.
const (
	webhookPrefix = "webhooks.*."
	pathPrefix    = "paths.*."
)

// candidates returns the edits a decision about edit is made from, in the
// order they are tried: the edit itself and, inside a webhook, the same edit
// in a path.
func candidates(edit metaschema.Edit) []metaschema.Edit {
	rest, ok := strings.CutPrefix(edit.Location, webhookPrefix)
	if !ok {
		return []metaschema.Edit{edit}
	}
	inPath := edit
	inPath.Location = pathPrefix + rest
	return []metaschema.Edit{edit, inPath}
}

// judged is the edit a missing check would be named after: the same edit in
// a path for one inside a webhook, since that check would cover both.
func judged(edit metaschema.Edit) metaschema.Edit {
	c := candidates(edit)
	return c[len(c)-1]
}
