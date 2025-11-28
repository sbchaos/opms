# TUI Components

This package provides reusable TUI (Text User Interface) components for building interactive command-line interfaces using Bubble Tea.

## Components

### ListPanel

A reusable panel component for displaying scrollable, searchable lists with k9s-style aesthetics.

#### Features
- **Scrolling**: Smooth line-by-line and page navigation
- **Search**: Real-time inline search with visual feedback
- **Keyboard Navigation**: Arrow keys, page up/down, and search shortcuts
- **Customizable Display**: Configurable title, headers, messages
- **k9s-style UI**: Box-drawing characters and visual indicators

#### Usage

```go
import "github.com/sbchaos/opms/lib/tui"

// 1. Implement the ListItem interface for your data type
type MyItem struct {
    Name string
}

func (m *MyItem) GetDisplayLine(width int, selected bool) string {
    cursor := " "
    if selected {
        cursor = "●"
    }
    return fmt.Sprintf("%s %s", cursor, m.Name)
}

func (m *MyItem) MatchesSearch(query string) bool {
    return strings.Contains(strings.ToLower(m.Name), query)
}

// 2. Create a panel with configuration
panel := tui.NewListPanel(tui.ListPanelConfig{
    Title: "My Items",
    HeaderLine: "NAME          DETAILS",
    EmptyMessage: "No items found",
    NoResultsMessage: func(query string) string {
        return fmt.Sprintf("No items matching '%s'", query)
    },
})

// 3. Set items
items := []tui.ListItem{&MyItem{Name: "Item 1"}, &MyItem{Name: "Item 2"}}
panel.SetItems(items)

// 4. Handle keyboard input in your Bubble Tea Update method
panel.HandleKeyPress(msg)

// 5. Render the panel in your View method
content := panel.Render()

// 6. Get selected item
if item := panel.GetSelectedItem(); item != nil {
    myItem := item.(*MyItem)
    // Use myItem...
}
```

#### ListItem Interface

Your data types must implement this interface:

```go
type ListItem interface {
    // GetDisplayLine formats the item for display
    // width: available terminal width
    // selected: whether this item is currently selected
    GetDisplayLine(width int, selected bool) string
    
    // MatchesSearch checks if item matches search query
    // query: lowercase search string
    MatchesSearch(query string) bool
}
```

#### Configuration Options

```go
type ListPanelConfig struct {
    // Title for the panel (displayed in border)
    Title string
    
    // Optional: Custom title formatter
    // Receives (filtered count, total count)
    TitleFormatter func(int, int) string
    
    // Header line (displayed below title)
    HeaderLine string
    
    // Message when no items
    EmptyMessage string
    
    // Message when search has no results
    NoResultsMessage func(query string) string
    
    // Maximum visible rows (auto-calculated if 0)
    MaxVisibleRows int
}
```

#### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `Shift+↑` | Page up |
| `Shift+↓` | Page down |
| `/` or type | Start search |
| `Esc` | Clear search |
| `Backspace` | Delete search character |

#### Methods

```go
// SetItems replaces all items in the panel
SetItems(items []ListItem)

// HandleKeyPress processes keyboard input
HandleKeyPress(msg tea.KeyMsg)

// Render generates the visual output
Render() string

// GetSelectedItem returns the currently selected item
GetSelectedItem() ListItem

// IsSearching returns true if search is active
IsSearching() bool

// SetSize updates panel dimensions
SetSize(width, height int)
```

## Examples

See `cmd/optimus/graph/graph_tui.go` and `cmd/optimus/graph/list_items.go` for a complete example of using ListPanel to build a graph navigation TUI.

## Design Principles

1. **Reusability**: Generic interface allows any data type to be displayed
2. **Encapsulation**: Panel manages its own state (scroll, search, selection)
3. **Composability**: Panels can be combined in split views or tabs
4. **Consistency**: k9s-style aesthetics throughout

## Future Enhancements

Potential additions for the TUI package:
- `TreePanel`: Hierarchical data navigation
- `FormPanel`: Input forms with validation
- `TablePanel`: Multi-column sortable tables
- `SplitView`: Container for side-by-side panels
- `TabView`: Multi-tab container
