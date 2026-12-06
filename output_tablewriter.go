package trdsql

import (
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/tw"
)

// TWWriter renders rows as an ASCII/Markdown table.
type TWWriter struct {
	writeOpts *WriteOpts
	writer    *tablewriter.Table
	outNULL   string
	results   []any
	needNULL  bool
	markdown  bool
}

// NewTWWriter returns a TWWriter configured with output options.
func NewTWWriter(writeOpts *WriteOpts, markdown bool) *TWWriter {
	w := &TWWriter{}
	w.writeOpts = writeOpts
	w.needNULL = writeOpts.OutNeedNULL
	w.outNULL = writeOpts.OutNULL
	w.markdown = markdown
	return w
}

// PreWrite initializes the table writer.
func (w *TWWriter) PreWrite(columns, types []string) error {
	var opts []tablewriter.Option
	opts = append(opts, tablewriter.WithHeaderAutoFormat(tw.Off))

	if !w.writeOpts.OutNoWrap {
		opts = append(opts, tablewriter.WithRowAutoWrap(tw.WrapNormal))
	} else {
		opts = append(opts, tablewriter.WithRowAutoWrap(tw.WrapNone))
	}

	aligns := make([]tw.Align, len(columns))
	for i := range columns {
		if i < len(types) && isNumericType(types[i]) {
			aligns[i] = tw.AlignRight
		} else {
			aligns[i] = tw.AlignLeft
		}
	}
	opts = append(opts, tablewriter.WithRowAlignmentConfig(tw.CellAlignment{PerColumn: aligns}))

	if w.markdown {
		opts = append(opts, tablewriter.WithRendition(tw.Rendition{
			Borders: tw.Border{Left: tw.On, Top: tw.Off, Right: tw.On, Bottom: tw.Off},
			Symbols: tw.NewSymbols(tw.StyleMarkdown),
		}))
	} else {
		opts = append(opts, tablewriter.WithRendition(tw.Rendition{
			Symbols: tw.NewSymbols(tw.StyleASCII),
		}))
	}

	w.writer = tablewriter.NewTable(w.writeOpts.OutStream, opts...)

	headerArgs := make([]any, len(columns))
	for i, col := range columns {
		headerArgs[i] = col
	}
	w.writer.Header(headerArgs...)

	w.results = make([]any, len(columns))

	return nil
}

// isNumericType reports whether a SQL/database column type represents a numeric value.
func isNumericType(dbType string) bool {
	t := strings.ToLower(strings.TrimSpace(dbType))
	if idx := strings.IndexByte(t, '('); idx != -1 {
		t = strings.TrimSpace(t[:idx])
	}
	switch t {
	case "int", "integer", "tinyint", "smallint", "mediumint", "bigint",
		"int2", "int4", "int8", "uint", "uint8", "uint16", "uint32", "uint64",
		"float", "float4", "float8", "real", "double", "double precision",
		"numeric", "decimal", "number", "smallserial", "serial", "bigserial":
		return true
	default:
		return false
	}
}

// WriteRow appends one row to the table.
func (w *TWWriter) WriteRow(values []any, columns []string) error {
	for i, col := range values {
		str := ValString(col)
		if w.markdown {
			str = strings.ReplaceAll(str, `|`, `\|`)
		}
		if col == nil && w.needNULL {
			str = w.outNULL
		}
		w.results[i] = str
	}

	return w.writer.Append(w.results...)
}

// PostWrite renders the table.
func (w *TWWriter) PostWrite() error {
	return w.writer.Render()
}
