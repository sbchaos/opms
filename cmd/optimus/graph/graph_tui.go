package graph

import (
	"fmt"
	"os"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sbchaos/opms/lib/graph"
	"github.com/sbchaos/opms/lib/tui"
)

// GraphModel is the Bubble Tea model for interactive graph navigation
type GraphModel struct {
	graph             *graph.Graph
	tables            []*graph.TableVertex // cached sorted table list
	tablesPanel       *tui.ListPanel       // Panel for displaying tables
	columnsPanel      *tui.ListPanel       // Panel for displaying columns
	graphsPanel       *tui.ListPanel       // Panel for displaying graphs/dags
	projectsPanel     *tui.ListPanel       // Panel for selecting projects
	mode              string               // current view mode: "tables", "columns"
	commandMode       bool                 // whether we're in command mode after ':'
	commandBuffer     string               // buffer for ':' commands (visible prompt)
	output            string               // command output
	showDetails       bool                 // whether to show details panel on right
	detailsMode       string               // type of details: "show", "upstream", "downstream", "predecessor", "successor"
	width             int                  // terminal width
	height            int                  // terminal height
	splitPercent      int                  // left panel percent width (0-100)
	debugKeys         bool                 // whether to log raw key strings to stderr
	activeProject     string               // currently active project filter, empty means none
	graphsInitialized bool                 // whether graphs were populated at init
	currentTable      *graph.TableVertex   // currently selected table in columns view
	downstreamMode    bool                 // whether we're showing downstream-only view
}

func NewGraphModel(g *graph.Graph) *GraphModel {
	tables := g.GetAllTables()

	// Calculate max project name length for alignment
	maxProjectLen := 7
	for _, t := range tables {
		parts := strings.Split(t.Name, ".")
		if len(parts) >= 1 && len(parts[0]) > maxProjectLen {
			maxProjectLen = len(parts[0])
		}
	}

	// Create table items
	tableItems := make([]tui.ListItem, len(tables))
	for i, t := range tables {
		tableItems[i] = &TableListItem{
			Table:         t,
			MaxProjectLen: maxProjectLen,
			NameSpacing:   80, // Will be adjusted on resize
		}
	}

	// Create tables panel
	tablesPanel := tui.NewListPanel(tui.ListPanelConfig{
		Title: "tables",
		TitleFormatter: func(filtered, total int) string {
			if filtered < total {
				return fmt.Sprintf(" tables(filtered)[%d/%d] ", filtered, total)
			}
			return fmt.Sprintf(" tables(all)[%d] ", total)
		},
		HeaderLine:   fmt.Sprintf("%-*s  NAME%*s COLUMNS", maxProjectLen, "PROJECT", 80-maxProjectLen-15, ""),
		EmptyMessage: "No tables found",
		NoResultsMessage: func(query string) string {
			return fmt.Sprintf("No tables found matching '%s'", query)
		},
	})
	tablesPanel.SetItems(tableItems)

	// Create columns panel (empty initially)
	columnsPanel := tui.NewListPanel(tui.ListPanelConfig{
		Title:        "columns",
		HeaderLine:   "IDX  NAME                              TYPE          INCOMING  OUTGOING",
		EmptyMessage: "No columns found in table.",
		NoResultsMessage: func(query string) string {
			return fmt.Sprintf("No columns found matching '%s'", query)
		},
	})

	// Create projects panel (empty initially)
	projectsPanel := tui.NewListPanel(tui.ListPanelConfig{
		Title:        "projects",
		HeaderLine:   "PROJECTS",
		EmptyMessage: "No projects found.",
	})

	// Create graphs panel (empty initially)
	graphsPanel := tui.NewListPanel(tui.ListPanelConfig{
		Title:        "graphs",
		HeaderLine:   "ROOT                                    CHAINS",
		EmptyMessage: "No graphs found.",
	})

	m := &GraphModel{
		graph:         g,
		tables:        tables,
		tablesPanel:   tablesPanel,
		columnsPanel:  columnsPanel,
		graphsPanel:   graphsPanel,
		projectsPanel: projectsPanel,
		mode:          "tables",
		commandMode:   false,
		showDetails:   false,
		splitPercent:  65,
		debugKeys:     os.Getenv("OPMS_DEBUG_KEYS") == "1",
		commandBuffer: "",
		width:         120,
		height:        40,
	}

	// Update tables panel title formatter to include active project when set.
	m.tablesPanel.SetTitleFormatter(func(filtered, total int) string {
		if m.activeProject != "" {
			return fmt.Sprintf(" tables(project=%s)[%d] ", m.activeProject, filtered)
		}
		if filtered < total {
			return fmt.Sprintf(" tables(filtered)[%d/%d] ", filtered, total)
		}
		return fmt.Sprintf(" tables(all)[%d] ", total)
	})

	// Precompute graphs once at startup
	m.populateGraphs()
	m.graphsInitialized = true

	return m
}

