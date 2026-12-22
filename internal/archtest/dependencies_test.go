package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"strconv"
	"testing"
)

const rootModule = "github.com/iotames/sitecreator"

func TestLayeringBoundaries(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("cannot locate repository root from %q: %v", root, err)
	}

	fset := token.NewFileSet()
	mainPackages := make(map[string]bool)

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if name == ".git" || name == "vendor" || name == "bin" || name == "data" {
				return filepath.SkipDir
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if rel == filepath.Join("lib", "easyadmin") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		file, err := parser.ParseFile(fset, path, nil, parser.AllErrors)
		if err != nil {
			return err
		}
		if file.Name.Name == "main" {
			mainPackages[dir] = true
		}

		for _, item := range file.Imports {
			importPath, err := strconvUnquote(item.Path.Value)
			if err != nil {
				return err
			}
			if strings.HasPrefix(dir, "apps/") {
				if strings.HasPrefix(importPath, rootModule+"/apps/") ||
					strings.HasPrefix(importPath, rootModule+"/cmd/") {
					t.Errorf("%s imports an upper or peer application package %q", rel, importPath)
				}
			}
			if strings.HasPrefix(dir, "lib/") {
				if strings.HasPrefix(importPath, rootModule+"/apps/") ||
					strings.HasPrefix(importPath, rootModule+"/cmd/") {
					t.Errorf("reusable library %s imports application/composition package %q", rel, importPath)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan Go source: %v", err)
	}

	if len(mainPackages) != 1 || !mainPackages["cmd/sitecreator"] {
		t.Errorf("expected exactly one main package at cmd/sitecreator; found %v", mainPackages)
	}
}

// strconv.Unquote is isolated so the test keeps import-path parsing explicit.
func strconvUnquote(value string) (string, error) {
	return strconv.Unquote(value)
}
