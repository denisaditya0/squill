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
	Where       Expr
	GroupBy     []Expr
	Having      Expr
	Order       []OrderTerm
	Limit       Expr
	Offset      Expr
	Locking     string // "FOR UPDATE"/"FOR SHARE"/...
	LockingOf   []string
	LockingWait string // "SKIP LOCKED"/"NOWAIT"/""
}

func (s *SelectStmt) Kind() StmtKind { return StmtSelect }

// Projection is one SELECT-list entry.
type Projection struct {
	Expr  Expr
	Alias string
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
	With      []WithClause
	Table     string
	Columns   []string
	Rows      [][]Expr // VALUES rows (nil when Select is set)
	Select    SQLStmt  // INSERT ... SELECT
	Returning []Expr
	Conflict  string // "DO NOTHING"/"DO UPDATE" raw text, if present
}

func (s InsertStmt) Kind() StmtKind { return StmtInsert }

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

type literalExpr struct{ Kind, Text string } // null/true/false/number/string/param/identifier
func (literalExpr) expr()                    {}

type paramExpr struct {
	Index int
	Style string
}

func (paramExpr) expr() {}

type columnExpr struct{ Table, Name string }

func (columnExpr) expr() {}

type binaryExpr struct {
	Op          string
	Left, Right Expr
}

func (binaryExpr) expr() {}

type unaryExpr struct {
	Op      string
	Operand Expr
}

func (unaryExpr) expr() {}

type funcExpr struct {
	Name     string
	Args     []Expr
	Distinct bool
	Star     bool
}

func (funcExpr) expr() {}

type caseExpr struct {
	Whens []caseWhen
	Else  Expr
}

func (caseExpr) expr() {}

type caseWhen struct{ Cond, Val Expr }

type castExpr struct {
	Type     string
	Val      Expr
	Postgres bool
}

func (castExpr) expr() {}

type subqueryExpr struct{ Query SQLStmt }

func (subqueryExpr) expr() {}

type inExpr struct {
	Left     Expr
	Right    []Expr // list form
	Subquery SQLStmt
	Negated  bool
}

func (inExpr) expr() {}

type betweenExpr struct {
	Left, Low, High Expr
	Negated         bool
}

func (betweenExpr) expr() {}

type isExpr struct {
	Left    Expr
	Negated bool
	What    string
}                    // "NULL"/"TRUE"/"FALSE"
func (isExpr) expr() {}

type arrayExpr struct{ Items []Expr }

func (arrayExpr) expr() {}
