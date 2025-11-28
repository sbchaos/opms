package graph

import (
	"sort"
	"sync"
)

type Graph struct {
	vertices map[string]*TableVertex
	mu       sync.RWMutex // Protects vertices map during concurrent writes

	verticesCount uint32
	edgesCount    uint32
}

// NewGraph creates a new graph instance.
func NewGraph() *Graph {
	return &Graph{
		vertices: make(map[string]*TableVertex),
	}
}

// AddTable adds a table vertex to the graph. Thread-safe for concurrent writes.
func (g *Graph) AddTable(label string, v *TableVertex) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.vertices[label] = v
}

// GetTable returns a table vertex by label. Thread-safe for concurrent reads.
func (g *Graph) GetTable(label string) *TableVertex {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.vertices[label]
}

// AddColumnEdge creates an edge between two columns in the graph. Thread-safe.
func (g *Graph) AddColumnEdge(srcTable, srcCol, dstTable, dstCol string) *Edge {
	g.mu.Lock()
	srcV := g.vertices[srcTable]
	dstV := g.vertices[dstTable]
	g.mu.Unlock()

	if srcV == nil || dstV == nil {
		return nil
	}

	srcC := srcV.GetColumn(srcCol)
	dstC := dstV.GetColumn(dstCol)
	if srcC == nil || dstC == nil {
		return nil
	}

	return NewColumnEdge(srcC, dstC)
}

// TraceLineage traces the lineage of a column across tables (forward direction).
// This method is designed for single-threaded query after graph construction.
func (g *Graph) TraceLineage(tableLabel, columnName string) []*Column {
	visited := make(map[*Column]bool)
	result := make([]*Column, 0)
	var dfs func(c *Column)
	dfs = func(c *Column) {
		if visited[c] {
			return
		}
		visited[c] = true
		result = append(result, c)

		c.mu.Lock()
		outgoing := make([]*Edge, len(c.Outgoing))
		copy(outgoing, c.Outgoing)
		c.mu.Unlock()

		for _, e := range outgoing {
			if e.DestinationColumn() != nil {
				dfs(e.DestinationColumn())
			}
		}
	}

	g.mu.RLock()
	v := g.vertices[tableLabel]
	g.mu.RUnlock()

	if v == nil {
		return result
	}
	col := v.GetColumn(columnName)
	if col == nil {
		return result
	}
	dfs(col)
	return result
}

// TraceLineageBackward traces the lineage of a column backward (to source columns).
// This method is designed for single-threaded query after graph construction.
func (g *Graph) TraceLineageBackward(tableLabel, columnName string) []*Column {
	visited := make(map[*Column]bool)
	result := make([]*Column, 0)
	var dfs func(c *Column)
	dfs = func(c *Column) {
		if visited[c] {
			return
		}
		visited[c] = true
		result = append(result, c)

		c.mu.Lock()
		incoming := make([]*Edge, len(c.Incoming))
		copy(incoming, c.Incoming)
		c.mu.Unlock()

		for _, e := range incoming {
			if e.SourceColumn() != nil {
				dfs(e.SourceColumn())
			}
		}
	}

	g.mu.RLock()
	v := g.vertices[tableLabel]
	g.mu.RUnlock()

	if v == nil {
		return result
	}
	col := v.GetColumn(columnName)
	if col == nil {
		return result
	}
	dfs(col)
	return result
}

// GetAllTables returns all table vertices in the graph, sorted by name for stable ordering. Thread-safe.
func (g *Graph) GetAllTables() []*TableVertex {
	g.mu.RLock()
	defer g.mu.RUnlock()

	tables := make([]*TableVertex, 0, len(g.vertices))
	for _, v := range g.vertices {
		tables = append(tables, v)
	}

	// Sort tables by name to ensure consistent ordering across calls
	sort.Slice(tables, func(i, j int) bool {
		return tables[i].Name < tables[j].Name
	})

	return tables
} // TableCount returns the number of tables in the graph. Thread-safe.
func (g *Graph) TableCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.vertices)
}
