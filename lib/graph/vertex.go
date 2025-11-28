package graph

import (
	"bytes"
	"sync"
)

type Column struct {
	Name        string
	Type        string
	Description string

	Incoming []*Edge
	Outgoing []*Edge
	mu       sync.Mutex // Protects Incoming/Outgoing slices

	Labels []string
	Table  *TableVertex // Reference to parent table
}

type TableVertex struct {
	Project string
	Dataset string
	Name    string

	Description string
	Columns     []*Column
	// No mutex needed - columns added before table insertion by single goroutine

	metadata any
	Labels   []string
}

func NewTableVertex() *TableVertex {
       return &TableVertex{
	       Columns: make([]*Column, 0),
       }
}

// AddColumn adds a column to the table vertex.
// NOT thread-safe: Should only be called before adding table to graph.
// All columns should be added by the same goroutine before calling graph.AddTable().
func (v *TableVertex) AddColumn(col *Column) {
       col.Table = v // Set parent table reference
       v.Columns = append(v.Columns, col)
}

// GetColumn returns a column by name.
// Thread-safe for reads after table is added to graph.
func (v *TableVertex) GetColumn(name string) *Column {
       for _, col := range v.Columns {
	       if col.Name == name {
		       return col
	       }
       }
       return nil
}

// InDegree returns the number of incoming edges to the current vertex.
// Thread-safe: Can be called after edges are added.
func (v *TableVertex) InDegree() int {
       count := 0
       for _, col := range v.Columns {
	       col.mu.Lock()
	       count += len(col.Incoming)
	       col.mu.Unlock()
       }
       return count
}

// OutDegree returns the number of outgoing edges to the current vertex.
// Thread-safe: Can be called after edges are added.
func (v *TableVertex) OutDegree() int {
       count := 0
       for _, col := range v.Columns {
	       col.mu.Lock()
	       count += len(col.Outgoing)
	       col.mu.Unlock()
       }
       return count
}

func (v *TableVertex) Show() string {
	var buf bytes.Buffer

	buf.WriteString("Table: ")
	if v.Project != "" {
		buf.WriteString(v.Project)
		buf.WriteRune('.')
	}
	if v.Dataset != "" {
		buf.WriteString(v.Dataset)
		buf.WriteRune('.')
	}
	buf.WriteString(v.Name)
	buf.WriteRune('\n')
	if v.Description != "" {
		buf.WriteString("Description: ")
		buf.WriteString(v.Description)
		buf.WriteRune('\n')
	}

       // Columns slice is immutable after table added to graph, safe to iterate
       for _, col := range v.Columns {
	       buf.WriteString("  Column: ")
	       buf.WriteString(col.Name)
	       buf.WriteString(" (" + col.Type + ")\n")
	       if col.Description != "" {
		       buf.WriteString("    Desc: ")
		       buf.WriteString(col.Description)
		       buf.WriteRune('\n')
	       }
	       
	       // Lock only when accessing edges (which can be modified concurrently)
	       col.mu.Lock()
	       incomingEdges := make([]*Edge, len(col.Incoming))
	       copy(incomingEdges, col.Incoming)
	       outgoingEdges := make([]*Edge, len(col.Outgoing))
	       copy(outgoingEdges, col.Outgoing)
	       col.mu.Unlock()
	       
	       if len(incomingEdges) > 0 {
		       buf.WriteString("    Incoming: ")
		       for _, e := range incomingEdges {
			       srcCol := e.SourceColumn()
			       if srcCol != nil && srcCol.Table != nil {
				       buf.WriteString(srcCol.Table.Name + "." + srcCol.Name)
				       buf.WriteString(", ")
			       }
		       }
		       buf.WriteRune('\n')
	       }
	       if len(outgoingEdges) > 0 {
		       buf.WriteString("    Outgoing: ")
		       for _, e := range outgoingEdges {
			       dstCol := e.DestinationColumn()
			       if dstCol != nil && dstCol.Table != nil {
				       buf.WriteString(dstCol.Table.Name + "." + dstCol.Name)
				       buf.WriteString(", ")
			       }
		       }
		       buf.WriteRune('\n')
	       }
       }
	return buf.String()
}
