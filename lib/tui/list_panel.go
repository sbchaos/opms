package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// ListItem represents an item that can be displayed in a list panel
type ListItem interface {
	// GetDisplayLine returns the formatted display line for the item
	GetDisplayLine(width int, selected bool) string
	// MatchesSearch returns true if the item matches the search query
	MatchesSearch(query string) bool
}

// ListPanelConfig holds configuration for the list panel
type ListPanelConfig struct {
	Title            string                           // Title shown in the border
	TitleFormatter   func(filtered, total int) string // Custom title formatter
	HeaderLine       string                           // Header line to show below the border
	EmptyMessage     string                           // Message to show when list is empty
	NoResultsMessage func(query string) string        // Message when search has no results
	Width            int                              // Panel width
	Height           int                              // Panel height
	MaxVisibleRows   int                              // Maximum visible rows (calculated from height)
}

// ListPanel is a reusable panel component for displaying scrollable, searchable lists
type ListPanel struct {
	config        ListPanelConfig
	items         []ListItem // All items
	filteredItems []ListItem // Filtered items based on search
	cursor        int        // Selected item index
	scrollOffset  int        // Scroll offset for pagination
	searchQuery   string     // Current search query
	searchActive  bool       // whether search mode is active (requires '/' to start)
}

// sanitizeInput attempts to clean pasted input from bracketed-paste markers
// and surrounding brackets so searches match expected names.
func sanitizeInput(s string) string {
	// Trim common bracketed paste escape markers
	s = strings.ReplaceAll(s, "\x1b[200~", "")
	s = strings.ReplaceAll(s, "\x1b[201~", "")
	s = strings.TrimSpace(s)
	// If the paste is wrapped in square brackets e.g. [content], strip them
	if len(s) >= 2 && s[0] == '[' && s[len(s)-1] == ']' {
		s = s[1 : len(s)-1]
	}
	// Remove any remaining control characters
	runes := make([]rune, 0, len(s))
	for _, r := range s {
		if r >= 32 && r != '\r' && r != '\n' && r != '\t' {
			runes = append(runes, r)
		}
	}
	return string(runes)
}

// NewListPanel creates a new list panel with the given configuration
func NewListPanel(config ListPanelConfig) *ListPanel {
	return &ListPanel{
		config:        config,
		items:         []ListItem{},
		filteredItems: nil,
		cursor:        0,
		scrollOffset:  0,
		searchQuery:   "",
		searchActive:  false,
	}
}

// SetItems updates the items in the panel
func (p *ListPanel) SetItems(items []ListItem) {
	p.items = items
	p.filteredItems = nil
	p.cursor = 0
	p.scrollOffset = 0
	p.searchQuery = ""
	p.searchActive = false
}

// GetActiveItems returns either filtered items or all items
func (p *ListPanel) GetActiveItems() []ListItem {
	if p.filteredItems != nil {
		return p.filteredItems
	}
	return p.items
}

// GetSelectedItem returns the currently selected item, or nil if none
func (p *ListPanel) GetSelectedItem() ListItem {
	items := p.GetActiveItems()
	if p.cursor >= 0 && p.cursor < len(items) {
		return items[p.cursor]
	}
	return nil
}

// GetSelectedIndex returns the index of the selected item in the active list
func (p *ListPanel) GetSelectedIndex() int {
	return p.cursor
}

// GetSearchQuery returns the current search query
func (p *ListPanel) GetSearchQuery() string {
	return p.searchQuery
}

// IsSearching returns true if a search is active
func (p *ListPanel) IsSearching() bool {
	return p.searchActive
}

// SetSize updates the panel dimensions
func (p *ListPanel) SetSize(width, height int) {
	p.config.Width = width
	p.config.Height = height
	p.config.MaxVisibleRows = height - 10
	if p.config.MaxVisibleRows < 5 {
		p.config.MaxVisibleRows = 5
	}
}

