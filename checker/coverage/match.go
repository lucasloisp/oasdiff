package coverage

import "github.com/oasdiff/oasdiff/checker/metaschema"

// firstMatch returns the index of the first pattern matching the edit. The
// pattern tables are read in their listed order, so a specific pattern must
// precede a general one, which would otherwise absorb its edits and leave it
// accounting for none.
func firstMatch(edit metaschema.Edit, n int, pattern func(int) string) (int, bool) {
	for i := range n {
		if matches, _ := metaschema.MatchPattern(pattern(i), edit); matches {
			return i, true
		}
	}
	return 0, false
}

// firstMatchOf is firstMatch over the candidates for the edit, tried in
// order (see candidates).
func firstMatchOf(edit metaschema.Edit, n int, pattern func(int) string) (int, bool) {
	for _, c := range candidates(edit) {
		if i, ok := firstMatch(c, n, pattern); ok {
			return i, true
		}
	}
	return 0, false
}

func waiverPattern(i int) string      { return Waivers[i].Pattern }
func nonContractPattern(i int) string { return metaschema.NonContracts[i].Pattern }

// matchWaiver returns the waiver that accounts for an unchecked edit.
func matchWaiver(edit metaschema.Edit) (Waiver, bool) {
	if i, ok := firstMatchOf(edit, len(Waivers), waiverPattern); ok {
		return Waivers[i], true
	}
	return Waiver{}, false
}

// matchNonContract returns why an edit cannot change which payloads are
// valid, if it cannot.
func matchNonContract(edit metaschema.Edit) (string, bool) {
	for _, c := range candidates(edit) {
		if reason, ok := metaschema.NonContractReason(c); ok {
			return reason, true
		}
	}
	return "", false
}