func (m *GraphModel) Init() tea.Cmd {
	return nil
}

func (m *GraphModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.tablesPanel.SetSize(msg.Width, msg.Height)
		m.columnsPanel.SetSize(msg.Width, msg.Height)
		return m, nil

	case tea.KeyMsg:
		key := msg.String()
		if m.debugKeys {
			fmt.Fprintf(os.Stderr, "DEBUG_KEY: %q\n", key)
		}

		// Global quit
		if key == "q" || key == "ctrl+c" {
			return m, tea.Quit
		}

		// Mode-specific handling
		// Command mode (after pressing ':')
		if m.commandMode {
			// Handle editing of the command buffer
			if key == "esc" || key == "escape" {
				m.commandMode = false
				m.commandBuffer = ""
				return m, nil
			}
			if key == "backspace" {
				if len(m.commandBuffer) > 0 {
					m.commandBuffer = m.commandBuffer[:len(m.commandBuffer)-1]
				}
				return m, nil
			}
			// Tab for simple completion
			if key == "tab" {
				// If commandBuffer starts with "p " or "p", try to complete project name
				if strings.HasPrefix(m.commandBuffer, "p ") || m.commandBuffer == "p" {
					prefix := ""
					if strings.HasPrefix(m.commandBuffer, "p ") {
						prefix = strings.TrimSpace(strings.TrimPrefix(m.commandBuffer, "p "))
					}
					// ensure projects are populated
					m.populateProjects()
					// find first project that matches prefix
					for _, it := range m.projectsPanel.GetActiveItems() {
						if pItem, ok := it.(*ProjectListItem); ok {
							if prefix == "" || strings.HasPrefix(pItem.Name, prefix) {
								m.commandBuffer = "p " + pItem.Name
								break
							}
						}
					}
				}
				return m, nil
			}

			// Enter executes the command
			if key == "enter" {
				cb := strings.TrimSpace(m.commandBuffer)
				m.commandMode = false
				m.commandBuffer = ""
				if cb == "g" || strings.HasPrefix(cb, "g ") {
					if cb == "g" {
						// Just switch mode; graphs were populated at startup.
						m.mode = "graphs"
						return m, nil
					}
					// g <name> - try to select the named graph only if graphs are initialized
					parts := strings.SplitN(cb, " ", 2)
					if len(parts) == 2 {
						root := parts[1]
						if m.graphsInitialized {
							for i, it := range m.graphsPanel.GetActiveItems() {
								if gi, ok := it.(*GraphListItem); ok {
									if gi.RootName == root {
										m.graphsPanel.SetSelectedIndex(i)
										break
									}
								}
							}
						}
						m.mode = "graphs"
						return m, nil
					}
				}
				if cb == "p" || strings.HasPrefix(cb, "p ") {
					// show projects or pick one
					if cb == "p" {
						m.populateProjects()
						m.mode = "projects"
						return m, nil
					}
					// p <name>
					parts := strings.SplitN(cb, " ", 2)
					if len(parts) == 2 {
						project := parts[1]
						m.filterTablesByProject(project)
						m.mode = "tables"
						return m, nil
					}
				}
				if cb == "t" {
					// restore full tables
					m.tablesPanel.SetItems(buildTableItems(m.tables))
					m.activeProject = ""
					m.mode = "tables"
					return m, nil
				}
				return m, nil
			}

			// Append printable characters to commandBuffer
			if len(key) == 1 && key[0] >= 32 && key[0] <= 126 {
				m.commandBuffer += key
				return m, nil
			}
			return m, nil
		}
		if m.mode == "tables" {
			switch key {
			case ":":
				m.commandMode = true
				return m, nil

			case "enter":
				// Load columns for selected table
				if selectedItem := m.tablesPanel.GetSelectedItem(); selectedItem != nil {
					if tableItem, ok := selectedItem.(*TableListItem); ok {
						m.loadColumnsForTable(tableItem.Table)
						m.mode = "columns"
					}
				}
				return m, nil
			default:
				// Delegate to panel for navigation and search
				m.tablesPanel.HandleKeyPress(msg)
			}
		} else if m.mode == "columns" {
			switch key {
			case "enter":
				if m.downstreamMode {
					sel := m.columnsPanel.GetSelectedItem()
					if sel != nil {
						if di, ok := sel.(*DownstreamItem); ok {
							idx := m.columnsPanel.GetSelectedIndex()
							// if this item has no outgoing children, open its table
							if di.ColPtr == nil || len(di.ColPtr.Outgoing) == 0 {
								// try to find the table vertex and open it
								for _, t := range m.tables {
									if t.Name == di.Table {
										m.loadColumnsForTable(t)
										m.mode = "columns"
										m.downstreamMode = false
										return m, nil
									}
								}
								return m, nil
							}
							// otherwise toggle expand/collapse
							if !di.Expanded {
								m.expandDownstreamAt(idx)
							} else {
								m.collapseDownstreamAt(idx)
							}
							return m, nil
						}
					}
					return m, nil
				}
			case "<", "[":
				m.splitPercent -= 5
				if m.splitPercent < 10 {
					m.splitPercent = 10
				}
				return m, nil
			case ">", "]":
				m.splitPercent += 5
				if m.splitPercent > 90 {
					m.splitPercent = 90
				}
				return m, nil
			case "esc", "escape":
				m.mode = "tables"
				m.showDetails = false
				m.output = ""
				return m, nil
			case "s":
				m.output = m.showColumn()
				m.showDetails = true
				m.detailsMode = "show"
				return m, nil
			case "p":
				m.output = m.predecessorColumn()
				m.showDetails = true
				m.detailsMode = "predecessor"
				return m, nil
			case "x":
				m.output = m.successorColumn()
				m.showDetails = true
				m.detailsMode = "successor"
				return m, nil
			case "d":
				// Enter downstream-only view. If already in downstreamMode, toggle back.
				if m.downstreamMode {
					// revert to original column list
					if m.currentTable != nil {
						m.loadColumnsForTable(m.currentTable)
					}
					m.downstreamMode = false
					m.showDetails = false
					return m, nil
				}
				if selected := m.columnsPanel.GetSelectedItem(); selected != nil {
					if colItem, ok := selected.(*ColumnListItem); ok {
						m.enterDownstreamMode(colItem.Column)
						m.downstreamMode = true
					}
				}
				return m, nil
			case "right", "l":
				// expand when in downstream mode
				if m.downstreamMode {
					idx := m.columnsPanel.GetSelectedIndex()
					m.expandDownstreamAt(idx)
					return m, nil
				}
			case "left", "h":
				if m.downstreamMode {
					idx := m.columnsPanel.GetSelectedIndex()
					m.collapseDownstreamAt(idx)
					return m, nil
				}
			case "u":
				m.output = m.upstreamColumn()
				m.showDetails = true
				m.detailsMode = "upstream"
				return m, nil
			default:
				// Delegate to panel for navigation and search
				m.columnsPanel.HandleKeyPress(msg)
			}
		}
		// Projects mode handling
		if m.mode == "projects" {
			switch key {
			case "enter":
				if selected := m.projectsPanel.GetSelectedItem(); selected != nil {
					if pItem, ok := selected.(*ProjectListItem); ok {
						m.filterTablesByProject(pItem.Name)
						m.mode = "tables"
					}
				}
				return m, nil
			case "esc", "escape":
				m.mode = "tables"
				return m, nil
			default:
				m.projectsPanel.HandleKeyPress(msg)
			}
		}

		// Graphs mode handling
		if m.mode == "graphs" {
			switch key {
			case "enter":
				if selected := m.graphsPanel.GetSelectedItem(); selected != nil {
					if gi, ok := selected.(*GraphListItem); ok {
						m.output = m.renderGraphTree(gi.RootName)
						m.showDetails = true
						m.detailsMode = "show"
					}
				}
				return m, nil
			case "esc", "escape":
				m.mode = "tables"
				return m, nil
			default:
				m.graphsPanel.HandleKeyPress(msg)
			}
		}
	}

	return m, nil
}

