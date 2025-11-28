package graph

import (
	"fmt"
	"strings"

	"github.com/sbchaos/opms/lib/graph"
)

// TableListItem wraps a TableVertex to implement tui.ListItem
type TableListItem struct {
	Table         *graph.TableVertex
	MaxProjectLen int // For alignment
	NameSpacing   int // For alignment
}

// GetDisplayLine formats the table for display in the list
func (t *TableListItem) GetDisplayLine(width int, selected bool) string {
	cursor := " "
	if selected {
		cursor = "●"
	}

	// Extract project and name
	parts := strings.Split(t.Table.Name, ".")
	project := "default"
	name := t.Table.Name
	if len(parts) >= 2 {
		project = parts[0]
		name = strings.Join(parts[1:], ".")
	}

	// Format line with proper alignment
	lineFmt := fmt.Sprintf("%%s %%-%ds  %%-%ds %%d", t.MaxProjectLen, t.NameSpacing-2)
	return fmt.Sprintf(lineFmt, cursor, project, name, len(t.Table.Columns))
}

// MatchesSearch checks if the table matches the search query
func (t *TableListItem) MatchesSearch(query string) bool {
	return strings.Contains(strings.ToLower(t.Table.Name), query)
}

// ColumnListItem wraps a Column to implement tui.ListItem
type ColumnListItem struct {
	Column *graph.Column
	Index  int // 0-based index
}

// GetDisplayLine formats the column for display in the list
func (c *ColumnListItem) GetDisplayLine(width int, selected bool) string {
	cursor := " "
	if selected {
		cursor = "●"
	}

	// Display index starting from 1
	displayIdx := c.Index + 1
	return fmt.Sprintf("%s %-3d %-35s %-13s %-9d %-8d",
		cursor, displayIdx, c.Column.Name, c.Column.Type,
		len(c.Column.Incoming), len(c.Column.Outgoing))
}

// MatchesSearch checks if the column matches the search query
func (c *ColumnListItem) MatchesSearch(query string) bool {
	return strings.Contains(strings.ToLower(c.Column.Name), query) ||
		strings.Contains(strings.ToLower(c.Column.Type), query)
}

// ProjectListItem represents a project name for project selection
type ProjectListItem struct {
	Name string
}

func (p *ProjectListItem) GetDisplayLine(width int, selected bool) string {
	cursor := " "
	if selected {
		cursor = "●"
	}
	return fmt.Sprintf("%s %s", cursor, p.Name)
}

func (p *ProjectListItem) MatchesSearch(query string) bool {
	return strings.Contains(strings.ToLower(p.Name), query)
}

// GraphListItem represents a DAG root with a count metric
type GraphListItem struct {
	RootName string
	Count    int
	MaxLen   int
}

func (g *GraphListItem) GetDisplayLine(width int, selected bool) string {
	cursor := " "
	if selected {
		cursor = "●"
	}
	// show root, count and max chain length
	return fmt.Sprintf("%s %-50s chains:%4d maxlen:%3d", cursor, g.RootName, g.Count, g.MaxLen)
}

func (g *GraphListItem) MatchesSearch(query string) bool {
	return strings.Contains(strings.ToLower(g.RootName), query)
}

// TextListItem is a simple list item that shows a line of text
type TextListItem struct {
	Text string
}

func (t *TextListItem) GetDisplayLine(width int, selected bool) string {
	cursor := " "
	if selected {
		cursor = "●"
	}
	return fmt.Sprintf("%s %s", cursor, t.Text)
}

func (t *TextListItem) MatchesSearch(query string) bool {
	return strings.Contains(strings.ToLower(t.Text), query)
}

// DownstreamItem represents a selectable downstream column entry that can be expanded
type DownstreamItem struct {
	Table    string
	Column   string
	ColPtr   *graph.Column
	Depth    int
	Expanded bool
}

func (d *DownstreamItem) GetDisplayLine(width int, selected bool) string {
	cursor := " "
	if selected {
		cursor = "●"
	}
	indent := strings.Repeat("  ", d.Depth)
	// show [+] when expandable and collapsed, [-] when expanded
	marker := "   "
	if d.ColPtr != nil && len(d.ColPtr.Outgoing) > 0 {
		if d.Expanded {
			marker = "[-]"
		} else {
			marker = "[+]"
		}
	}
	return fmt.Sprintf("%s %s%s %s -> %s", cursor, indent, marker, d.Table, d.Column)
}

func (d *DownstreamItem) MatchesSearch(query string) bool {
	q := strings.ToLower(query)
	return strings.Contains(strings.ToLower(d.Table), q) || strings.Contains(strings.ToLower(d.Column), q)
}
