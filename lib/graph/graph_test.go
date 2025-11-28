package graph

import (
	"testing"
)

func TestGraphColumnLineage(t *testing.T) {
	g := NewGraph()

	// Create Table A
	tableA := NewTableVertex()
	tableA.Project = "proj"
	tableA.Dataset = "ds"
	tableA.Name = "A"
	colA1 := &Column{Name: "id", Type: "INT"}
	colA2 := &Column{Name: "name", Type: "STRING"}
	tableA.AddColumn(colA1)
	tableA.AddColumn(colA2)
	g.AddTable("A", tableA)

	// Create Table B
	tableB := NewTableVertex()
	tableB.Project = "proj"
	tableB.Dataset = "ds"
	tableB.Name = "B"
	colB1 := &Column{Name: "id", Type: "INT"}
	colB2 := &Column{Name: "desc", Type: "STRING"}
	tableB.AddColumn(colB1)
	tableB.AddColumn(colB2)
	g.AddTable("B", tableB)

	// Create Table C
	tableC := NewTableVertex()
	tableC.Project = "proj"
	tableC.Dataset = "ds"
	tableC.Name = "C"
	colC1 := &Column{Name: "id", Type: "INT"}
	colC2 := &Column{Name: "extra", Type: "STRING"}
	tableC.AddColumn(colC1)
	tableC.AddColumn(colC2)
	g.AddTable("C", tableC)

	// Add lineage: A.id -> B.id -> C.id
	g.AddColumnEdge("A", "id", "B", "id")
	g.AddColumnEdge("B", "id", "C", "id")

	// Trace lineage from A.id
	lineage := g.TraceLineage("A", "id")
	if len(lineage) != 3 {
		t.Errorf("Expected lineage length 3, got %d", len(lineage))
	}
	if lineage[0].Name != "id" || lineage[1].Name != "id" || lineage[2].Name != "id" {
		t.Errorf("Lineage columns not as expected: got %v", lineage)
	}
	if lineage[1] != colB1 || lineage[2] != colC1 {
		t.Errorf("Lineage traversal did not match expected columns")
	}
}
