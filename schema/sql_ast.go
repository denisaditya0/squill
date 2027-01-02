package schema

// StatementKind classifies a parsed statement for the advisor/lint layers.
type StmtKind int

const (
	StmtSelect StmtKind = iota
	StmtInsert
	StmtUpdate
	StmtDelete
	StmtValues
	StmtWith
)

// SQLStmt is a parsed statement. Concrete types: *SelectStmt, *InsertStmt,
// *UpdateStmt, *DeleteStmt, *ValuesStmt (wrapping a With uses WithClause).
type SQLStmt interface {
	Kind() StmtKind
}

// WithClause names a CTE wrapping a statement.
type WithClause struct {
	Name         string
	Columns      []string
	Query        SQLStmt
	Recursive    bool
	Materialized *bool // nil = unspecified
}

// SelectStmt is a parsed SELECT (possibly wrapped in WITH).
type SelectStmt struct {
	With        []WithClause
	Distinct    bool
	DistinctOn  []Expr
	Projections []Projection
	From        []FromItem
	Joins       []JoinClause
	Where       Expr
	GroupBy     []Expr
	Having      Expr
	Order       []OrderTerm
	Limit       Expr
	Offset      Expr
	Locking     string // "FOR UPDATE"/"FOR SHARE"/...
	LockingOf   []string
	LockingWait string // "SKIP LOCKED"/"NOWAIT"/""

	// Set operations: UNION/INTERSECT/EXCEPT chaining.
	SetOp    string
	SetAll   bool
	SetRight SQLStmt
}

func (s *SelectStmt) Kind() StmtKind { return StmtSelect }

// JoinClause is one JOIN between FROM sources.
type JoinClause struct {
	Kind   string // "INNER"/"LEFT"/"RIGHT"/"FULL"/"CROSS"/"NATURAL"
	Target FromItem
	On     Expr
	Using  []string
}

// Projection is one SELECT-list entry.
type Projection struct {
	Expr  Expr
	Alias string
	Star  bool   // bare * (Expr nil)
	Table string // t.* (Star true, Table non-empty)
}

// FromItem is one table or derived-table source.
type FromItem struct {
	Table   string // table name (possibly schema-qualified as written)
	Alias   string
	Sub     SQLStmt // non-nil for derived tables
	Lateral bool
}

// OrderTerm is one ORDER BY entry.
type OrderTerm struct {
	Expr  Expr
	Desc  bool
	Nulls string // "FIRST"/"LAST"/""
}

// InsertStmt is a parsed INSERT (or INSERT ... SELECT).
type InsertStmt struct {
	With       []WithClause
	Table      string
	Columns    []string
	Rows       [][]Expr // VALUES rows (nil when Select is set)
	Select     SQLStmt  // INSERT ... SELECT
	Returning  []Expr
	Conflict   *ConflictClause
	Ignore     bool   // INSERT IGNORE / INSERT OR IGNORE
	OrReplace  bool   // INSERT OR REPLACE / REPLACE INTO
	OrConflict string // SQLite OR keyword: "REPLACE"/"IGNORE"/...
}

func (s InsertStmt) Kind() StmtKind { return StmtInsert }

// ConflictClause is ON CONFLICT (...) / ON DUPLICATE KEY UPDATE tail.
type ConflictClause struct {
	Target      []string
	Action      string // "DO NOTHING"/"DO UPDATE"/"DUPLICATE KEY"
	Assignments []AssignPair
	Where       Expr
	MySQL       bool // ON DUPLICATE KEY UPDATE
}

// UpdateStmt is a parsed UPDATE.
type UpdateStmt struct {
	With      []WithClause
	Table     string
	Alias     string
	Sets      []AssignPair
	From      []FromItem
	Where     Expr
	Returning []Expr
}

func (s UpdateStmt) Kind() StmtKind { return StmtUpdate }

// AssignPair is one SET column = expr.
type AssignPair struct {
	Column string
	Value  Expr
}

// DeleteStmt is a parsed DELETE.
type DeleteStmt struct {
	With      []WithClause
	Table     string
	Alias     string
	Using     []FromItem
	Where     Expr
	Returning []Expr
}

func (s DeleteStmt) Kind() StmtKind { return StmtDelete }

// ValuesStmt is a standalone VALUES list.
type ValuesStmt struct {
	Rows [][]Expr
}

func (s ValuesStmt) Kind() StmtKind { return StmtValues }

// Expr is a parsed expression. Concrete types below.
type Expr interface{ expr() }

type LiteralExpr struct{ Kind, Text string } // null/true/false/number/string/param/identifier
func (LiteralExpr) expr()                    {}

type ParamExpr struct {
	Index int
	Style string
}

func (ParamExpr) expr() {}

type ColumnExpr struct{ Table, Name string }

func (ColumnExpr) expr() {}

type BinaryExpr struct {
	Op          string
	Left, Right Expr
}

func (BinaryExpr) expr() {}

type UnaryExpr struct {
	Op      string
	Operand Expr
}

func (UnaryExpr) expr() {}

type FuncExpr struct {
	Name     string
	Args     []Expr
	Distinct bool
	Star     bool
}

func (FuncExpr) expr() {}

type CaseExpr struct {
	Whens []caseWhen
	Else  Expr
}

func (CaseExpr) expr() {}

type caseWhen struct{ Cond, Val Expr }

type CastExpr struct {
	Type     string
	Val      Expr
	Postgres bool
}

func (CastExpr) expr() {}

type SubqueryExpr struct{ Query SQLStmt }

func (SubqueryExpr) expr() {}

type InExpr struct {
	Left     Expr
	Right    []Expr // list form
	Subquery SQLStmt
	Negated  bool
}

func (InExpr) expr() {}

type BetweenExpr struct {
	Left, Low, High Expr
	Negated         bool
}

func (BetweenExpr) expr() {}

type IsExpr struct {
	Left    Expr
	Negated bool
	What    string
}                    // "NULL"/"TRUE"/"FALSE"
func (IsExpr) expr() {}

type ArrayExpr struct{ Items []Expr }

func (ArrayExpr) expr() {}

type ExtractExpr struct {
	Field string
	Val   Expr
}

func (ExtractExpr) expr() {}
