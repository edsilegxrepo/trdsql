//nolint:goconst
package trdsql

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"strings"
	"sync"
)

// extToFormat is a map of file extensions to formats.
var extToFormat map[string]Format = map[string]Format{
	"CSV":    CSV,
	"LTSV":   LTSV,
	"JSON":   JSON,
	"JSONL":  JSON,
	"YAML":   YAML,
	"YML":    YAML,
	"TBLN":   TBLN,
	"TSV":    TSV,
	"PSV":    PSV,
	"WIDTH":  WIDTH,
	"TEXT":   TEXT,
	"LOGFMT": LOGFMT,
}

// ReaderFunc is a function that creates a new Reader.
type ReaderFunc func(io.Reader, *ReadOpts) (Reader, error)

// readerFuncs maps formats to their corresponding ReaderFunc.
var readerFuncs = map[Format]ReaderFunc{
	CSV: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewCSVReader(reader, opts)
	},
	LTSV: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewLTSVReader(reader, opts)
	},
	JSON: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewJSONReader(reader, opts)
	},
	YAML: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewYAMLReader(reader, opts)
	},
	TBLN: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewTBLNReader(reader, opts)
	},
	TSV: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewTSVReader(reader, opts)
	},
	PSV: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewPSVReader(reader, opts)
	},
	WIDTH: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewGWReader(reader, opts)
	},
	TEXT: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewTextReader(reader, opts)
	},
	LOGFMT: func(reader io.Reader, opts *ReadOpts) (Reader, error) {
		return NewLogfmtReader(reader, opts)
	},
}

var (
	// extFormat is the next format number to be assigned.
	extFormat Format = 100
	// registerMux is a mutex to protect access to the register.
	registerMux = &sync.Mutex{}
)

func RegisterReaderFunc(ext string, readerFunc ReaderFunc) {
	registerMux.Lock()
	defer registerMux.Unlock()
	extToFormat[ext] = extFormat
	readerFuncs[extFormat] = readerFunc
	extFormat++
}

// Reader wraps a tabular file reader.
type Reader interface {
	// Names returns column names.
	Names() ([]string, error)
	// Types returns column types.
	Types() ([]string, error)
	// PreReadRow returns pre-read rows.
	PreReadRow() [][]any
	// ReadRow reads the next row.
	ReadRow(row []any) ([]any, error)
}

// ReadOpts represents options that determine the behavior of the reader.
type ReadOpts struct {
	// InDelimiter is the field delimiter.
	// default is ','
	InDelimiter string

	// InNULL is a string to replace with NULL.
	InNULL string

	// InJQuery is a jq expression.
	InJQuery string

	// InFormat is the input format.
	// The supported format is CSV/LTSV/JSON/TBLN.
	InFormat   Format
	realFormat Format

	// InPreRead is the number of rows to read ahead.
	// CSV/LTSV reads the specified number of rows to
	// determine the number of columns.
	InPreRead int

	// InSkip is the number of rows to skip.
	// Skip reading specified number of lines.
	InSkip int

	// InLimitRead limits reading to pre-read rows.
	InLimitRead bool

	// InHeader is true if there is a header.
	// It is used as a column name.
	InHeader bool
	// InNeedNULL is true, replace InNULL with NULL.
	InNeedNULL bool

	// IsTemporary indicates whether to create a temporary table.
	// default is true.
	IsTemporary bool

	// InRowNumber indicates whether to add a row number column.
	InRowNumber bool

	// InTypes maps column names to explicit SQL column type overrides.
	InTypes map[string]string
}

// NewReadOpts returns a ReadOpts.
func NewReadOpts(options ...ReadOpt) *ReadOpts {
	readOpts := &ReadOpts{
		InFormat:    GUESS,
		InPreRead:   1,
		InLimitRead: false,
		InSkip:      0,
		InDelimiter: ",",
		InHeader:    false,
		IsTemporary: true,
		InJQuery:    "",
		InNeedNULL:  false,
		InNULL:      "",
	}
	for _, option := range options {
		option(readOpts)
	}
	return readOpts
}

// ReadOpt is a functional option for ReadOpts.
type ReadOpt func(*ReadOpts)

// InFormat sets the input format.
func InFormat(f Format) ReadOpt {
	return func(args *ReadOpts) {
		args.InFormat = f
	}
}

// InPreRead sets the number of rows to read ahead.
func InPreRead(p int) ReadOpt {
	return func(args *ReadOpts) {
		args.InPreRead = p
	}
}

func InLimitRead(p bool) ReadOpt {
	return func(args *ReadOpts) {
		args.InLimitRead = p
	}
}

// InJQ sets the jq expression.
func InJQ(p string) ReadOpt {
	return func(args *ReadOpts) {
		args.InJQuery = p
	}
}

// InSkip sets the number of rows to skip.
func InSkip(s int) ReadOpt {
	return func(args *ReadOpts) {
		args.InSkip = s
	}
}

