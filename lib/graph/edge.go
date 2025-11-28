package graph

type Edge struct {
	sourceCol *Column
	destCol   *Column
	metadata  any
}

// NewColumnEdge creates an edge between two columns (in different tables). Thread-safe.
func NewColumnEdge(source *Column, dest *Column) *Edge {
       e := &Edge{
	       sourceCol: source,
	       destCol:   dest,
       }
       
       // Lock both columns to safely append edges
       source.mu.Lock()
       source.Outgoing = append(source.Outgoing, e)
       source.mu.Unlock()
       
       dest.mu.Lock()
       dest.Incoming = append(dest.Incoming, e)
       dest.mu.Unlock()
       
       return e
}

// SourceColumn returns the source column of the edge.
func (e *Edge) SourceColumn() *Column {
	return e.sourceCol
}

// DestinationColumn returns the destination column of the edge.
func (e *Edge) DestinationColumn() *Column {
	return e.destCol
}

func (e *Edge) Metadata() any {
	return e.metadata
}
