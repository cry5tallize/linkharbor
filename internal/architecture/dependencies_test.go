package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const internalPrefix = "github.com/cry5tallize/linkharbor/internal/"

// These checks keep protocol implementations independent of desktop services
// and require business modules to consume their own ports instead of SDK types.
func TestDependencyDirection(t *testing.T) {
	for _, directory := range []string{"platform", "modules"} {
		t.Run(directory, func(t *testing.T) {
			err := filepath.WalkDir(filepath.Join("..", directory), func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
					return nil
				}
				file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
				if err != nil {
					return err
				}
				for _, spec := range file.Imports {
					importPath, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						return err
					}
					if directory == "modules" {
						if strings.HasPrefix(importPath, internalPrefix+"platform/") {
							t.Errorf("%s imports SDK %s; consume a business port instead", path, importPath)
						}
						continue
					}
					if !strings.HasPrefix(importPath, internalPrefix) {
						continue
					}
					relative, err := filepath.Rel(filepath.Join("..", "platform"), path)
					if err != nil {
						return err
					}
					platform := strings.Split(filepath.ToSlash(relative), "/")[0]
					if importPath != internalPrefix+"content" && importPath != internalPrefix+"platform/"+platform && !strings.HasPrefix(importPath, internalPrefix+"platform/"+platform+"/") {
						t.Errorf("%s imports %s; SDKs may only depend on their own implementation and shared content", path, importPath)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
