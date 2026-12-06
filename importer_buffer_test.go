//nolint:goconst
package trdsql

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestNewBufferImporter(t *testing.T) {
	type args struct {
		tableName string
		r         io.Reader
		options   []ReadOpt
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "test1",
			args: args{
				tableName: "test",
				r:         bytes.NewBufferString("test"),
				options:   []ReadOpt{InFormat(CSV)},
			},
			want:    "test",
			wantErr: false,
		},
		{
			name: "testErr",
			args: args{
				tableName: "testErr",
				r:         bytes.NewBufferString("testErr"),
				options:   []ReadOpt{InFormat(VF)},
			},
			want:    "testErr",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBufferImporter(tt.args.tableName, tt.args.r, tt.args.options...)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewBufferImporter() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != nil {
				if !reflect.DeepEqual(got.tableName, tt.want) {
					t.Errorf("NewBufferImporter() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestBufferImporter_Import(t *testing.T) {
	type fields struct {
		tableName string
		r         io.Reader
	}
	tests := []struct {
		name    string
		fields  fields
		query   string
		want    string
		wantErr bool
	}{
		{
			name: "test1",
			fields: fields{
				tableName: "test",
				r:         bytes.NewBufferString("test"),
			},
			query:   "",
			want:    "",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := Connect(DefaultDriver, "")
			if err != nil {
				t.Fatal(err)
			}
			db.Tx, err = db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			reader, err := NewCSVReader(tt.fields.r, NewReadOpts())
			if err != nil {
				t.Fatal(err)
			}
			i := &BufferImporter{
				tableName: tt.fields.tableName,
				Reader:    reader,
			}
			got, err := i.Import(db, tt.query)
			if (err != nil) != tt.wantErr {
				t.Errorf("BufferImporter.Import() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("BufferImporter.Import() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBufferImporter_UTF8BOMAndColumnTypes(t *testing.T) {
	csvWithBOM := "\xef\xbb\xbfEngine_name,price\nMySQL,10\nPostgres,2\n"
	importer, err := NewBufferImporter(
		"settings",
		strings.NewReader(csvWithBOM),
		InFormat(CSV),
		InHeader(true),
		InPreRead(3),
		InColumnTypes(map[string]string{"price": "int"}),
	)
	if err != nil {
		t.Fatalf("NewBufferImporter error: %v", err)
	}

	var out bytes.Buffer
	trd := NewTRDSQL(importer, NewExporter(NewWriter(OutStream(&out))))
	if err := trd.Exec("SELECT Engine_name, price FROM settings ORDER BY price"); err != nil {
		t.Fatalf("Exec error: %v", err)
	}
	want := "Postgres,2\nMySQL,10\n"
	if got := out.String(); got != want {
		t.Errorf("Exec output = %q, want %q", got, want)
	}
}

func TestParseColumnTypes_AndStripUTF8BOM(t *testing.T) {
	t.Run("ParseColumnTypes valid", func(t *testing.T) {
		got, err := ParseColumnTypes("id:INT, price : Decimal ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := map[string]string{"id": "int", "price": "decimal"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ParseColumnTypes = %v, want %v", got, want)
		}
	})

	t.Run("ParseColumnTypes invalid", func(t *testing.T) {
		for _, spec := range []string{"badformat", ":int", "id:int;DROP TABLE x", "id:unknown"} {
			if _, err := ParseColumnTypes(spec); err == nil {
				t.Errorf("expected error for %q, got nil", spec)
			}
		}
	})

	t.Run("stripUTF8BOM", func(t *testing.T) {
		cases := []struct {
			name string
			in   string
			want string
		}{
			{name: "with bom", in: "\xef\xbb\xbfa,b\n", want: "a,b\n"},
			{name: "without bom", in: "a,b\n", want: "a,b\n"},
			{name: "short", in: "ab", want: "ab"},
			{name: "empty", in: "", want: ""},
		}
		for _, tc := range cases {
			b, err := io.ReadAll(stripUTF8BOM(strings.NewReader(tc.in)))
			if err != nil {
				t.Fatalf("%s: ReadAll error: %v", tc.name, err)
			}
			if string(b) != tc.want {
				t.Errorf("%s: got %q, want %q", tc.name, string(b), tc.want)
			}
		}
	})

	t.Run("stripUTF8BOM preserves non-EOF error", func(t *testing.T) {
		wantErr := errors.New("disk read failed")
		src := io.MultiReader(strings.NewReader("ab"), errReader{err: wantErr})
		_, err := io.ReadAll(stripUTF8BOM(src))
		if !errors.Is(err, wantErr) {
			t.Errorf("expected error %v, got %v", wantErr, err)
		}
	})

	t.Run("InColumnTypes defensive clone", func(t *testing.T) {
		overrides := map[string]string{"price": "int"}
		opts := NewReadOpts(InColumnTypes(overrides))
		overrides["price"] = "text"
		if opts.InTypes["price"] != "int" {
			t.Errorf("expected cloned type \"int\", got %q", opts.InTypes["price"])
		}
	})

	t.Run("applyColumnTypes rejects disallowed type", func(t *testing.T) {
		_, err := applyColumnTypes([]string{"price"}, []string{"text"}, map[string]string{"price": "int;DROP TABLE x"})
		if !errors.Is(err, ErrInvalidColumnType) {
			t.Errorf("expected ErrInvalidColumnType, got %v", err)
		}
	})
}
