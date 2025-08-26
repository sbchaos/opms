package query

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sbchaos/query"
	"github.com/spf13/cobra"

	"github.com/sbchaos/opms/lib/config"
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

	path string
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
	return cmd
}

func (r *testCommand) RunE(_ *cobra.Command, _ []string) error {
	mu := &sync.Mutex{}
	t := term.FromEnv(0, 0)
	size, _ := t.Size(120)
	printer := table.New(os.Stdout, t.IsTerminalOutput(), size)
	printer.AddHeader([]string{"Query Path", "Status", "Error"})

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

		parseQuery(path, mu, printer)

		return nil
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
		stmts, err := query.NewParser(strings.NewReader(string(content))).ParseStatements()
		if err != nil {
			return err
		}
		fmt.Println("Query:")
		for _, stmt := range stmts {
			fmt.Println(stmt)
		}
		return nil
	}

	err = filepath.WalkDir(r.path, walker)
	if err != nil {
		fmt.Println("Error:", err)
	}

	printer.Render()
	total = failed + success
	fmt.Printf("Total: %d, Success: %d, Failed: %d\n", total, success, failed)
	return nil
}

func parseQuery(path string, mu *sync.Mutex, printer table.Printer) {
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

	_, err = query.NewParser(strings.NewReader(string(content))).ParseStatements()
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
}
