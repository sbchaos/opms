package query
//
//import (
//	"encoding/json"
//	"fmt"
//	"io/fs"
//	"os"
//	"path/filepath"
//	"strings"
//
//	"github.com/spf13/cobra"
//
//	"github.com/sbchaos/opms/lib/cmdutil"
//	"github.com/sbchaos/opms/lib/config"
//)
//
//type SQLLineageResult struct {
//	Filename     string `json:"filename"`
//	Dialect      string `json:"dialect"`
//	Timestamp    string `json:"timestamp"`
//	SuccessTable bool   `json:"success_table"`
//	SuccessCol   bool   `json:"success_col"`
//	ErrorMessage string `json:"error_message"`
//	TableLineage struct {
//		SourceTables []string `json:"source_tables"`
//		TargetTables []string `json:"target_tables"`
//	} `json:"table_lineage"`
//	FlattenedColumnLineages []struct {
//		SourceTable  string `json:"source_table"`
//		SourceColumn string `json:"source_column"`
//		TargetTable  string `json:"target_table"`
//		TargetColumn string `json:"target_column"`
//	} `json:"flattened_column_lineages"`
//	SqlPreview string `json:"sql_preview"`
//}
//
//type mergeCommand struct {
//	cfg  *config.Config
//	path string
//	out  string
//}
//
//func NewMergeCommand(cfg *config.Config) *cobra.Command {
//	read := &mergeCommand{cfg: cfg}
//
//	cmd := &cobra.Command{
//		Use:     "merge",
//		Short:   "merge",
//		Example: "opms query merge",
//		RunE:    read.RunE,
//	}
//	cmd.Flags().StringVarP(&read.path, "path", "p", "", "File or directory to read data")
//	cmd.Flags().StringVarP(&read.out, "out", "o", "", "File or directory to write data")
//
//	return cmd
//}
//
//func (r *mergeCommand) RunE(_ *cobra.Command, _ []string) error {
//	walker := func(path string, d fs.DirEntry, err error) error {
//		if err != nil {
//			fmt.Printf("Skipping %s, err: %s\n", path, err)
//			return nil
//		}
//
//		if d.IsDir() {
//			return nil
//		}
//		if filepath.Ext(path) != ".json" {
//			return nil
//		}
//
//		var o1 SQLLineageResult
//		err = cmdutil.ReadJsonFile(path, os.Stdin, &o1)
//		if err != nil {
//			return err
//		}
//
//		if o1.TableLineage.TargetTables == nil {
//			fmt.Printf("Skipping %s, missing target table\n", o1.Filename)
//			return nil
//		}
//		if o1.FlattenedColumnLineages == nil {
//			fmt.Printf("Skipping %s, missing flattened column lineages\n", o1.Filename)
//			return nil
//		}
//
//		var sourceMap = map[string]string{}
//		for _, t := range o1.TableLineage.SourceTables {
//			if strings.HasPrefix(t, "p_") {
//				sourceMap[t] = t
//			}
//		}
//		fmt.Printf("Sources %d\n", len(sourceMap))
//
//		var tableMap = make(map[string][]Js1)
//		for _, c1 := range o1.FlattenedColumnLineages {
//			if _, ok := sourceMap[c1.SourceTable]; !ok {
//				continue
//			}
//			if !strings.HasPrefix(c1.TargetTable, "p_") {
//				continue
//			}
//
//			c := Js1{
//				TableName:    c1.SourceTable,
//				ColumnName:   c1.SourceColumn,
//				TargetColumn: c1.TargetColumn,
//			}
//
//			tableMap[c1.TargetTable] = append(tableMap[c1.TargetTable], c)
//		}
//
//		for t1, cols := range tableMap {
//			bytes, err := json.Marshal(cols)
//			if err != nil {
//				return err
//			}
//
//			name := strings.Replace(t1, "`", "", -1) + ".json"
//			if r.out != "" {
//				name = filepath.Join(r.out, t1) + ".json"
//			}
//
//			for {
//				_, err := os.Stat(name)
//				if err == nil {
//					fmt.Printf("Path exists for %s\n", name)
//					name = strings.TrimSuffix(name, ".json") + "_1.json"
//				} else {
//					break
//				}
//			}
//
//			err = os.WriteFile(name, bytes, fs.ModePerm)
//			if err != nil {
//				fmt.Printf("Error writing %s: %s\n", name, err)
//			}
//		}
//
//		return nil
//	}
//
//	path := "."
//	if r.path != "" {
//		path = r.path
//	}
//	err := filepath.WalkDir(path, walker)
//	return err
//}