// loadColumnsForTable populates the columns panel with columns from the given table
func (m *GraphModel) loadColumnsForTable(table *graph.TableVertex) {
	columnItems := make([]tui.ListItem, len(table.Columns))
	for i, col := range table.Columns {
		columnItems[i] = &ColumnListItem{
			Column: col,
			Index:  i + 1, // Display from 1
		}
	}
	m.columnsPanel.SetItems(columnItems)
	m.currentTable = table
}

// enterDownstreamMode replaces the columns panel with a level-based downstream view
func (m *GraphModel) enterDownstreamMode(start *graph.Column) {
	if start == nil {
		return
	}
	// Initialize with depth=1 children of start
	items := make([]tui.ListItem, 0)
	// level 1
	seen := make(map[*graph.Column]bool)
	for _, e := range start.Outgoing {
		if dst := e.DestinationColumn(); dst != nil && !seen[dst] {
			seen[dst] = true
			items = append(items, &DownstreamItem{Table: dst.Table.Name, Column: dst.Name, ColPtr: dst, Depth: 0, Expanded: false})
		}
	}
	if len(items) == 0 {
		items = append(items, &TextListItem{Text: "No downstreams."})
	}
	m.columnsPanel.SetItems(items)
	m.columnsPanel.SetSize(m.width, m.height)
	// showDetails stays false; this replaces columns view with downstream list
}

