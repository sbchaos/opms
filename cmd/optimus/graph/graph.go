package graph

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/sbchaos/query/dialects/maxcompute"
	"github.com/sbchaos/query/lineage"

	"github.com/sbchaos/opms/cmd/optimus/internal/io"
	"github.com/sbchaos/opms/cmd/optimus/internal/job"
	"github.com/sbchaos/opms/cmd/optimus/internal/resource"
	"github.com/sbchaos/opms/lib/graph"

	"github.com/spf13/cobra"

	"github.com/sbchaos/opms/lib/config"
	"github.com/sbchaos/opms/lib/pool"
	"github.com/sbchaos/opms/lib/printers/table"
	"github.com/sbchaos/opms/lib/term"
)

type graphCommand struct {
	cfg *config.Config

	path string
}

func NewGraphCommand(cfg *config.Config) *cobra.Command {
	gc := &graphCommand{cfg: cfg}
	cmd := &cobra.Command{
		Use:     "graph",
		Short:   "Analyze table/column lineage as a graph",
		Example: "opms opt graph -p dir",
		RunE:    gc.RunE,
	}

	cmd.Flags().StringVarP(&gc.path, "path", "p", ".", "Path to dir jobs specs")

	// Add TUI subcommand
	tuiCmd := &cobra.Command{
		Use:   "tui",
		Short: "Interactive graph UI",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Get path from parent command
			path, _ := cmd.Flags().GetString("path")
			if path == "" {
				path = gc.path
			}
			g, err := prepareGraph(path)
			if err != nil {
				return err
			}

			fmt.Printf("Graph loaded with %d tables\n", g.TableCount())
			return RunGraphTUI(g)
		},
	}
	tuiCmd.Flags().StringVarP(&gc.path, "path", "p", ".", "Path to dir jobs specs")
	cmd.AddCommand(tuiCmd)
	return cmd
}

func (gc *graphCommand) RunE(_ *cobra.Command, _ []string) error {
	g, err := prepareGraph(gc.path)
	if err != nil {
		return err
	}

	fmt.Println("Generating analysis...")
	runGraphAnalysis(g)
	return nil
}

func prepareGraph(path string) (*graph.Graph, error) {
	jobsMap := make(map[string]job.YamlSpec)
	resourceMap := make(map[string]resource.YamlSpec)

	err := io.WalkSpecs(path, jobsMap, resourceMap)
	if err != nil {
		return nil, fmt.Errorf("unable to walk specs: %w", err)
	}

	fmt.Printf("Generated specs map: %d, %d\n", len(jobsMap), len(resourceMap))

	jobs := make(chan pool.Job[string], 20)
	outChan := pool.StartPool(5, jobs)

	g := graph.NewGraph()
	// fmt.Println("Populating graph...")
	go populateGraph(g, resourceMap, jobsMap, jobs)

	// fmt.Println("Generating lineage...")
	for out := range outChan {
		if out.Err != nil {
			fmt.Fprintf(os.Stderr, "Name: %s, Err: %s\n", out.Output, out.Err)
		}
	}
	// fmt.Println("Graph preparation completed.")
	return g, nil
}

