package squill

// StatementKind classifies a Statement for routing (read vs write) without
// parsing SQL text. It is deliberately conservative: a statement that is not
// provably read-only is not reported as a read, and a custom or unknown
// statement is KindUnknown.
type StatementKind int

const (
	KindUnknown StatementKind = iota
	KindSelect
	KindInsert
	KindUpdate
	KindDelete
	KindDDL
)

func (k StatementKind) String() string {
	switch k {
	case KindSelect:
		return "select"
	case KindInsert:
		return "insert"
	case KindUpdate:
		return "update"
	case KindDelete:
		return "delete"
	case KindDDL:
		return "ddl"
	default:
		return "unknown"
	}
}

// ReadOnly reports whether the statement is known to be read-only. Only
// KindSelect counts: DDL and the DML kinds can modify data, and KindUnknown
// must be treated as a write by a transport.
func (k StatementKind) ReadOnly() bool { return k == KindSelect }

// statementKinder is implemented by the built-in builders. It is optional, so
// an external Statement keeps compiling and is classified as KindUnknown.
type statementKinder interface {
	statementKind() StatementKind
}

// StatementKindOf reports the kind of a built-in statement. It never inspects
// SQL text and returns KindUnknown for a nil or external statement, so callers
// treat anything unrecognised conservatively:
//
//	switch squill.StatementKindOf(stmt) {
//	case squill.KindSelect: // read-only replica / cache path
//	default:                // write or unknown: primary, stricter timeout
//	}
//
// CTEs are part of the classification: a WITH that carries a data-modifying
// statement, DDL or an unclassifiable body makes the whole statement that kind
// (or KindUnknown), never KindSelect.
func StatementKindOf(s Statement) StatementKind {
	if s == nil {
		return KindUnknown
	}
	if k, ok := s.(statementKinder); ok {
		return k.statementKind()
	}
	return KindUnknown
}

// kindOfNode classifies a node that may be a statement (a CTE body or a union
// branch is stored as Expr).
func kindOfNode(v any) StatementKind {
	if k, ok := v.(statementKinder); ok {
		return k.statementKind()
	}
	return KindUnknown
}

// cteKind folds the CTEs attached to a statement: KindSelect only when every
// body is read-only, otherwise the first non-read kind (or Unknown).
func cteKind(ctes []*CTE) StatementKind {
	for _, c := range ctes {
		if c == nil {
			continue
		}
		if k := kindOfNode(c.query); k != KindSelect {
			return k
		}
	}
	return KindSelect
}

// SelectBuilder promotes a non-read CTE, so a WITH prefix cannot hide a write
// behind a SELECT.
func (s *SelectBuilder) statementKind() StatementKind { return cteKind(s.with) }

func (*InsertBuilder) statementKind() StatementKind { return KindInsert }
func (*UpdateBuilder) statementKind() StatementKind { return KindUpdate }
func (*DeleteBuilder) statementKind() StatementKind { return KindDelete }

func (*CreateTableBuilder) statementKind() StatementKind    { return KindDDL }
func (*CreateTableAsBuilder) statementKind() StatementKind  { return KindDDL }
func (*DropTableBuilder) statementKind() StatementKind      { return KindDDL }
func (*TruncateBuilder) statementKind() StatementKind       { return KindDDL }
func (*CreateIndexBuilder) statementKind() StatementKind    { return KindDDL }
func (*DropIndexBuilder) statementKind() StatementKind      { return KindDDL }
func (*AlterTableBuilder) statementKind() StatementKind     { return KindDDL }
func (*CreateViewBuilder) statementKind() StatementKind     { return KindDDL }
func (*DropViewBuilder) statementKind() StatementKind       { return KindDDL }
func (*CreateSequenceBuilder) statementKind() StatementKind { return KindDDL }
func (*DropSequenceBuilder) statementKind() StatementKind   { return KindDDL }
func (*CreateSchemaBuilder) statementKind() StatementKind   { return KindDDL }
func (*DropSchemaBuilder) statementKind() StatementKind     { return KindDDL }

// ValuesBuilder is a standalone VALUES row constructor: read-only, classified
// with KindSelect (the transport's read path), not DDL.
func (*ValuesBuilder) statementKind() StatementKind { return KindSelect }

// UnionBuilder is read-only when every branch and every CTE is; a DML branch
// (which the builder does not itself produce) is promoted instead of hidden.
func (u *UnionBuilder) statementKind() StatementKind {
	if k := cteKind(u.with); k != KindSelect {
		return k
	}
	for _, p := range u.parts {
		if k := kindOfNode(p.q); k != KindSelect {
			return k
		}
	}
	return KindSelect
}
