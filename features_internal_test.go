package squill

import "testing"

// TestFeatureSupportMatrixComplete enforces that every built-in dialect
// explicitly declares every feature in AllFeatures (and nothing unknown).
// That is what makes featureSupport the single source of truth.
func TestFeatureSupportMatrixComplete(t *testing.T) {
	ids := []dialectID{idPostgres, idMySQL, idSQLite, idOracle12, idOracle11}
	if len(featureSupport) != len(ids) {
		t.Errorf("featureSupport has %d dialects, want %d", len(featureSupport), len(ids))
	}
	for _, id := range ids {
		levels, ok := featureSupport[id]
		if !ok {
			t.Errorf("dialect %q is missing from featureSupport", id)
			continue
		}
		for _, f := range AllFeatures {
			if _, ok := levels[f]; !ok {
				t.Errorf("dialect %q does not declare support for feature %q", id, f)
			}
		}
		for f := range levels {
			known := false
			for _, k := range AllFeatures {
				if f == k {
					known = true
					break
				}
			}
			if !known {
				t.Errorf("dialect %q declares unknown feature %q (add it to AllFeatures)", id, f)
			}
		}
	}
}