// expandDownstreamAt inserts children of the downstream item at idx and preserves selection
func (m *GraphModel) expandDownstreamAt(idx int) {
	items := m.columnsPanel.GetActiveItems()
	if idx < 0 || idx >= len(items) {
		return
	}
	di, ok := items[idx].(*DownstreamItem)
	if !ok || di.ColPtr == nil {
		return
	}
	if di.Expanded {
		return
	}
	// build children
	children := make([]tui.ListItem, 0)
	seen := make(map[*graph.Column]bool)
	for _, e := range di.ColPtr.Outgoing {
		if dst := e.DestinationColumn(); dst != nil && !seen[dst] {
			seen[dst] = true
			children = append(children, &DownstreamItem{Table: dst.Table.Name, Column: dst.Name, ColPtr: dst, Depth: di.Depth + 1, Expanded: false})
		}
	}
	if len(children) == 0 {
		return
	}
	newItems := make([]tui.ListItem, 0, len(items)+len(children))
	newItems = append(newItems, items[:idx+1]...)
	newItems = append(newItems, children...)
	if idx+1 < len(items) {
		newItems = append(newItems, items[idx+1:]...)
	}
	// mark parent expanded
	if idx < len(newItems) {
		if parent, ok2 := newItems[idx].(*DownstreamItem); ok2 {
			parent.Expanded = true
		}
	}
	m.columnsPanel.SetItems(newItems)
	m.columnsPanel.SetSelectedIndex(idx)
}

// collapseDownstreamAt removes contiguous children with greater depth after idx and preserves selection
func (m *GraphModel) collapseDownstreamAt(idx int) {
	items := m.columnsPanel.GetActiveItems()
	if idx < 0 || idx >= len(items) {
		return
	}
	di, ok := items[idx].(*DownstreamItem)
	if !ok {
		return
	}
	end := idx + 1
	for end < len(items) {
		if child, ok := items[end].(*DownstreamItem); ok {
			if child.Depth > di.Depth {
				end++
				continue
			}
		}
		break
	}
	newItems := append(items[:idx+1], items[end:]...)
	// ensure parent expanded flag cleared
	if idx < len(newItems) {
		if parent, ok2 := newItems[idx].(*DownstreamItem); ok2 {
			parent.Expanded = false
		}
	}
	m.columnsPanel.SetItems(newItems)
	m.columnsPanel.SetSelectedIndex(idx)
}