// InDelimiter is the field delimiter.
func InDelimiter(d string) ReadOpt {
	return func(args *ReadOpts) {
		args.InDelimiter = d
	}
}

// InHeader is true if there is a header.
func InHeader(h bool) ReadOpt {
	return func(args *ReadOpts) {
		args.InHeader = h
	}
}

// InNeedNULL sets whether InNULL values should be replaced with NULL.
func InNeedNULL(n bool) ReadOpt {
	return func(args *ReadOpts) {
		args.InNeedNULL = n
	}
}

// InNULL sets the input string to replace with NULL.
func InNULL(s string) ReadOpt {
	return func(args *ReadOpts) {
		args.InNULL = s
	}
}

// IsTemporary sets whether to create a temporary table.
func IsTemporary(t bool) ReadOpt {
	return func(args *ReadOpts) {
		args.IsTemporary = t
	}
}

func InRowNumber(t bool) ReadOpt {
	return func(args *ReadOpts) {
		args.InRowNumber = t
	}
}

// InColumnTypes sets explicit SQL column type overrides keyed by column name.
func InColumnTypes(types map[string]string) ReadOpt {
	return func(args *ReadOpts) {
		args.InTypes = maps.Clone(types)
	}
}

var (
	// ErrInvalidColumnType is returned when an explicit column type override is malformed or unsupported.
	ErrInvalidColumnType = errors.New("invalid column type")

	allowedColumnTypes = map[string]bool{
		"int": true, "integer": true, "tinyint": true, "smallint": true, "mediumint": true, "bigint": true,
		"int2": true, "int4": true, "int8": true,
		"float": true, "float4": true, "float8": true, "real": true, "double": true,
		"numeric": true, "decimal": true,
		"text": true, "varchar": true, "char": true,
		"bool": true, "boolean": true,
		"date": true, "time": true, "timestamp": true, "timestamptz": true, "blob": true,
	}
)

// ParseColumnTypes parses a comma-separated list of "column:type" specifications
// and validates each type against an allowlist of safe SQL types.
func ParseColumnTypes(spec string) (map[string]string, error) {
	result := make(map[string]string)
	if strings.TrimSpace(spec) == "" {
		return result, nil
	}
	for entry := range strings.SplitSeq(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		col, typ, ok := strings.Cut(entry, ":")
		col = strings.TrimSpace(col)
		typ = strings.ToLower(strings.TrimSpace(typ))
		if !ok || col == "" || !allowedColumnTypes[typ] {
			return nil, fmt.Errorf("%w: %q", ErrInvalidColumnType, entry)
		}
		result[col] = typ
	}
	return result, nil
}

func applyColumnTypes(names, types []string, overrides map[string]string) ([]string, error) {
	if len(overrides) == 0 {
		return types, nil
	}
	out := make([]string, len(types))
	copy(out, types)
	matched := make(map[string]bool, len(overrides))
	for i, name := range names {
		if i >= len(out) {
			break
		}
		if typ, ok := overrides[name]; ok {
			norm := strings.ToLower(strings.TrimSpace(typ))
			if !allowedColumnTypes[norm] {
				return nil, fmt.Errorf("%w: %q", ErrInvalidColumnType, typ)
			}
			out[i] = norm
			matched[name] = true
		}
	}
	for col := range overrides {
		if !matched[col] {
			debug.Printf("column type override %q did not match any column", col)
		}
	}
	return out, nil
}

type errReader struct {
	err error
}

func (e errReader) Read([]byte) (int, error) {
	return 0, e.err
}

// stripUTF8BOM strips a leading UTF-8 Byte Order Mark (0xEF, 0xBB, 0xBF) if present.
func stripUTF8BOM(r io.Reader) io.Reader {
	var buf [3]byte //nolint:mnd
	n, err := io.ReadAtLeast(r, buf[:], len(buf))
	if n == len(buf) && buf[0] == 0xEF && buf[1] == 0xBB && buf[2] == 0xBF {
		return r
	}
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		if n == 0 {
			return errReader{err: err}
		}
		return io.MultiReader(bytes.NewReader(buf[:n]), errReader{err: err})
	}
	if n == 0 && err != nil {
		return r
	}
	return io.MultiReader(bytes.NewReader(buf[:n]), r)
}

// NewReader returns a Reader interface
// depending on the file to be imported.
// Any leading UTF-8 BOM (0xEF, 0xBB, 0xBF) is stripped before reading.
func NewReader(reader io.Reader, readOpts *ReadOpts) (Reader, error) {
	if reader == nil {
		return nil, ErrNoReader
	}
	readerFunc, ok := readerFuncs[readOpts.realFormat]
	if !ok {
		return nil, ErrUnknownFormat
	}

	return readerFunc(stripUTF8BOM(reader), readOpts)
}

func skipRead(r Reader, skipNum int) {
	skip := make([]any, 1)
	for range skipNum {
		row, err := r.ReadRow(skip)
		if err != nil {
			log.Printf("ERROR: skip error %s", err)
			break
		}
		debug.Printf("Skip row:%s\n", row)
	}
}
