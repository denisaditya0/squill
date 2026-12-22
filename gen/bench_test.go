package gen_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/denisaditya0/squill/gen"
)

// Thresholds are informational (benchmarks are local/internal only, per
// AGENTS.md); they exist so wide-catalog regressions are visible.

func wideHarvestTSV(cols int) []byte {
	var b bytes.Buffer
	b.WriteString("#squill-harvest/1\n#dialect\tpostgresql\n")
	for i := 0; i < cols; i++ {
		fmt.Fprintf(&b, "public\twide\tc%d\ttext\t0\t0\t%d\n", i, i+1)
	}
	return b.Bytes()
}

func wideDDL(tables, cols int) []byte {
	var b bytes.Buffer
	for t := 0; t < tables; t++ {
		fmt.Fprintf(&b, "CREATE TABLE t%d (\n", t)
		for c := 0; c < cols; c++ {
			fmt.Fprintf(&b, "  c%d bigint,\n", c)
		}
		fmt.Fprintf(&b, "  PRIMARY KEY (c0)\n);\n")
	}
	return b.Bytes()
}

func wideSchema(tables, cols int) gen.Schema {
	ns := gen.Namespace{Name: "public"}
	for t := 0; t < tables; t++ {
		tbl := gen.Table{Name: fmt.Sprintf("t%d", t), PrimaryKey: []string{"c0"}}
		for c := 0; c < cols; c++ {
			sqlType := "bigint"
			if c%2 == 1 {
				sqlType = "text"
			}
			tbl.Columns = append(tbl.Columns, gen.Column{Name: fmt.Sprintf("c%d", c), SQLType: sqlType})
		}
		ns.Tables = append(ns.Tables, tbl)
	}
	return gen.Schema{Dialect: "postgresql", Names: []gen.Namespace{ns}}
}

func BenchmarkParseHarvestWide(b *testing.B) {
	src := wideHarvestTSV(10000)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := gen.ParseHarvest(src, "postgresql"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseDDLWide(b *testing.B) {
	src := wideDDL(500, 12)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := gen.ParseDDL(src, "postgresql"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGenerateWide(b *testing.B) {
	tm, err := gen.ParseTypeMap([]byte(`{"dialect":"postgresql","types":[
		{"sql":"bigint","go":"int64"},
		{"sql":"text","go":"string"}
	]}`))
	if err != nil {
		b.Fatal(err)
	}
	s := wideSchema(4, 2000)
	cfg := gen.Config{Dialect: "postgresql", Package: "dbschema", TypeMap: tm}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := gen.Generate(s, cfg); err != nil {
			b.Fatal(err)
		}
	}
}