// populateGraphs builds a list of graph roots and counts of chains per root
func (m *GraphModel) populateGraphs() {
	// For simplicity, treat every table that has no incoming edges (in-degree 0)
	// as a potential root. Count chains by tracing outgoing lineage from each column
	roots := make(map[string]int)

	for _, t := range m.tables {
		if t.InDegree() == 0 {
			// count distinct chains starting from this table by counting outgoing edges
			count := 0
			maxLen := 0
			for _, c := range t.Columns {
				if len(c.Outgoing) > 0 {
					count++
				}

				// compute max chain length starting from this column
				var dfs func(col *graph.Column, visited map[*graph.Column]bool) int
				dfs = func(col *graph.Column, visited map[*graph.Column]bool) int {
					if col == nil {
						return 0
					}
					if visited[col] {
						return 0
					}
					visited[col] = true
					maxDepth := 0
					for _, e := range col.Outgoing {
						if dst := e.DestinationColumn(); dst != nil {
							d := 1 + dfs(dst, visited)
							if d > maxDepth {
								maxDepth = d
							}
						}
					}
					visited[col] = false
					return maxDepth
				}

				depth := dfs(c, make(map[*graph.Column]bool))
				if depth > maxLen {
					maxLen = depth
				}
			}
			// store combined info as count; we'll keep roots map for counts but record maxlen separately
			roots[t.Name] = count
			// attach maxlen via separate map keyed by name using namesMaxLen local var
			_ = maxLen
			// store in a map by name; we'll build items below and include maxlen
			// use a temporary map
			if m != nil { /* noop to keep go vet quiet */
			}
			// store maxlen in a parallel map
			// we'll create namesMaxLen after roots are collected
			_ = 0
		}
	}
	// Recompute with max length tracking: we need to re-run to capture maxLens cleanly
	names := make([]string, 0, len(roots))
	items := make([]tui.ListItem, 0, len(roots))
	// we'll compute maxlen per root now
	for n := range roots {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if roots[names[i]] == roots[names[j]] {
			return names[i] < names[j]
		}
		return roots[names[i]] > roots[names[j]]
	})
	for _, n := range names {
		// find the table again
		var tv *graph.TableVertex
		for _, t := range m.tables {
			if t.Name == n {
				tv = t
				break
			}
		}
		maxLen := 0
		if tv != nil {
			for _, c := range tv.Columns {
				var dfs func(col *graph.Column, visited map[*graph.Column]bool) int
				dfs = func(col *graph.Column, visited map[*graph.Column]bool) int {
					if col == nil {
						return 0
					}
					if visited[col] {
						return 0
					}
					visited[col] = true
					maxDepth := 0
					for _, e := range col.Outgoing {
						if dst := e.DestinationColumn(); dst != nil {
							d := 1 + dfs(dst, visited)
							if d > maxDepth {
								maxDepth = d
							}
						}
					}
					visited[col] = false
					return maxDepth
				}
				depth := dfs(c, make(map[*graph.Column]bool))
				if depth > maxLen {
					maxLen = depth
				}
			}
		}
		items = append(items, &GraphListItem{RootName: n, Count: roots[n], MaxLen: maxLen})
	}
	m.graphsPanel.SetItems(items)
	m.graphsPanel.SetSize(m.width, m.height)
}

// renderGraphTree renders a simple tree starting from a root table name
func (m *GraphModel) renderGraphTree(root string) string {
	var b strings.Builder
	// find table vertex
	var tv *graph.TableVertex
	for _, t := range m.tables {
		if t.Name == root {
			tv = t
			break
		}
	}
	if tv == nil {
		return "Graph root not found."
	}

	// Breadth-first-ish: show table then one level of children per column
	b.WriteString(fmt.Sprintf("Root: %s\n", tv.Name))
	// for each column show outgoing destinations grouped by table
	for _, c := range tv.Columns {
		outs := make([]*graph.Column, 0, len(c.Outgoing))
		for _, e := range c.Outgoing {
			if dst := e.DestinationColumn(); dst != nil {
				outs = append(outs, dst)
			}
		}
		if len(outs) == 0 {
			continue
		}
		b.WriteString(fmt.Sprintf("- %s\n", c.Name))
		// group by table
		byTable := make(map[string][]string)
		for _, d := range outs {
			if d == nil || d.Table == nil {
				continue
			}
			byTable[d.Table.Name] = append(byTable[d.Table.Name], d.Name)
		}
		// sort tables
		tnames := make([]string, 0, len(byTable))
		for tn := range byTable {
			tnames = append(tnames, tn)
		}
		sort.Strings(tnames)
		for _, tn := range tnames {
			b.WriteString(fmt.Sprintf("  -> %s\n", tn))
			cols := byTable[tn]
			sort.Strings(cols)
			for _, cn := range cols {
				b.WriteString(fmt.Sprintf("     - %s\n", cn))
			}
		}
	}
	return b.String()
}

// populateProjects collects unique project prefixes and populates the projectsPanel
func (m *GraphModel) populateProjects() {
	set := make(map[string]bool)
	for _, t := range m.tables {
		parts := strings.Split(t.Name, ".")
		if len(parts) >= 2 {
			set[parts[0]] = true
		}
	}
	// sort projects for stable order
	// simple insertion sort via strings order
	// convert to []string and sort
	// use standard library sort
	// (import already present at top)
	// Build string slice
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	// sort
	sort.Strings(names)
	projects := make([]tui.ListItem, 0, len(names))
	for _, n := range names {
		projects = append(projects, &ProjectListItem{Name: n})
	}
	m.projectsPanel.SetItems(projects)
	m.projectsPanel.SetSize(m.width, m.height)
}

// filterTablesByProject filters m.tables by project prefix and updates tablesPanel
func (m *GraphModel) filterTablesByProject(project string) {
	filtered := make([]tui.ListItem, 0)
	maxProjectLen := 7
	for _, t := range m.tables {
		parts := strings.Split(t.Name, ".")
		if len(parts) >= 2 && parts[0] == project {
			filtered = append(filtered, &TableListItem{Table: t, MaxProjectLen: maxProjectLen, NameSpacing: 80})
			if len(parts[0]) > maxProjectLen {
				maxProjectLen = len(parts[0])
			}
		}
	}
	m.tablesPanel.SetItems(filtered)
	m.activeProject = project
}

