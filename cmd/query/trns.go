package query
//
//import (
//	"fmt"
//	"io/fs"
//	"os"
//	"path/filepath"
//	"strings"
//
//	"github.com/sbchaos/query/lineage"
//	"github.com/spf13/cobra"
//
//	"github.com/sbchaos/opms/lib/cmdutil"
//	"github.com/sbchaos/opms/lib/config"
//	"github.com/sbchaos/opms/lib/jsonpretty"
//)
//
//type trnsCommand struct {
//	cfg *config.Config
//}
//
//type Js1 struct {
//	TableName    string `json:"source_table"`
//	ColumnName   string `json:"source_column"`
//	TargetColumn string `json:"target_column,omitempty"`
//	Transform    string `json:"transform,omitempty"`
//}
//
//func NewTransformCommand(cfg *config.Config) *cobra.Command {
//	read := &trnsCommand{cfg: cfg}
//
//	cmd := &cobra.Command{
//		Use:     "trns",
//		Short:   "trns",
//		Example: "opms query trns",
//		RunE:    read.RunE,
//	}
//
//	return cmd
//}
//
//func (r *trnsCommand) RunE(_ *cobra.Command, _ []string) error {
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
//		var o1 lineage.Output
//		err = cmdutil.ReadJsonFile(path, os.Stdin, &o1)
//		if err != nil {
//			return err
//		}
//
//		if o1.Target == "" {
//			return nil
//		}
//		var cols []Js1
//		for _, t1 := range o1.Tables {
//			for _, c1 := range t1.Columns {
//				cols = append(cols, Js1{
//					TableName:    t1.FullName,
//					ColumnName:   c1.Source,
//					TargetColumn: c1.Target,
//					Transform:    c1.Transform,
//				})
//			}
//		}
//
//		bytes, err := jsonpretty.MarshalJSON(cols)
//		if err != nil {
//			return err
//		}
//
//		name := strings.Replace(o1.Target, "`", "", -1) + ".json"
//		err = os.WriteFile(name, bytes, fs.ModePerm)
//		if err != nil {
//			fmt.Printf("Error writing %s: %s\n", path, err)
//		}
//
//		return nil
//	}
//
//	err := filepath.WalkDir(".", walker)
//	return err
//}
