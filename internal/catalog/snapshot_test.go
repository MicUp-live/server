package catalog

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogSnapshotPagesAreBounded(t *testing.T) {
	overrides := []string{
		strings.Repeat("a", catalogOverrideResponseBudget/2),
		strings.Repeat("b", catalogOverrideResponseBudget/2),
	}
	first, err := withOverridePage(map[string]any{}, overrides, 0, "revision")
	if err != nil {
		t.Fatal(err)
	}
	if got := first["next_override_offset"]; got != 1 {
		t.Fatalf("continuation offset = %v, want 1", got)
	}
	second, err := withOverridePage(map[string]any{}, overrides, 1, "revision")
	if err != nil || second["next_override_offset"] != nil {
		t.Fatalf("last page = %v, err = %v", second["next_override_offset"], err)
	}
	for _, page := range []map[string]any{first, second} {
		body, err := json.Marshal(page)
		if err != nil || len(body) > catalogOverrideResponseBudget || page["snapshot_revision"] != "revision" {
			t.Fatalf("page size = %d, revision = %v, err = %v", len(body), page["snapshot_revision"], err)
		}
	}
}
