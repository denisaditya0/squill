package exec

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/denisaditya0/squill"
)

var scannerIface = reflect.TypeOf((*sql.Scanner)(nil)).Elem()

type structFieldInfo struct {
	index []int
	name  string
}

type structPlan struct {
	fields []structFieldInfo
	exact  map[string]int
	folded map[string]int
}

type structPlanEntry struct {
	plan *structPlan
	err  error
}

var structPlans sync.Map // reflect.Type -> structPlanEntry

func getStructPlan(t reflect.Type) (*structPlan, error) {
	if v, ok := structPlans.Load(t); ok {
		e := v.(structPlanEntry)
		return e.plan, e.err
	}
	plan, err := buildStructPlan(t)
	entry := structPlanEntry{plan: plan, err: err}
	actual, _ := structPlans.LoadOrStore(t, entry)
	e := actual.(structPlanEntry)
	return e.plan, e.err
}

func buildStructPlan(t reflect.Type) (*structPlan, error) {
	if t.Kind() == reflect.Pointer {
		return nil, fmt.Errorf("exec.StructScan: %s is a pointer; pass a struct type", t)
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("exec.StructScan: %s is not a struct type", t)
	}
	p := &structPlan{
		exact:  make(map[string]int),
		folded: make(map[string]int),
	}
	if err := collectStructFields(t, nil, p); err != nil {
		return nil, err
	}
	return p, nil
}

func isSQLScanner(t reflect.Type) bool {
	if t.Implements(scannerIface) {
		return true
	}
	return t.Kind() != reflect.Pointer && reflect.PointerTo(t).Implements(scannerIface)
}

func collectStructFields(t reflect.Type, prefix []int, p *structPlan) error {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		idx := append(append([]int(nil), prefix...), i)
		tag := sf.Tag.Get("db")
		if tag == "-" {
			continue
		}
		name := strings.TrimSpace(strings.Split(tag, ",")[0])

		// Anonymous embedded structs (including *Struct) are flattened so their
		// fields map like top-level fields, unless a db tag names the field or
		// the type itself is a sql.Scanner.
		if sf.Anonymous && name == "" && sf.PkgPath == "" {
			ft := sf.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct && !isSQLScanner(sf.Type) {
				if err := collectStructFields(ft, idx, p); err != nil {
					return err
				}
				continue
			}
		}

		if sf.PkgPath != "" {
			continue // unexported field
		}
		if name == "" {
			name = sf.Name
		}
		p.fields = append(p.fields, structFieldInfo{index: idx, name: name})
		n := len(p.fields) - 1
		p.exact[name] = n
		p.folded[strings.ToLower(name)] = n
	}
	return nil
}

func (p *structPlan) lookup(col string) (int, bool) {
	if i, ok := p.exact[col]; ok {
		return i, true
	}
	i, ok := p.folded[strings.ToLower(col)]
	return i, ok
}

// fieldByIndexAlloc resolves an index path, allocating nil embedded pointers
// along the way.
func fieldByIndexAlloc(v reflect.Value, index []int) (reflect.Value, error) {
	for i, x := range index {
		if i > 0 {
			if v.Kind() == reflect.Pointer {
				if v.IsNil() {
					if !v.CanSet() {
						return reflect.Value{}, fmt.Errorf("exec.StructScan: embedded pointer field %s is not settable", v.Type())
					}
					v.Set(reflect.New(v.Type().Elem()))
				}
				v = v.Elem()
			}
		}
		v = v.Field(x)
	}
	return v, nil
}

// StructScan returns a ScanFunc[T] that scans one row into a struct T. Fields
// are matched to columns by a `db:"name"` tag (preferred) or the Go field name,
// case-insensitively. Anonymous embedded structs are flattened, `db:"-"`
// skips a field, and pointer fields / sql.Scanner fields handle NULLs. Columns
// with no matching field are an error so schema drift is not silent; struct
// fields with no column remain zero-valued.
//
// Use it with All:
//
//	users, err := exec.All[User](ctx, db, stmt, exec.StructScan[User])
func StructScan[T any](rows *sql.Rows) (T, error) {
	var zero T
	t := reflect.TypeOf(&zero).Elem()
	plan, err := getStructPlan(t)
	if err != nil {
		return zero, err
	}
	cols, err := rows.Columns()
	if err != nil {
		return zero, err
	}
	v := reflect.ValueOf(&zero).Elem()
	dest := make([]any, len(cols))
	for i, col := range cols {
		fi, ok := plan.lookup(col)
		if !ok {
			return zero, fmt.Errorf("exec.StructScan: no field on %s for column %q (add a `db` tag)", t, col)
		}
		fv, err := fieldByIndexAlloc(v, plan.fields[fi].index)
		if err != nil {
			return zero, err
		}
		if !fv.CanAddr() {
			return zero, fmt.Errorf("exec.StructScan: field for column %q on %s is not addressable", col, t)
		}
		dest[i] = fv.Addr().Interface()
	}
	if err := rows.Scan(dest...); err != nil {
		return zero, err
	}
	return zero, nil
}

// StructAll renders stmt, executes it and scans every row into T using
// StructScan.
func StructAll[T any](ctx context.Context, r Runner, stmt squill.Statement) ([]T, error) {
	return All(ctx, r, stmt, StructScan[T])
}

// StructOne renders stmt, executes it and scans the first row into T using
// StructScan. It returns sql.ErrNoRows when the query returned no rows and
// ignores additional rows, matching database/sql's QueryRow convention.
func StructOne[T any](ctx context.Context, r Runner, stmt squill.Statement) (T, error) {
	var zero T
	rows, err := Query(ctx, r, stmt)
	if err != nil {
		return zero, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return zero, err
		}
		return zero, sql.ErrNoRows
	}
	v, err := StructScan[T](rows)
	if err != nil {
		return zero, err
	}
	if err := rows.Err(); err != nil {
		return zero, err
	}
	return v, nil
}