// HandleKeyPress processes keyboard input for the panel
func (p *ListPanel) HandleKeyPress(msg tea.KeyMsg) tea.Cmd {
	items := p.GetActiveItems()
	key := msg.String()

	// Search handling (explicit mode)
	if key == "/" {
		p.searchActive = true
		p.searchQuery = ""
		p.applySearch()
		p.cursor = 0
		p.scrollOffset = 0
		return nil
	}

	// If search is active, handle ESC/backspace/typing/paste
	if p.searchActive {
		if key == "esc" {
			p.searchActive = false
			p.searchQuery = ""
			p.filteredItems = nil
			p.cursor = 0
			p.scrollOffset = 0
			return nil
		}
		// If backspace and query non-empty, remove last char. If query empty, ignore backspace.
		if key == "backspace" {
			if p.searchQuery != "" {
				p.searchQuery = p.searchQuery[:len(p.searchQuery)-1]
				p.applySearch()
				p.cursor = 0
				p.scrollOffset = 0
			}
			return nil
		}
	}

	// If key is printable characters (could be a paste: multiple characters), append to search
	// Define known control key names (these should not be treated as printable input)
	controlKeys := map[string]bool{
		"up": true, "down": true, "left": true, "right": true,
		"enter": true, "tab": true, "esc": true, "escape": true,
		"backspace": true, "delete": true, "shift+up": true, "shift+down": true,
	}

	// isPrintable returns true for real typing/paste input and false for named control keys.
	isPrintable := func(s string) bool {
		if s == "" {
			return false
		}
		// Reject known control key names
		if controlKeys[s] {
			return false
		}
		// Allow single-character printable runes (common typing)
		if len(s) == 1 {
			r := []rune(s)[0]
			return r >= 32 && r != '\t' && r != '\n' && r != '\r'
		}
		// For multi-character input (paste), accept it unless it's a control key name
		return true
	}

	if isPrintable(key) {
		// only accept printable input when search is active
		if p.searchActive {
			// sanitize multi-char pastes that may include bracket markers
			add := key
			if len(key) > 1 {
				add = sanitizeInput(key)
			}
			if add != "" {
				p.searchQuery += add
				p.applySearch()
				p.cursor = 0
				p.scrollOffset = 0
			}
			return nil
		}
		// otherwise fallthrough to navigation handling
	}

	// Navigation
	switch key {
	case "up", "k":
		if p.cursor > 0 {
			p.cursor--
			if p.cursor < p.scrollOffset {
				p.scrollOffset = p.cursor
			}
		}
	case "down", "j":
		if p.cursor < len(items)-1 {
			p.cursor++
			if p.cursor >= p.scrollOffset+p.config.MaxVisibleRows {
				p.scrollOffset++
			}
		}
	case "shift+up":
		p.cursor -= p.config.MaxVisibleRows
		if p.cursor < 0 {
			p.cursor = 0
		}
		p.scrollOffset = p.cursor
	case "shift+down":
		p.cursor += p.config.MaxVisibleRows
		if p.cursor >= len(items) {
			p.cursor = len(items) - 1
		}
		p.scrollOffset = p.cursor - p.config.MaxVisibleRows + 1
		if p.scrollOffset < 0 {
			p.scrollOffset = 0
		}
	}

	return nil
}

// applySearch filters items based on the search query
func (p *ListPanel) applySearch() {
	if p.searchQuery == "" {
		p.filteredItems = nil
		return
	}

	query := strings.ToLower(p.searchQuery)
	filtered := make([]ListItem, 0)
	for _, item := range p.items {
		if item.MatchesSearch(query) {
			filtered = append(filtered, item)
		}
	}
	p.filteredItems = filtered
}

