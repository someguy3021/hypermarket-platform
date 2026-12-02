// Command archlint enforces the Clean Architecture boundaries declared in
// docs/architecture/arch.model.json against the actual Go import graph.
//
// It is the enforcement teeth for the devst arch model: devst defines the
// canonical roles/edges (and renders the docs), this tool checks real code.
//
// Usage: go run ./tools/archlint [--model docs/architecture/arch.model.json]
// Exit code 1 on any violation; 0 when clean.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// model mirrors docs/architecture/arch.model.json (the devst canonical spec).
type model struct {
	DefaultDeny bool                `json:"defaultDeny"`
	Extends     string              `json:"extends"`
	Roles       map[string]role     `json:"roles"`
	Edges       map[string][]string `json:"edges"`
}

type role struct {
	Path []string `json:"path"`
}

func main() {
	modelPath := flag.String("model", "docs/architecture/arch.model.json", "path to arch.model.json")
	root := flag.String("root", "..", "repository root to scan")
	flag.Parse()

	if err := run(*root, *modelPath); err != nil {
		fmt.Fprintln(os.Stderr, "archlint:", err)
		os.Exit(1)
	}
}

func run(root, modelPath string) error {
	raw, err := os.ReadFile(modelPath)
	if err != nil {
		return fmt.Errorf("read model: %w", err)
	}
	var m model
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("parse model: %w", err)
	}
	if !m.DefaultDeny {
		fmt.Println("archlint: defaultDeny=false — проверка границ выключена в модели")
		return nil
	}

	// 1. Map import paths to repo directories via every go.mod (multi-module
	// workspace: each module's prefix must be stripped separately).
	modules, err := loadModules(root)
	if err != nil {
		return err
	}

	// 2. Walk the repo, classify Go files by path, collect their imports.
	type fileRef struct{ role, path string }
	var files []fileRef
	importsByFile := map[string][]string{}

	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path = filepath.ToSlash(path)
		if rel, err := filepath.Rel(root, path); err == nil {
			path = filepath.ToSlash(rel)
		}
		if d.IsDir() {
			base := filepath.Base(path)
			if base == ".git" || base == "node_modules" || base == "vendor" || base == ".next" || base == ".devst" || base == "data" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		role, ok := classify(path, m.Roles)
		if !ok {
			return nil // outside all roles (migrations, docs, storefront…)
		}
		imports, err := parseImports(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		files = append(files, fileRef{role: role, path: path})
		importsByFile[path] = imports
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk: %w", err)
	}

	// 3. Check every import edge against the model.
	allowed := func(from, to string) bool {
		for _, to2 := range m.Edges[from] {
			if to2 == to {
				return true
			}
		}
		return false
	}

	var violations []string
	for _, f := range files {
		for _, imp := range importsByFile[f.path] {
			to, ok := roleOfImport(imp, modules, m.Roles)
			if !ok || to == f.role {
				continue // external module or same-role import
			}
			if !allowed(f.role, to) {
				violations = append(violations, fmt.Sprintf(
					"%s [%s] -> %s [%s]: edge not allowed by arch.model.json",
					f.path, f.role, imp, to))
			}
		}
	}

	sort.Strings(violations)
	if len(violations) > 0 {
		fmt.Printf("arch: НАРУШЕНО границ: %d\n", len(violations))
		for _, v := range violations {
			fmt.Println("  " + v)
		}
		return errors.New("clean architecture boundaries violated — see docs/architecture/arch.model.json")
	}
	fmt.Printf("arch: границы соблюдено ✓ (%d go-файлов в ролях, default-deny)\n", len(files))
	return nil
}

// loadModules reads every go.mod under root: module path -> directory.
func loadModules(root string) ([]moduleRef, error) {
	var out []moduleRef
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			base := filepath.Base(path)
			if base == ".git" || base == "node_modules" || base == "vendor" || base == ".next" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "go.mod" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "module ") {
				dir := filepath.ToSlash(filepath.Dir(filepath.ToSlash(path)))
				if dir == "." {
					dir = ""
				}
				out = append(out, moduleRef{
					path: strings.TrimSpace(strings.TrimPrefix(line, "module ")),
					dir:  dir,
				})
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Longest module prefix wins when modules nest.
	sort.Slice(out, func(i, j int) bool { return len(out[i].path) > len(out[j].path) })
	return out, nil
}

type moduleRef struct {
	path string
	dir  string
}

// roleOfImport resolves an import path to a role via the module map.
func roleOfImport(imp string, modules []moduleRef, roles map[string]role) (string, bool) {
	for _, m := range modules {
		if imp != m.path && !strings.HasPrefix(imp, m.path+"/") {
			continue
		}
		rel := strings.TrimPrefix(imp, m.path)
		rel = strings.TrimPrefix(rel, "/")
		dir := m.dir
		if rel != "" {
			dir = strings.TrimSuffix(dir+"/"+rel, "/")
		}
		if dir == "" {
			dir = "."
		}
		return classify(dir, roles)
	}
	return "", false
}

// classify matches a slash directory against role globs
// (services/*/internal/domain/** style: * = one segment, ** = the rest).
func classify(dir string, roles map[string]role) (string, bool) {
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, pattern := range roles[name].Path {
			if globMatch(pattern, dir) {
				return name, true
			}
		}
	}
	return "", false
}

// globMatch supports "exact", "one/*/segment" and "trailing/**" patterns.
func globMatch(pattern, dir string) bool {
	pat := strings.Split(strings.Trim(pattern, "/"), "/")
	got := strings.Split(strings.Trim(dir, "/"), "/")
	if len(got) >= 2 && got[0] == "." {
		got = got[1:]
	}
	return matchSegments(pat, got)
}

func matchSegments(pat, got []string) bool {
	if len(pat) == 0 {
		return len(got) == 0
	}
	if pat[len(pat)-1] == "**" {
		prefix := pat[:len(pat)-1]
		if len(got) < len(prefix) {
			return false
		}
		for i, p := range prefix {
			if p != "*" && p != got[i] {
				return false
			}
		}
		return true
	}
	if len(pat) != len(got) {
		return false
	}
	for i, p := range pat {
		if p != "*" && p != got[i] {
			return false
		}
	}
	return true
}

// parseImports extracts the import paths of one Go file (stdlib go/parser).
func parseImports(path string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	out := make([]string, 0, len(f.Imports))
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if p != "C" {
			out = append(out, p)
		}
	}
	return out, nil
}
