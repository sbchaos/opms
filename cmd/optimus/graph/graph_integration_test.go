package graph

import (
	"os"
	"path/filepath"
	"testing"

	lg "github.com/sbchaos/opms/lib/graph"
)

// This test loads the sample project under tmp/sample-project using the same
// prepareGraph used by the CLI and validates that tables have sensible
// column lists (no duplicate column names) and that expected tables exist.
func TestSampleProjectTables(t *testing.T) {
	// Find repository root by walking up until we find go.mod so tests work
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("unable to get cwd: %v", err)
	}
	repoRoot := cwd
	for i := 0; i < 6; i++ { // avoid infinite loop; repo not deeper than 6 levels
		if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
			break
		}
		repoRoot = filepath.Dir(repoRoot)
	}
	samplePath := filepath.Join(repoRoot, "tmp", "sample-project")
	g, err := prepareGraph(samplePath)
	if err != nil {
		t.Fatalf("prepareGraph failed: %v", err)
	}

	tables := g.GetAllTables()
	if len(tables) == 0 {
		t.Fatalf("no tables found in graph")
	}

	// Expected tables present in the sample
	expected := map[string]bool{
		"p-sample.dataset.users":          true,
		"p-sample.dataset.users_extended": true,
		"p-sample.dataset.orders":         true,
		"p-sample.dataset.payments":       true,
		"p-sample.dataset.user_stats":     true,
	}

	found := make(map[string]bool)
	for _, tv := range tables {
		found[tv.Name] = true
		// ensure no duplicate column names
		seen := map[string]bool{}
		for _, c := range tv.Columns {
			if seen[c.Name] {
				t.Fatalf("duplicate column %s on table %s", c.Name, tv.Name)
			}
			seen[c.Name] = true
		}
	}

	for k := range expected {
		if !found[k] {
			t.Fatalf("expected table %s not found in graph", k)
		}
	}
}

// Assert that a direct column edge exists from srcTable.srcCol to dstTable.dstCol.
func assertEdgeExists(t *testing.T, g *lg.Graph, srcTable, srcCol, dstTable, dstCol string) {
	t.Helper()
	s := g.GetTable(srcTable)
	if s == nil {
		t.Fatalf("source table %s not found", srcTable)
	}
	sc := s.GetColumn(srcCol)
	if sc == nil {
		t.Fatalf("source column %s.%s not found", srcTable, srcCol)
	}

	d := g.GetTable(dstTable)
	if d == nil {
		t.Fatalf("dest table %s not found", dstTable)
	}
	dc := d.GetColumn(dstCol)
	if dc == nil {
		t.Fatalf("dest column %s.%s not found", dstTable, dstCol)
	}

	// Search outgoing edges from sc for a destination matching dc
	for _, e := range sc.Outgoing {
		if e.DestinationColumn() == dc {
			return
		}
	}
	t.Fatalf("edge not found: %s.%s -> %s.%s", srcTable, srcCol, dstTable, dstCol)
}

// Assert there is a path from srcTable.srcCol to dstTable (multi-hop). We just
// check that TraceLineage returns at least one column belonging to dstTable.
func assertPathExists(t *testing.T, g *lg.Graph, srcTable, srcCol, dstTable string) {
	t.Helper()
	cols := g.TraceLineage(srcTable, srcCol)
	for _, c := range cols {
		if c.Table != nil && c.Table.Name == dstTable {
			return
		}
	}
	t.Fatalf("no path found from %s.%s to table %s", srcTable, srcCol, dstTable)
}