func populateGraph(g *graph.Graph, resourceMap map[string]resource.YamlSpec, jobsMap map[string]job.YamlSpec, jobs chan pool.Job[string]) {
	dialect := maxcompute.NewDialect()
	// We'll collect names that should have their job SQL parsed (tables, views with inline queries)
	parseTargets := make([]string, 0)
	viewQueries := make(map[string]string)
	for _, resSpec := range resourceMap {
		// Accept tables, views and external_table resources
		if resSpec.Type != "table" && resSpec.Type != "view" && resSpec.Type != "external_table" {
			continue
		}
		switch resSpec.Type {
		case "table":
			table, err := resource.ConvertSpecTo[resource.Table](&resSpec)
			if err != nil {
				continue
			}
			tv := graph.NewTableVertex()
			table.Name = resSpec.Name
			tv.Name = resSpec.Name
			tv.Description = table.Description
			for _, f := range table.Schema {
				col := &graph.Column{
					Name:        f.Name,
					Type:        f.Type,
					Description: f.Description,
				}
				tv.AddColumn(col)
			}
			g.AddTable(tv.Name, tv)
			parseTargets = append(parseTargets, table.Name)

		case "external_table":
			ext, err := resource.ConvertSpecTo[resource.ExternalTable](&resSpec)
			if err != nil {
				continue
			}
			tv := graph.NewTableVertex()
			ext.Name = resSpec.Name
			tv.Name = resSpec.Name
			tv.Description = ext.Description
			for _, f := range ext.Schema {
				col := &graph.Column{
					Name:        f.Name,
					Type:        f.Type,
					Description: f.Description,
				}
				tv.AddColumn(col)
			}
			// External tables provide only schema from spec; do not schedule job parsing
			g.AddTable(tv.Name, tv)

		case "view":
			view, err := resource.ConvertSpecTo[resource.View](&resSpec)
			if err != nil {
				continue
			}
			tv := graph.NewTableVertex()
			view.Name = resSpec.Name
			tv.Name = resSpec.Name
			tv.Description = view.Description
			// View.Columns may only have names; create columns with unknown types
			for _, cname := range view.Columns {
				col := &graph.Column{Name: cname, Type: "", Description: ""}
				tv.AddColumn(col)
			}
			g.AddTable(tv.Name, tv)
			// If the view has an inline query, schedule it for parsing by the worker pool
			if strings.TrimSpace(view.ViewQuery) != "" {
				viewQueries[view.Name] = view.ViewQuery
				parseTargets = append(parseTargets, view.Name)
			}
		}
	}

	// Schedule job-based SQL parsing for parseTargets (tables and external tables)
	for _, fullName := range parseTargets {
		name := fullName // capture
		// If this name corresponds to a view with an inline query, capture its query
		query, hasViewQuery := viewQueries[name]
		jobs <- func() pool.JobResult[string] {
			// First, attempt to parse job assets if present
			if jobSpec, ok := jobsMap[name]; ok {
				for fname, path := range jobSpec.Asset {
					if !strings.HasSuffix(fname, ".sql") {
						continue
					}
					content, err2 := os.ReadFile(path)
					if err2 != nil {
						return pool.JobResult[string]{Err: fmt.Errorf("unable to read sql file %s: %w", path, err2)}
					}
					lin, err := lineage.FromSQL(name, string(content), dialect)
					if err != nil {
						continue
					}
					vTable := lin.GetLineage()
					if vTable == nil || len(vTable.Cols) == 0 {
						continue
					}
					processVTableWithLineage(g, lin, vTable, name)
				}
				return pool.JobResult[string]{Output: name, Err: nil}
			}

			// If no job assets but we have a view inline query, parse that
			if hasViewQuery {
				lin, err := lineage.FromSQL(name, query, dialect)
				if err != nil {
					return pool.JobResult[string]{Output: name, Err: nil}
				}
				vTable := lin.GetLineage()
				if vTable == nil || len(vTable.Cols) == 0 {
					return pool.JobResult[string]{Output: name, Err: nil}
				}
				processVTableWithLineage(g, lin, vTable, name)
				return pool.JobResult[string]{Output: name, Err: nil}
			}

			return pool.JobResult[string]{Err: nil}
		}
	}
	close(jobs)
}

func addColumnEdge(g *graph.Graph, c1 lineage.ColumnAttributes, name string) {
	s1 := strings.ReplaceAll(c1.SourceTable, "`", "")
	// fmt.Printf("Adding edge: %s.%s -> %s.%s\n", s1, c1.SourceColumn, name, c1.TargetColumn)
	// If this column represents a star expansion (SELECT src.*), map matching column names
	// from the source table to the destination table.
	if c1.IsStar {
		srcV := g.GetTable(s1)
		dstV := g.GetTable(name)
		if srcV == nil || dstV == nil {
			return
		}
		for _, sc := range srcV.Columns {
			if dstV.GetColumn(sc.Name) != nil {
				g.AddColumnEdge(s1, sc.Name, name, sc.Name)
			}
		}
		return
	}

	g.AddColumnEdge(s1, c1.SourceColumn, name, c1.TargetColumn)
}

