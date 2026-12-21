package main

import (
	"bytes"
	"context"
	"testing"
)

func TestOneID(t *testing.T) {
	for input, want := range map[string]string{
		"13182612": "13182612",
		"https://tabelog.com/tokyo/A1314/A131403/13182612/":           "13182612",
		"https://s.tabelog.com/tokyo/A1314/A131403/13182612/dtlmenu/": "13182612",
	} {
		got, err := oneID([]string{input})
		if err != nil || got != want {
			t.Errorf("oneID(%q) = %q, %v", input, got, err)
		}
	}
}

func TestBudgetValue(t *testing.T) {
	if got, err := budgetValue(8000); err != nil || got != "yen8000" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := budgetValue(7500); err == nil {
		t.Fatal("expected invalid budget")
	}
}

func TestSubcommandHelpSucceeds(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), []string{"search", "-h"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() == 0 {
		t.Fatal("expected flag help")
	}
}
