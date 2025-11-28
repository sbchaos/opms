package io

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/sbchaos/opms/cmd/optimus/internal/job"
	"github.com/sbchaos/opms/cmd/optimus/internal/resource"
)

type Named interface {
	SpecName() string
}

func Walk[T Named](dir string, jobMap map[string][]string, resourceMap map[string][]string) error {
	walker := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Printf("Skipping %s, err: %s\n", path, err)
			return nil
		}

		if d.IsDir() {
			return nil
		}

		jobYaml := false
		resourceYaml := false

		fileName := filepath.Base(path)
		switch fileName {
		case "job.yaml", "job.yml":
			jobYaml = true
		case "resource.yaml", "resource.yml":
			resourceYaml = true
		}

		if !jobYaml && !resourceYaml {
			return nil
		}

		spec, err := ReadSpec[T](path)
		if err != nil {
			fmt.Printf("Unable to read spec for %s: %s", path, err)
		}

		name := spec.SpecName()
		if name == "" {
			return nil
		}

		if jobYaml {
			jobMap[name] = append(jobMap[name], path)
		} else if resourceYaml {
			resourceMap[name] = append(resourceMap[name], path)
		}

		return nil
	}

	err := filepath.WalkDir(dir, walker)
	return err
}

func WalkSpecs(dir string, jobMap map[string]job.YamlSpec, resourceMap map[string]resource.YamlSpec) error {
	walker := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Printf("Skipping %s, err: %s\n", path, err)
			return nil
		}

		if d.IsDir() {
			return nil
		}

		fileName := filepath.Base(path)
		if fileName == "job.yaml" || fileName == "job.yml" {
			spec, err := ReadSpec[job.YamlSpec](path)
			if err != nil {
				fmt.Printf("Unable to read spec for %s: %s", path, err)
			}

			spec.Path = path
			assetsDir := filepath.Join(filepath.Dir(path), "assets")
			assetsMap := make(map[string]string)
			entries, err := filepath.Glob(filepath.Join(assetsDir, "*"))
			if err == nil && entries != nil {
				for _, assetPath := range entries {
					assetFile := filepath.Base(assetPath)
					assetsMap[assetFile] = assetPath
				}
			}
			if len(assetsMap) > 0 {
				spec.Asset = assetsMap
			}
			jobMap[spec.Name] = spec
			return nil
		}

		if fileName == "resource.yaml" || fileName == "resource.yml" {
			spec, err := ReadSpec[resource.YamlSpec](path)
			if err != nil {
				fmt.Printf("Unable to read spec for %s: %s", path, err)
			}
			spec.Path = path
			resourceMap[spec.Name] = spec
			return nil
		}
		return nil
	}

	err := filepath.WalkDir(dir, walker)
	return err
}
