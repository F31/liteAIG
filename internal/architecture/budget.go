package architecture

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// Budget caps repository complexity so the product surface does not grow
// without an explicit decision.
type Budget struct {
	LiteOptionsFields       int `yaml:"lite_options_fields"`
	CLIFlags                int `yaml:"cli_flags"`
	InternalTopLevelModules int `yaml:"internal_top_level_modules"`
	Migrations              int `yaml:"migrations"`
	DirectGoDependencies    int `yaml:"direct_go_dependencies"`
	Packages                int `yaml:"packages"`
}

// LoadBudget reads architecture/budget.yaml.
func LoadBudget(root string) (Budget, error) {
	var budget Budget
	if err := readYAML(filepath.Join(root, "architecture", "budget.yaml"), &budget); err != nil {
		return Budget{}, err
	}
	return budget, nil
}

// CheckBudget compares current repository counts against the configured limits.
func CheckBudget(root string, budget Budget, packages []Package) ([]Violation, error) {
	fields, err := countLiteOptionsFields(filepath.Join(root, "internal", "app", "lite.go"))
	if err != nil {
		return nil, err
	}
	flags, err := countCLIFlags(filepath.Join(root, "cmd", "liteaig", "main.go"))
	if err != nil {
		return nil, err
	}
	migrations, err := countMigrations(filepath.Join(root, "migrations"))
	if err != nil {
		return nil, err
	}
	modules, err := countTopLevelDirs(filepath.Join(root, "internal"))
	if err != nil {
		return nil, err
	}
	deps, err := countDirectDependencies(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	checks := []struct {
		name   string
		actual int
		limit  int
	}{
		{"LiteOptions fields", fields, budget.LiteOptionsFields},
		{"CLI flags", flags, budget.CLIFlags},
		{"internal top-level modules", modules, budget.InternalTopLevelModules},
		{"migrations", migrations, budget.Migrations},
		{"direct Go dependencies", deps, budget.DirectGoDependencies},
		{"packages", len(packages), budget.Packages},
	}
	var violations []Violation
	for _, check := range checks {
		if check.limit > 0 && check.actual > check.limit {
			violations = append(violations, Violation{
				Rule:    "complexity-budget",
				Package: check.name,
				Detail:  fmt.Sprintf("count %d exceeds budget %d", check.actual, check.limit),
			})
		}
	}
	return violations, nil
}

func countLiteOptionsFields(path string) (int, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return 0, fmt.Errorf("parse LiteOptions: %w", err)
	}
	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		typeSpec, ok := node.(*ast.TypeSpec)
		if !ok || typeSpec.Name.Name != "LiteOptions" {
			return true
		}
		structType, ok := typeSpec.Type.(*ast.StructType)
		if !ok || structType.Fields == nil {
			return false
		}
		for _, field := range structType.Fields.List {
			if len(field.Names) == 0 {
				count++
				continue
			}
			count += len(field.Names)
		}
		return false
	})
	return count, nil
}

func countCLIFlags(path string) (int, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return 0, fmt.Errorf("parse CLI flags: %w", err)
	}
	registration := map[string]bool{
		"Bool": true, "Duration": true, "Float64": true, "Int": true,
		"Int64": true, "String": true,
	}
	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !registration[selector.Sel.Name] {
			return true
		}
		if ident, ok := selector.X.(*ast.Ident); ok && ident.Name == "flags" && registration[selector.Sel.Name] {
			count++
		}
		return true
	})
	return count, nil
}

func countMigrations(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			count++
		}
	}
	return count, nil
}

func countTopLevelDirs(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			count++
		}
	}
	return count, nil
}

func countDirectDependencies(path string) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = file.Close() }()
	count := 0
	inRequire := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "require ("):
			inRequire = true
		case inRequire && line == ")":
			inRequire = false
		case inRequire:
			if line == "" || strings.HasPrefix(line, "//") || strings.Contains(line, "// indirect") {
				continue
			}
			count++
		case strings.HasPrefix(line, "require "):
			if !strings.Contains(line, "// indirect") && !strings.Contains(line, "(") {
				count++
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return count, nil
}
