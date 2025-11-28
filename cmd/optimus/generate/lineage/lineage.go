package lineage

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sbchaos/query/dialects"
	"github.com/sbchaos/query/dialects/bigquery"
	"github.com/sbchaos/query/dialects/maxcompute"
	"github.com/sbchaos/query/lineage"
	"github.com/spf13/cobra"

	"github.com/sbchaos/opms/cmd/optimus/internal/io"
	"github.com/sbchaos/opms/cmd/optimus/internal/job"
	"github.com/sbchaos/opms/lib/cmdutil"
	"github.com/sbchaos/opms/lib/config"
	"github.com/sbchaos/opms/lib/jsonpretty"
	"github.com/sbchaos/opms/lib/printers/table"
	"github.com/sbchaos/opms/lib/term"
)

type lineageCommand struct {
	cfg *config.Config

	path         string
	dialect      string
	writeLineage bool

	namesFile  string
	outputPath string
}

func NewLineageCommand(cfg *config.Config) *cobra.Command {
	read := &lineageCommand{cfg: cfg}

	cmd := &cobra.Command{
		Use:     "lineage",
		Short:   "lineage creator",
		Example: "opms optimus lineage",
		RunE:    read.RunE,
	}

	cmd.Flags().StringVarP(&read.path, "path", "p", "", "File or directory that contains test data")
	cmd.Flags().StringVarP(&read.dialect, "dialect", "d", "maxcompute", "Select dialect")
	cmd.Flags().BoolVarP(&read.writeLineage, "write-lineage", "w", false, "Write lineage to file")
	cmd.Flags().StringVarP(&read.namesFile, "list-names", "l", "", "A file with list of names")
	cmd.Flags().StringVarP(&read.outputPath, "out-path", "o", "", "A dir for lineage values")
	return cmd
}

func (r *lineageCommand) RunE(_ *cobra.Command, _ []string) error {
	t := term.FromEnv(0, 0)
	size, _ := t.Size(120)
	printer := table.New(os.Stdout, t.IsTerminalOutput(), size)
	printer.AddHeader([]string{"Query Path", "Status", "Error"})

	filter := map[string]struct{}{}
	if r.namesFile != "" {
		lines, err := cmdutil.ReadLines(r.namesFile, os.Stdin)
		if err != nil {
			return err
		}
		for _, line := range lines {
			filter[line] = struct{}{}
		}
	}

	var dialect dialects.Dialect = maxcompute.NewDialect()
	if r.dialect == "bigquery" {
		dialect = bigquery.NewDialect()
	}

	//fmt.Println(r.outputPath)
	//panic("here")

	jobs, err := getAllJobs(r.path)
	if err != nil {
		return err
	}

	fmt.Println("found number of jobs:", len(jobs))
	if len(jobs) == 0 {
		return fmt.Errorf("error: no jobs found in %s", r.path)
	}

	for _, j1 := range jobs {
		proceed := true
		if len(filter) > 0 {
			if _, ok := filter[j1.Name]; !ok {
				proceed = false
			}
		}

		if !proceed {
			continue
		}
		fmt.Println("processing job:", j1.Name)
		content := ""
		if qr, ok := j1.Asset["query.sql"]; ok {
			content = qr
		}
		if content == "" {
			fmt.Println("error: no query.sql found in job:", j1.Name)
			for a1 := range j1.Asset {
				fmt.Println("assets in job:", a1)
			}
			continue
		}

		var vTable *lineage.VTable
		lin, err := lineage.FromSQL("test", content, dialect)
		if err != nil {
			fmt.Printf("Error processing lineage[%s]: %s\n", j1.Name, err)
			continue
		}
		vTable = lin.GetLineage()
		if vTable == nil {
			fmt.Printf("[%s] Error: %s\n", j1.Name, err)
			continue
		}
		if len(vTable.Cols) == 0 {
			fmt.Printf("[%s] Error: No results found in %s\n", j1.Name, r.path)
			continue
		}

		fmt.Println("found lineage for job:", j1.Name)
		if vTable.FullName == "" || strings.Contains(vTable.FullName, ".TASK__DESTINATION_TABLE_ID") {
			vTable.FullName = j1.Name
		}

		empty := true
		for _, c := range vTable.Cols {
			if c.SourceTable != "" {
				empty = false
				break
			}
		}
		if empty {
			fmt.Printf("[%s] Error: No results found in %s\n", j1.Name, r.path)
			continue
		}

		if r.writeLineage {
			js, err := jsonpretty.MarshalJSON(vTable)
			if err != nil {
				fmt.Println("Error Lineage:", err)
			}

			n1 := filepath.Dir(j1.Path) + "/lineage.json"
			if r.outputPath != "" {
				n1 = r.outputPath + "/" + j1.Name + ".json"
			}
			fmt.Println("writing lineage:", n1)
			err = os.WriteFile(n1, js, 0666)
			if err != nil {
				fmt.Println("Error Lineage:", err)
			}
		}
	}

	return nil
}

func getAllJobs(path string) (map[string]job.YamlSpec, error) {
	jobMap := map[string]job.YamlSpec{}
	walker := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Printf("Skipping %s, err: %s\n", path, err)
			return nil
		}

		if d.IsDir() {
			return nil
		}

		fileName := filepath.Base(path)
		if fileName != "job.yaml" {
			return nil
		}

		spec, err := io.ReadSpec[job.YamlSpec](path)
		if err != nil {
			fmt.Printf("Unable to read spec for %s: %s", path, err)
		}

		name := spec.Name
		if name == "" {
			return nil
		}

		qr, err := os.ReadFile(filepath.Dir(path) + "/assets/query.sql")
		if err != nil {
			fmt.Printf("\nUnable to read query.sql for %s: %s", path, err)

			qr2, err2 := os.ReadFile(filepath.Dir(path) + "/assets/main.soql")
			if err2 == nil {
				qr = qr2
			}
		}

		spec.Path = path
		spec.Asset = map[string]string{
			"query.sql": string(qr),
		}
		jobMap[name] = spec

		return nil
	}

	err := filepath.WalkDir(path, walker)
	return jobMap, err
}