// processVTableWithLineage processes columns returned by the lineage parser.
// If the parser provided context that allows expanding star (*) selections,
// use that to expand into concrete column mappings; otherwise, use the
// ColumnAttributes as-is and call addColumnEdge for each.
func processVTableWithLineage(g *graph.Graph, lin *lineage.Lineage, vTable *lineage.VTable, name string) {
	// If we have a SQL context, the lineage library may already have
	// expanded stars into concrete columns. We'll just iterate vTable.Cols
	// and apply addColumnEdge; the lineage library handles IsStar expansion
	// via its SQLContext when possible.
	for _, c1 := range vTable.Cols {
		if c1.IsStar {
			// Try to resolve source table from SQLContext if available
			if lin != nil && lin.GetSqlContext() != nil {
				ctx := lin.GetSqlContext()
				if tbl := ctx.GetTable(c1.SourceTable); tbl != nil {
					// expand columns from the resolved VTable
					for _, sc := range tbl.Cols {
						if sc.TargetColumn == "" {
							// default mapping: source->same name
							if g.GetTable(sc.SourceTable) != nil && g.GetTable(name) != nil {
								g.AddColumnEdge(sc.SourceTable, sc.SourceColumn, name, sc.SourceColumn)
							}
						} else {
							if g.GetTable(sc.SourceTable) != nil && g.GetTable(name) != nil {
								g.AddColumnEdge(sc.SourceTable, sc.TargetColumn, name, sc.TargetColumn)
							}
						}
					}
					continue
				}
			}
			// fallback: call addColumnEdge which handles IsStar by looking up
			// source/destination tables in the graph
			addColumnEdge(g, c1, name)
			continue
		}
		addColumnEdge(g, c1, name)
	}
}

func runGraphAnalysis(g *graph.Graph) {
	t := term.FromEnv(0, 0)
	size, _ := t.Size(120)
	printer := table.New(os.Stdout, t.IsTerminalOutput(), size)

	fmt.Printf("Graph built with %d\n", g.TableCount())
	fmt.Println("Enter commands:")
	fmt.Println("  show <table>")
	fmt.Println("  successor <table> <column>")
	fmt.Println("  predecessor <table> <column>")
	fmt.Println("  downstream <table> <column>")
	fmt.Println("  quit/q to exit")

	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("> ")
		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "quit" || line == "q" {
			break
		}
		args := strings.Fields(line)
		if len(args) == 0 {
			continue
		}
		cmd := args[0]
		switch cmd {
		case "show":
			if len(args) < 2 {
				fmt.Println("Usage: show <table>")
				continue
			}
			table := args[1]
			tv := g.GetTable(table)
			if tv == nil {
				fmt.Println("Table not found.")
				continue
			}
			fmt.Printf("Table: %s\nDescription: %s\n", tv.Name, tv.Description)
			// Use lib/printers/table for tabular output
			printer.AddHeader([]string{"Idx", "Name", "Type", "In", "Out"})
			for i, col := range tv.Columns {
				in := len(col.Incoming)
				out := len(col.Outgoing)
				printer.AddField(fmt.Sprintf("%d", i))
				printer.AddField(col.Name)
				printer.AddField(col.Type)
				printer.AddField(fmt.Sprintf("%d", in))
				printer.AddField(fmt.Sprintf("%d", out))
				printer.EndRow()
			}
			printer.Render()
		case "predecessor":
			if len(args) < 3 {
				fmt.Println("Usage: predecessor <table> <column>")
				continue
			}
			table, column := args[1], args[2]
			tv := g.GetTable(table)
			if tv == nil {
				fmt.Println("Table not found.")
				continue
			}
			col := tv.GetColumn(column)
			if col == nil {
				fmt.Println("Column not found.")
				continue
			}
			predecessors := make([]*graph.Column, 0)
			for _, e := range col.Incoming {
				if src := e.SourceColumn(); src != nil {
					predecessors = append(predecessors, src)
				}
			}
			fmt.Println("Predecessors:")
			for _, p := range predecessors {
				fmt.Printf("%s -> %s\n", p.Table.Name, p.Name)
			}
		case "downstream":
			if len(args) < 3 {
				fmt.Println("Usage: downstream <table> <column>")
				continue
			}
			table, column := args[1], args[2]
			tv := g.GetTable(table)
			if tv == nil {
				fmt.Println("Table not found.")
				continue
			}
			col := tv.GetColumn(column)
			if col == nil {
				fmt.Println("Column not found.")
				continue
			}
			// BFS for downstream lineage
			type colLevel struct {
				Col   *graph.Column
				Level int
			}
			visited := make(map[*graph.Column]bool)
			queue := []colLevel{{Col: col, Level: 1}}
			for len(queue) > 0 {
				curr := queue[0]
				queue = queue[1:]
				if visited[curr.Col] {
					continue
				}
				visited[curr.Col] = true
				fmt.Printf("Level %d: %s -> %s\n", curr.Level, curr.Col.Table.Name, curr.Col.Name)
				for _, e := range curr.Col.Outgoing {
					if dst := e.DestinationColumn(); dst != nil && !visited[dst] {
						queue = append(queue, colLevel{Col: dst, Level: curr.Level + 1})
					}
				}
			}
		default:
			fmt.Println("Unknown command. Use show, successor, predecessor, downstream, quit/q")
		}
	}
}