// buildTableItems converts a slice of TableVertex into tui.ListItem slice
func buildTableItems(tables []*graph.TableVertex) []tui.ListItem {
	items := make([]tui.ListItem, len(tables))
	maxProjectLen := 7
	for _, t := range tables {
		parts := strings.Split(t.Name, ".")
		if len(parts) >= 1 && len(parts[0]) > maxProjectLen {
			maxProjectLen = len(parts[0])
		}
	}
	for i, t := range tables {
		items[i] = &TableListItem{Table: t, MaxProjectLen: maxProjectLen, NameSpacing: 80}
	}
	return items
}

func (m *GraphModel) View() string {
	if len(m.tables) == 0 {
		return "No tables found in graph. Press q to quit."
	}

	var view strings.Builder

	// Render header
	view.WriteString(m.renderHeader())

	// Render shortcuts
	view.WriteString(m.renderShortcuts())

	// Render main content
	if m.showDetails {
		view.WriteString(m.renderSplitView())
	} else {
		view.WriteString(m.renderMainView())
	}

	// Render status bar
	view.WriteString(m.renderStatusBar())

	// Render command prompt if active
	if m.commandMode {
		view.WriteString(m.renderCommandPrompt())
	}

	return view.String()
}

func (m *GraphModel) renderHeader() string {
	var left, right strings.Builder

	// Left side: context
	left.WriteString("Context: opms\n")
	left.WriteString("User:    dev\n")
	left.WriteString("Graph Rev: 1.0\n")

	// Right side: shortcuts (simplified for now)
	if m.mode == "tables" {
		right.WriteString("<Enter> select\n")
		right.WriteString("<q> quit\n")
	} else {
		right.WriteString("<Esc> back\n")
		right.WriteString("<s> show\n")
	}

	// Combine with padding
	leftLines := strings.Split(left.String(), "\n")
	rightLines := strings.Split(right.String(), "\n")
	maxLines := len(leftLines)
	if len(rightLines) > maxLines {
		maxLines = len(rightLines)
	}

	var header strings.Builder
	for i := 0; i < maxLines; i++ {
		leftLine := ""
		if i < len(leftLines) {
			leftLine = leftLines[i]
		}
		rightLine := ""
		if i < len(rightLines) {
			rightLine = rightLines[i]
		}
		padding := m.width - len(leftLine) - len(rightLine)
		if padding < 1 {
			padding = 1
		}
		header.WriteString(leftLine + strings.Repeat(" ", padding) + rightLine + "\n")
	}

	return header.String()
}

func (m *GraphModel) renderShortcuts() string {
	if m.mode == "tables" {
		if m.tablesPanel.IsSearching() {
			return "<↑/↓> move   <Esc> clear search   <Backspace> delete char   <Type> to refine   <q> quit\n"
		}
		return "<↑/↓> move   <Shift+↑/↓> page   </> or <Type> search   <?>  Help   <q> quit\n"
	}
	// columns mode
	return "<Esc> back   <↑/↓> move   <Shift+↑/↓> page   <s> show   <p> pred   <x> succ   <d> down   <u> up   <q> quit\n"
}

func (m *GraphModel) renderMainView() string {
	if m.mode == "tables" {
		return m.tablesPanel.Render()
	}
	if m.mode == "columns" {
		return m.columnsPanel.Render()
	}
	if m.mode == "projects" {
		return m.projectsPanel.Render()
	}
	if m.mode == "graphs" {
		if !m.graphsInitialized {
			// simple centered loading message
			msg := "Loading graphs..."
			if m.width <= len(msg) {
				return msg + "\n"
			}
			pad := (m.width - len(msg)) / 2
			return strings.Repeat(" ", pad) + msg + "\n"
		}
		return m.graphsPanel.Render()
	}
	return ""
}

