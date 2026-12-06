package trdsql

import (
	"bytes"
	"strings"
	"testing"
)

func TestTWWriter_NumericAlignmentAndFormatting(t *testing.T) {
	columns := []string{"id", "price", "name", "duration"}
	types := []string{"INTEGER", "DECIMAL(10,2)", "TEXT", "INTERVAL"}
	rows := [][]any{
		{int64(1), "9.50", "Orange", "1 day"},
		{int64(100), "125.00", "Apple|Red", nil},
	}

	t.Run("ascii", func(t *testing.T) {
		var out bytes.Buffer
		w := NewTWWriter(&WriteOpts{
			OutStream:   &out,
			OutNeedNULL: true,
			OutNULL:     "N/A",
		}, false)
		if err := w.PreWrite(columns, types); err != nil {
			t.Fatalf("PreWrite error: %v", err)
		}
		for _, row := range rows {
			if err := w.WriteRow(row, columns); err != nil {
				t.Fatalf("WriteRow error: %v", err)
			}
		}
		if err := w.PostWrite(); err != nil {
			t.Fatalf("PostWrite error: %v", err)
		}
		got := out.String()
		// Numeric columns (id, price) right-aligned; text and interval left-aligned.
		if !strings.Contains(got, "|   1 |   9.50 | Orange    | 1 day    |") {
			t.Errorf("unexpected first row alignment:\n%s", got)
		}
		if !strings.Contains(got, "| 100 | 125.00 | Apple|Red | N/A      |") {
			t.Errorf("unexpected second row alignment:\n%s", got)
		}
	})

	t.Run("markdown", func(t *testing.T) {
		var out bytes.Buffer
		w := NewTWWriter(&WriteOpts{
			OutStream:   &out,
			OutNeedNULL: true,
			OutNULL:     "N/A",
		}, true)
		if err := w.PreWrite(columns, types); err != nil {
			t.Fatalf("PreWrite error: %v", err)
		}
		for _, row := range rows {
			if err := w.WriteRow(row, columns); err != nil {
				t.Fatalf("WriteRow error: %v", err)
			}
		}
		if err := w.PostWrite(); err != nil {
			t.Fatalf("PostWrite error: %v", err)
		}
		got := out.String()
		if !strings.Contains(got, `| 100 | 125.00 | Apple\|Red | N/A      |`) {
			t.Errorf("unexpected markdown row:\n%s", got)
		}
	})
}

func TestTWWriter_TypesEdgeCases(t *testing.T) {
	t.Run("nil types", func(t *testing.T) {
		var out bytes.Buffer
		w := NewTWWriter(&WriteOpts{OutStream: &out}, false)
		if err := w.PreWrite([]string{"a", "b"}, nil); err != nil {
			t.Fatalf("PreWrite error: %v", err)
		}
		if err := w.WriteRow([]any{"1", "two"}, []string{"a", "b"}); err != nil {
			t.Fatalf("WriteRow error: %v", err)
		}
		if err := w.PostWrite(); err != nil {
			t.Fatalf("PostWrite error: %v", err)
		}
		if !strings.Contains(out.String(), "| 1 | two |") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("shorter types slice", func(t *testing.T) {
		var out bytes.Buffer
		w := NewTWWriter(&WriteOpts{OutStream: &out, OutNoWrap: true}, false)
		if err := w.PreWrite([]string{"num", "label"}, []string{"bigint"}); err != nil {
			t.Fatalf("PreWrite error: %v", err)
		}
		if err := w.WriteRow([]any{5, "item"}, []string{"num", "label"}); err != nil {
			t.Fatalf("WriteRow error: %v", err)
		}
		if err := w.WriteRow([]any{100, "second"}, []string{"num", "label"}); err != nil {
			t.Fatalf("WriteRow error: %v", err)
		}
		if err := w.PostWrite(); err != nil {
			t.Fatalf("PostWrite error: %v", err)
		}
		if !strings.Contains(out.String(), "|   5 | item   |") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})
}
