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
	// deep marks a field reached through an embedded pointer, which
	// fieldByIndexAlloc allocates per row. Destinations for deep fields must be
	// re-bound after the row value is zeroed.
	deep bool
}

// colShape is the column-to-field mapping for one result-set shape. Several
// queries (or the same query with different projections) can share a struct
// type, so the shape is cached separately from the field plan.
type colShape struct {
	idx  []int // structPlan.fields index per column
	deep []int // column positions in idx that must be re-bound per row
}

type structPlan struct {
	fields []structFieldInfo
	exact  map[string]int
	folded map[string]int

	mu     sync.RWMutex
	shapes map[string]*colShape
}

// maxCachedShapes bounds the per-type shape cache. Generated SQL rarely
// produces more than a handful of projections per type; anything past this is
// resolved without caching rather than growing without limit.
const maxCachedShapes = 32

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
		shapes: make(map[string]*colShape),
	}
	if err := collectStructFields(t, nil, p, false); err != nil {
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

func collectStructFields(t reflect.Type, prefix []int, p *structPlan, deep bool) error {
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
			childDeep := deep
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
				childDeep = true
			}
			if ft.Kind() == reflect.Struct && !isSQLScanner(sf.Type) {
				if err := collectStructFields(ft, idx, p, childDeep); err != nil {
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
		p.fields = append(p.fields, structFieldInfo{index: idx, name: name, deep: deep})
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

// shape resolves cols against the field plan, caching the result per column
// signature. Column names cannot contain NUL, so the joined string is an exact
// key; no hash-collision verification is needed.
func (p *structPlan) shape(cols []string, t reflect.Type) (*colShape, error) {
	key := strings.Join(cols, "\x00")

	p.mu.RLock()
	s, ok := p.shapes[key]
	p.mu.RUnlock()
	if ok {
		return s, nil
	}

	s = &colShape{idx: make([]int, len(cols))}
	for i, col := range cols {
		fi, ok := p.lookup(col)
		if !ok {
			return nil, fmt.Errorf("exec.StructScan: no field on %s for column %q (add a `db` tag)", t, col)
		}
		s.idx[i] = fi
		if p.fields[fi].deep {
			s.deep = append(s.deep, i)
		}
	}

	p.mu.Lock()
	if len(p.shapes) < maxCachedShapes {
		p.shapes[key] = s
	}
	p.mu.Unlock()
	return s, nil
}

// bind points dest at the fields of v selected by sh. A nil pick binds every
// column; otherwise only the listed column positions are (re)bound.
func (p *structPlan) bind(sh *colShape, v reflect.Value, dest []any, pick []int, t reflect.Type, cols []string) error {
	bindAt := func(i int) error {
		fi := sh.idx[i]
		fv, err := fieldByIndexAlloc(v, p.fields[fi].index)
		if err != nil {
			return err
		}
		if !fv.CanAddr() {
			return fmt.Errorf("exec.StructScan: field for column %q on %s is not addressable", cols[i], t)
		}
		dest[i] = fv.Addr().Interface()
		return nil
	}
	if pick == nil {
		for i := range sh.idx {
			if err := bindAt(i); err != nil {
				return err
			}
		}
		return nil
	}
	for _, i := range pick {
		if err := bindAt(i); err != nil {
			return err
		}
	}
	return nil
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
	sh, err := plan.shape(cols, t)
	if err != nil {
		return zero, err
	}
	v := reflect.ValueOf(&zero).Elem()
	dest := make([]any, len(sh.idx))
	if err := plan.bind(sh, v, dest, nil, t, cols); err != nil {
		return zero, err
	}
	if err := rows.Scan(dest...); err != nil {
		return zero, err
	}
	return zero, nil
}

// StructAll renders stmt, executes it and scans every row into T using
// StructScan.
//
// Unlike calling StructScan per row, StructAll resolves the column mapping once
// per result set and reuses one destination slice across rows, so steady-state
// scanning allocates only the returned structs. Fields reached through an
// embedded pointer are still allocated per row.
func StructAll[T any](ctx context.Context, r Runner, stmt squill.Statement) ([]T, error) {
	rows, err := Query(ctx, r, stmt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var zero T
	t := reflect.TypeOf(&zero).Elem()
	plan, err := getStructPlan(t)
	if err != nil {
		return nil, err
	}
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var (
		out  []T
		cur  T
		sh   *colShape
		dest []any
	)
	v := reflect.ValueOf(&cur).Elem()
	for rows.Next() {
		if sh == nil {
			if sh, err = plan.shape(cols, t); err != nil {
				return nil, err
			}
			dest = make([]any, len(sh.idx))
			if err := plan.bind(sh, v, dest, nil, t, cols); err != nil {
				return nil, err
			}
		}
		// Zeroing keeps dest valid (same memory) and clears values for columns
		// the row does not cover, but drops embedded pointers, so those
		// destinations are re-bound.
		cur = zero
		if len(sh.deep) > 0 {
			if err := plan.bind(sh, v, dest, sh.deep, t, cols); err != nil {
				return nil, err
			}
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, cur)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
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
