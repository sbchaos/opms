package query

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sbchaos/query/dialects"
	"github.com/sbchaos/query/dialects/bigquery"
	"github.com/sbchaos/query/dialects/maxcompute"
	"github.com/sbchaos/query/lineage"
	"github.com/spf13/cobra"

	"github.com/sbchaos/opms/lib/cmdutil"
	"github.com/sbchaos/opms/lib/config"
	"github.com/sbchaos/opms/lib/jsonpretty"
	"github.com/sbchaos/opms/lib/pool"
	"github.com/sbchaos/opms/lib/printers/table"
	"github.com/sbchaos/opms/lib/term"
)

var (
	failed  int
	success int
	total   int
)

type testCommand struct {
	cfg *config.Config

	path         string
	dialect      string
	writeLineage bool

	listJson string
	workers  int
}

type L1 struct {
	TableName string `json:"mc_table_name,omitempty"`
}

func NewTestParserCommand(cfg *config.Config) *cobra.Command {
	read := &testCommand{cfg: cfg}

	cmd := &cobra.Command{
		Use:     "test",
		Short:   "test parser",
		Example: "opms query test",
		RunE:    read.RunE,
	}

	cmd.Flags().StringVarP(&read.path, "path", "p", "", "File or directory that contains test data")
	cmd.Flags().StringVarP(&read.dialect, "dialect", "d", "maxcompute", "Select dialect")
	cmd.Flags().BoolVarP(&read.writeLineage, "write-lineage", "l", false, "Write lineage to file")
	cmd.Flags().StringVarP(&read.listJson, "jsonList", "j", "", "A json with mc_table_name list")
	cmd.Flags().IntVarP(&read.workers, "workers", "w", 1, "Number of parallel workers")
	return cmd
}

func (r *testCommand) RunE(_ *cobra.Command, _ []string) error {
	mu := &sync.Mutex{}
	t := term.FromEnv(0, 0)
	size, _ := t.Size(120)
	printer := table.New(os.Stdout, t.IsTerminalOutput(), size)
	printer.AddHeader([]string{"Query Path", "Status", "Error"})

	var dialect dialects.Dialect = maxcompute.NewDialect()
	if r.dialect == "bigquery" {
		fmt.Fprintln(os.Stderr, "WARNING: using bigquery dialect")
		dialect = bigquery.NewDialect()
	}

	var lst []L1
	if r.listJson != "" {
		err := cmdutil.ReadJsonFile(r.listJson, os.Stdin, &lst)
		if err != nil {
			return err
		}
	}

	info, err := os.Stat(r.path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		content, err := os.ReadFile(r.path)
		if err != nil {
			return err
		}

		lin, err := lineage.FromSQL("test", string(content), dialect)
		if err != nil {
			return err
		}

		vTable := lin.GetLineage()
		printTables(vTable)
		return nil
	}

	jobs := make(chan pool.Job[string], 20)
	outChan := pool.StartPool(r.workers, jobs)

	walker := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Printf("Skipping %s, err: %s\n", path, err)
			return nil
		}

		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".sql" {
			return nil
		}

		jobs <- func() pool.JobResult[string] {
			parseQuery(path, mu, printer, dialect, r.writeLineage)
			return pool.JobResult[string]{
				Output: path,
				Err:    err,
			}
		}

		return nil
	}

	go func() {
		err = filepath.WalkDir(r.path, walker)
		if err != nil {
			fmt.Println("Error:", err)
		}

		close(jobs)
	}()

	for out := range outChan {
		if out.Err != nil {
			fmt.Fprintf(os.Stderr, "Name: %s, Err: %s\n", out.Output, out.Err)
		}
	}

	printer.Render()
	total = failed + success
	fmt.Printf("Total: %d, Success: %d, Failed: %d\n", total, success, failed)
	return nil
}

func printTables(t1 *lineage.VTable) {
	for i, c := range t1.Cols {
		fmt.Printf("%d Column: %s, Table: %s\n", i+1, c.SourceColumn, c.SourceTable)
	}
}

func parseQuery(path string, mu *sync.Mutex, printer table.Printer, dialect dialects.Dialect, writeLineage bool) {
	content, err := os.ReadFile(path)
	if err != nil {
		mu.Lock()
		printer.AddField(path)
		printer.AddField(" ❌ ")
		printer.AddField(err.Error())
		printer.EndRow()
		failed++
		mu.Unlock()
		return
	}

	fmt.Printf("Processing: %s\n", path)
	lin, err := lineage.FromSQL("test", string(content), dialect)
	var vTable *lineage.VTable

	if err == nil {
		vTable = lin.GetLineage()
	}

	if err != nil {
		mu.Lock()
		printer.AddField(path)
		printer.AddField(" ❌ ")
		printer.AddField(err.Error())
		printer.EndRow()
		failed++
		mu.Unlock()
		return
	}

	mu.Lock()
	printer.AddField(path)
	printer.AddField(" ✅ ")
	printer.EndRow()
	success++
	mu.Unlock()
	if writeLineage {
		bytes, err := jsonpretty.MarshalJSON(vTable)
		if err != nil {
			fmt.Println("Error Lineage:", err)
		}
		n1 := strings.TrimSuffix(path, ".sql") + ".json"
		err = os.WriteFile(n1, bytes, 0666)
		if err != nil {
			fmt.Println("Error Lineage:", err)
		}
	}
}