// Render renders the panel to a string
func (p *ListPanel) Render() string {
	items := p.GetActiveItems()
	width := p.config.Width

	// Ensure minimum width to avoid negative values
	if width < 20 {
		width = 20
	}

	var view strings.Builder

	pad := func(s string, w int) string {
		if w < 0 {
			w = 0
		}
		if len(s) >= w {
			if w == 0 {
				return ""
			}
			return s[:w]
		}
		return s + strings.Repeat(" ", w-len(s))
	}

	// Calculate scroll bounds
	startIdx := p.scrollOffset
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx > len(items)-1 && len(items) > 0 {
		startIdx = len(items) - 1
	}
	if startIdx < 0 {
		startIdx = 0
	}

	endIdx := startIdx + p.config.MaxVisibleRows
	if endIdx > len(items) {
		endIdx = len(items)
	}

	// Top border with title
	title := ""
	if p.config.TitleFormatter != nil {
		title = p.config.TitleFormatter(len(items), len(p.items))
	} else if p.searchQuery != "" || p.filteredItems != nil {
		title = fmt.Sprintf(" %s(filtered)[%d/%d] ", strings.TrimSpace(p.config.Title), len(items), len(p.items))
	} else {
		title = fmt.Sprintf(" %s[%d] ", strings.TrimSpace(p.config.Title), len(items))
	}

	borderLen := width - len(title) - 2
	if borderLen < 0 {
		borderLen = 0
	}
	leftBorder := borderLen / 2
	rightBorder := borderLen - leftBorder
	view.WriteString("┌" + strings.Repeat("─", leftBorder) + title + strings.Repeat("─", rightBorder) + "┐\n")

	// Header line
	if p.config.HeaderLine != "" {
		view.WriteString("│ " + pad(p.config.HeaderLine, width-4) + " │\n")
	}

	// Render items or empty message
	if len(items) == 0 {
		emptyMsg := p.config.EmptyMessage
		if p.searchQuery != "" && p.config.NoResultsMessage != nil {
			emptyMsg = p.config.NoResultsMessage(p.searchQuery)
		}
		// Add empty rows to maintain box height
		for i := 0; i < p.config.MaxVisibleRows; i++ {
			if i == p.config.MaxVisibleRows/2 {
				view.WriteString("│ " + pad(emptyMsg, width-4) + " │\n")
			} else {
				view.WriteString("│ " + pad("", width-4) + " │\n")
			}
		}
	} else {
		// Render visible items
		for i := startIdx; i < endIdx; i++ {
			selected := (i == p.cursor)
			line := items[i].GetDisplayLine(width-4, selected)
			view.WriteString("│ " + pad(line, width-4) + " │\n")
		}
	}

	// Bottom border
	bottomBorderWidth := width - 2
	if bottomBorderWidth < 0 {
		bottomBorderWidth = 0
	}
	view.WriteString("└" + strings.Repeat("─", bottomBorderWidth) + "┘\n")

	// Scroll indicators
	if startIdx > 0 {
		indicator := fmt.Sprintf("  ▲ %d more above...", startIdx)
		view.WriteString(pad(indicator, width) + "\n")
	}
	if endIdx < len(items) {
		indicator := fmt.Sprintf("  ▼ %d more below...", len(items)-endIdx)
		view.WriteString(pad(indicator, width) + "\n")
	}

	// Search query display (use '|' marker to avoid confusion with underscores in names)
	if p.searchActive {
		view.WriteString("\n")
		searchLine := fmt.Sprintf("Search: %s|", p.searchQuery)
		view.WriteString(pad(searchLine, width))
		view.WriteString("\n")
		if len(items) == 0 {
			view.WriteString(pad("Press ESC to exit search or type to refine.", width))
			view.WriteString("\n")
		}
	}

	return view.String()
}

// GetShortcuts returns the keyboard shortcuts for the current state
func (p *ListPanel) GetShortcuts() string {
	if p.searchActive {
		return "<↑/↓> move   <Esc> exit search   <Backspace> delete char   <Type> to refine"
	}
	return "<↑/↓> move   <Shift+↑/↓> page   </> start search"
}

// SetTitleFormatter allows changing the title formatter at runtime.
func (p *ListPanel) SetTitleFormatter(fn func(filtered, total int) string) {
	p.config.TitleFormatter = fn
}

// SetSelectedIndex sets the selection cursor to the given index within the active list
func (p *ListPanel) SetSelectedIndex(idx int) {
	items := p.GetActiveItems()
	if len(items) == 0 {
		p.cursor = 0
		p.scrollOffset = 0
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	p.cursor = idx
	// ensure cursor visible
	if p.cursor < p.scrollOffset {
		p.scrollOffset = p.cursor
	}
	if p.cursor >= p.scrollOffset+p.config.MaxVisibleRows {
		p.scrollOffset = p.cursor - p.config.MaxVisibleRows + 1
		if p.scrollOffset < 0 {
			p.scrollOffset = 0
		}
	}
}
