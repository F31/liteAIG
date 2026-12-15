package architecture

import (
	"path/filepath"
	"testing"
)

func TestComplexityBudgetCountsAndLimit(t *testing.T) {
	root := filepath.Join("..", "..")
	fields, err := countLiteOptionsFields(filepath.Join(root, "internal", "app", "lite.go"))
	if err != nil || fields == 0 {
		t.Fatalf("countLiteOptionsFields() = %d, %v", fields, err)
	}
	flags, err := countCLIFlags(filepath.Join(root, "cmd", "liteaig", "main.go"))
	if err != nil || flags == 0 {
		t.Fatalf("countCLIFlags() = %d, %v", flags, err)
	}
	budget, err := LoadBudget(root)
	if err != nil {
		t.Fatal(err)
	}
	if violations, err := CheckBudget(root, budget, nil); err != nil || len(violations) != 0 {
		t.Fatalf("repository exceeds budget: violations=%v err=%v", violations, err)
	}
	violations, err := CheckBudget(root, Budget{LiteOptionsFields: 1, CLIFlags: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) < 2 {
		t.Fatalf("expected field/flag budget violations, got %v", violations)
	}
}