func (m *GraphModel) renderSplitView() string {
	var view strings.Builder

	if m.splitPercent < 10 {
		m.splitPercent = 10
	}
	if m.splitPercent > 90 {
		m.splitPercent = 90
	}
	leftWidth := m.width * m.splitPercent / 100
	rightWidth := m.width - leftWidth - 3 // 3 for separator

	// When viewing columns with details, give the left (columns) panel more room
	// to avoid truncation. Ensure the right panel keeps a reasonable minimum width.
	if m.mode == "columns" && m.showDetails {
		// Prefer at least 70% for the left panel when details are visible
		preferredLeft := m.width * 70 / 100
		if leftWidth < preferredLeft {
			leftWidth = preferredLeft
		}
		// Ensure right side keeps at least 20 cols (or 10% if smaller)
		minRight := 20
		if m.width/10 > minRight {
			minRight = m.width / 10
		}
		if m.width-leftWidth-3 < minRight {
			leftWidth = m.width - minRight - 3
			if leftWidth < 10 {
				leftWidth = 10
			}
		}
		rightWidth = m.width - leftWidth - 3
	}

	// Get left and right content
	var leftLines, rightLines []string

	if m.mode == "columns" {
		// ensure left panel renders to the split width so borders and padding align
		m.columnsPanel.SetSize(leftWidth, m.height)
		leftContent := m.columnsPanel.Render()
		leftLines = strings.Split(leftContent, "\n")
		rightLines = m.getDetailsLines(rightWidth)
	} else if m.mode == "projects" {
		m.projectsPanel.SetSize(leftWidth, m.height)
		leftContent := m.projectsPanel.Render()
		leftLines = strings.Split(leftContent, "\n")
		rightLines = []string{}
	} else if m.mode == "graphs" {
		m.graphsPanel.SetSize(leftWidth, m.height)
		leftContent := m.graphsPanel.Render()
		leftLines = strings.Split(leftContent, "\n")
		rightLines = []string{}
	} else {
		m.tablesPanel.SetSize(leftWidth, m.height)
		leftContent := m.tablesPanel.Render()
		leftLines = strings.Split(leftContent, "\n")
		rightLines = []string{}
	}

	// Remove empty trailing lines
	for len(leftLines) > 0 && leftLines[len(leftLines)-1] == "" {
		leftLines = leftLines[:len(leftLines)-1]
	}

	// Remove scroll indicators from left panel in split view
	filtered := make([]string, 0, len(leftLines))
	for _, line := range leftLines {
		if !strings.HasPrefix(line, "  ▲") && !strings.HasPrefix(line, "  ▼") {
			filtered = append(filtered, line)
		}
	}
	leftLines = filtered

	// Helper to pad a string to exact width
	padToWidth := func(s string, w int) string {
		if len(s) >= w {
			return s[:w]
		}
		return s + strings.Repeat(" ", w-len(s))
	}

	// Merge left and right with separator
	maxLines := len(leftLines)
	if len(rightLines) > maxLines {
		maxLines = len(rightLines)
	}

	for i := 0; i < maxLines; i++ {
		// Left side
		leftLine := ""
		if i < len(leftLines) {
			leftLine = leftLines[i]
		}
		view.WriteString(padToWidth(leftLine, leftWidth))

		// Separator
		view.WriteString(" │ ")

		// Right side
		if i < len(rightLines) {
			view.WriteString(rightLines[i])
		}

		view.WriteString("\n")
	}

	return view.String()
}

func (m *GraphModel) getDetailsLines(width int) []string {
	var lines []string

	pad := func(s string, w int) string {
		if len(s) >= w {
			return s[:w]
		}
		return s + strings.Repeat(" ", w-len(s))
	}

	// Title based on details mode
	title := "Details"
	switch m.detailsMode {
	case "show":
		title = "Column Details"
	case "upstream":
		title = "Upstream Lineage"
	case "downstream":
		title = "Downstream Lineage"
	case "predecessor":
		title = "Predecessors"
	case "successor":
		title = "Successors"
	}

	lines = append(lines, pad(title, width))
	lines = append(lines, strings.Repeat("─", width))

	if m.output != "" {
		outputLines := strings.Split(m.output, "\n")
		for _, line := range outputLines {
			lines = append(lines, pad(line, width))
		}
	} else {
		lines = append(lines, pad("No data", width))
	}

	return lines
}

func (m *GraphModel) renderStatusBar() string {
	bar := fmt.Sprintf("  <%s>", m.mode)
	if m.activeProject != "" {
		bar += fmt.Sprintf("   Filter: project=%s", m.activeProject)
	}
	if m.commandMode {
		// show ':' prompt when waiting for command
		bar += "   :"
	}
	return bar + "\n"
}

func (m *GraphModel) renderCommandPrompt() string {
	prompt := ":" + m.commandBuffer
	// center the prompt within the width
	if m.width <= len(prompt) {
		return prompt + "\n"
	}
	pad := (m.width - len(prompt)) / 2
	return strings.Repeat(" ", pad) + prompt + "\n"
}

