package squill

import (
	"errors"
	"strings"
	"testing"
)

func TestFuncSupportMatrixComplete(t *testing.T) {
	seen := make(map[Function]bool, len(AllFunctions))
	for _, fn := range AllFunctions {
		if seen[fn] {
			t.Errorf("duplicate AllFunctions entry %q", fn)
		}
		seen[fn] = true
		spec, ok := functionSpecs[fn]
		if !ok {
			t.Errorf("AllFunctions entry %q missing from functionSpecs", fn)
			continue
		}
		if spec.name == "" || !sqlNameRe.MatchString(spec.name) {
			t.Errorf("function %q has invalid standard name %q", fn, spec.name)
		}
	}
	if len(seen) != len(functionSpecs) {
		t.Errorf("AllFunctions has %d entries, functionSpecs has %d", len(seen), len(functionSpecs))
	}
	for _, d := range BuiltinDialects() {
		x, ok := d.(*dialect)
		if !ok {
			t.Fatalf("built-in dialect %q is not *dialect", d.Name())
		}
		row, ok := funcSupport[x.id]
		if !ok {
			t.Errorf("funcSupport missing row for dialect id %q", x.id)
			continue
		}
		for _, fn := range AllFunctions {
			cell, ok := row[fn]
			if !ok {
				t.Errorf("funcSupport[%q] missing function %q", x.id, fn)
				continue
			}
			switch cell.level {
			case SupportNative:
				if cell.write == nil && (cell.name == "" || !sqlNameRe.MatchString(cell.name)) {
					t.Errorf("native cell %q/%q has invalid name %q", x.id, fn, cell.name)
				}
			case SupportEmulated:
				if cell.write == nil {
					t.Errorf("emulated cell %q/%q has no core emitter", x.id, fn)
				}
			case SupportNone:
				// explicit gap cell, valid
			default:
				t.Errorf("cell %q/%q has invalid level %d", x.id, fn, cell.level)
			}
		}
	}
}

func TestFuncCallDefensiveCells(t *testing.T) {
	d := &dialect{
		name: "test",
		functionCells: map[Function]FunctionCell{
			FunctionLower: {Level: SupportNative},
			FunctionUpper: {Level: SupportEmulated},
			FunctionAbs:   {Level: SupportNone},
		},
	}
	cases := []struct {
		fn     Function
		reason string
	}{
		{FunctionLower, "no native spelling"},
		{FunctionUpper, "emulation is not available"},
		{FunctionAbs, "not supported by dialect test"},
	}
	for _, tc := range cases {
		_, _, err := render(d, funcCall{fn: tc.fn})
		var ue *UnsupportedFunctionError
		if !errors.As(err, &ue) {
			t.Errorf("%s: err = %T %v, want *UnsupportedFunctionError", tc.fn, err, err)
			continue
		}
		if ue.Function != tc.fn || ue.Dialect != "test" || ue.Reason != tc.reason {
			t.Errorf("%s: error = %+v, want reason %q", tc.fn, ue, tc.reason)
		}
	}
}

func TestFuncCallEmulatedCellWriter(t *testing.T) {
	const id dialectID = "test-emulated-cell"
	funcSupport[id] = map[Function]funcCell{
		FunctionLower: {
			level: SupportEmulated,
			write: func(c *ctx, e funcCall) {
				c.write("EMULATED(")
				writeExprList(c, e.args)
				c.writeByte(')')
			},
		},
	}
	t.Cleanup(func() { delete(funcSupport, id) })

	d := &dialect{name: "test-emulated", id: id, ph: placeholderDollar}
	sql, args, err := render(d, funcCall{fn: FunctionLower, args: []Expr{bindVal{v: "x"}}})
	if err != nil {
		t.Fatalf("emulated cell render: %v", err)
	}
	if sql != "EMULATED($1)" {
		t.Errorf("SQL = %q, want EMULATED($1)", sql)
	}
	if len(args) != 1 || args[0] != "x" {
		t.Errorf("args = %#v, want [x]", args)
	}
}

func TestFuncCallUnknownAndInvalid(t *testing.T) {
	_, _, err := render(Postgres, funcCall{fn: Function("bogus")})
	if err == nil {
		t.Fatal("expected unknown function error")
	}
	var ue *UnsupportedFunctionError
	if !errors.As(err, &ue) {
		t.Fatalf("expected *UnsupportedFunctionError, got %T: %v", err, err)
	}
	if ue.Function != Function("bogus") || ue.Dialect != "postgresql" || !strings.Contains(ue.Reason, "unknown function") {
		t.Errorf("error = %+v", ue)
	}

	_, _, err = render(Postgres, funcCall{fn: FunctionLower, args: []Expr{nil}})
	if err == nil || !strings.Contains(err.Error(), "nil function argument") {
		t.Fatalf("nil arg error = %v, want nil function argument", err)
	}

	if cell, ok := resolveFunctionCell(nil, FunctionLower); ok {
		t.Errorf("resolveFunctionCell(nil) = %+v, want not found", cell)
	}
}
