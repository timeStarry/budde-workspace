package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestArchitectureImportBoundaries enforces strictly acyclic 4-layer dependencies
// and transport isolation (domain -> pure; app -> no transport; sandbox -> no httpapp).
func TestArchitectureImportBoundaries(t *testing.T) {
	const modPrefix = "github.com/timeStarry/budde-workspace/"
	fset := token.NewFileSet()

	type rule struct {
		dirPrefix string
		forbidden []string
	}
	rules := []rule{
		{
			dirPrefix: "domain/",
			forbidden: []string{
				modPrefix + "internal/app",
				modPrefix + "internal/infra",
				modPrefix + "internal/transport",
				"github.com/jackc/pgx",
				"github.com/pressly/goose",
			},
		},
		{
			dirPrefix: "app/",
			forbidden: []string{
				modPrefix + "internal/transport",
			},
		},
		{
			dirPrefix: "transport/httpsandbox/",
			forbidden: []string{
				modPrefix + "internal/transport/httpapp",
				modPrefix + "internal/transport/httpmcp",
				modPrefix + "internal/transport/httpshare",
			},
		},
		{
			dirPrefix: "transport/httpshare/",
			forbidden: []string{
				modPrefix + "internal/transport/httpapp",
				modPrefix + "internal/transport/httpmcp",
			},
		},
	}

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		slashPath := filepath.ToSlash(path)
		f, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Errorf("parse %s: %v", slashPath, parseErr)
			return nil
		}
		for _, r := range rules {
			if !strings.HasPrefix(slashPath, r.dirPrefix) {
				continue
			}
			for _, imp := range f.Imports {
				impPath := strings.Trim(imp.Path.Value, `"`)
				for _, bad := range r.forbidden {
					if impPath == bad || strings.HasPrefix(impPath, bad+"/") {
						t.Errorf("architecture violation: %s imports forbidden package %s", slashPath, impPath)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
}