// Column lineage methods
func (m *GraphModel) showColumn() string {
	if selectedItem := m.columnsPanel.GetSelectedItem(); selectedItem != nil {
		if colItem, ok := selectedItem.(*ColumnListItem); ok {
			col := colItem.Column
			return fmt.Sprintf("Column: %s\nType: %s\nDescription: %s\nIncoming: %d\nOutgoing: %d",
				col.Name, col.Type, col.Description, len(col.Incoming), len(col.Outgoing))
		}
	}
	return "Invalid column selection."
}

func (m *GraphModel) predecessorColumn() string {
	if selectedItem := m.columnsPanel.GetSelectedItem(); selectedItem != nil {
		if colItem, ok := selectedItem.(*ColumnListItem); ok {
			col := colItem.Column
			var out string
			for _, e := range col.Incoming {
				if src := e.SourceColumn(); src != nil {
					out += fmt.Sprintf("%s.%s\n", src.Table.Name, src.Name)
				}
			}
			if out == "" {
				out = "No predecessors."
			}
			return out
		}
	}
	return "Invalid column selection."
}

func (m *GraphModel) successorColumn() string {
	if selectedItem := m.columnsPanel.GetSelectedItem(); selectedItem != nil {
		if colItem, ok := selectedItem.(*ColumnListItem); ok {
			col := colItem.Column
			// Group destination columns by destination table
			byTable := make(map[string][]string)
			for _, e := range col.Outgoing {
				if dst := e.DestinationColumn(); dst != nil {
					tbl := dst.Table.Name
					byTable[tbl] = append(byTable[tbl], dst.Name)
				}
			}

			if len(byTable) == 0 {
				return "No successors."
			}

			// Sort table names for deterministic output
			tblNames := make([]string, 0, len(byTable))
			for tn := range byTable {
				tblNames = append(tblNames, tn)
			}
			sort.Strings(tblNames)

			var out strings.Builder
			for _, tn := range tblNames {
				cols := byTable[tn]
				sort.Strings(cols)
				out.WriteString(fmt.Sprintf("%s:\n", tn))
				for _, cn := range cols {
					out.WriteString(fmt.Sprintf("  - %s\n", cn))
				}
			}
			return out.String()
		}
	}
	return "Invalid column selection."
}

func (m *GraphModel) downstreamColumn() string {
	if selectedItem := m.columnsPanel.GetSelectedItem(); selectedItem != nil {
		if colItem, ok := selectedItem.(*ColumnListItem); ok {
			col := colItem.Column
			type colLevel struct {
				Col   *graph.Column
				Level int
			}
			visited := make(map[*graph.Column]bool)
			queue := []colLevel{{Col: col, Level: 1}}
			var out string
			for len(queue) > 0 {
				curr := queue[0]
				queue = queue[1:]
				if visited[curr.Col] {
					continue
				}
				visited[curr.Col] = true
				out += fmt.Sprintf("Level %d: %s.%s\n", curr.Level, curr.Col.Table.Name, curr.Col.Name)
				for _, e := range curr.Col.Outgoing {
					if dst := e.DestinationColumn(); dst != nil && !visited[dst] {
						queue = append(queue, colLevel{Col: dst, Level: curr.Level + 1})
					}
				}
			}
			if out == "" {
				out = "No downstream lineage."
			}
			return out
		}
	}
	return "Invalid column selection."
}

func (m *GraphModel) upstreamColumn() string {
	if selectedItem := m.columnsPanel.GetSelectedItem(); selectedItem != nil {
		if colItem, ok := selectedItem.(*ColumnListItem); ok {
			col := colItem.Column
			type colLevel struct {
				Col   *graph.Column
				Level int
			}
			visited := make(map[*graph.Column]bool)
			queue := []colLevel{{Col: col, Level: 1}}
			var out string
			for len(queue) > 0 {
				curr := queue[0]
				queue = queue[1:]
				if visited[curr.Col] {
					continue
				}
				visited[curr.Col] = true
				out += fmt.Sprintf("Level %d: %s.%s\n", curr.Level, curr.Col.Table.Name, curr.Col.Name)
				for _, e := range curr.Col.Incoming {
					if src := e.SourceColumn(); src != nil && !visited[src] {
						queue = append(queue, colLevel{Col: src, Level: curr.Level + 1})
					}
				}
			}
			if out == "" {
				out = "No upstream lineage."
			}
			return out
		}
	}
	return "Invalid column selection."
}

func RunGraphTUI(g *graph.Graph) error {
	model := NewGraphModel(g)
	p := tea.NewProgram(model, tea.WithAltScreen())
	_, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		return err
	}
	return nil
}
