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
	if v == nil {
		return KindUnknown
	}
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

// builderKind keeps a typed-nil builder conservative (KindUnknown) instead of
// reporting the concrete kind or panicking on a dereference.
func builderKind[T any](b *T, k StatementKind) StatementKind {
	if b == nil {
		return KindUnknown
	}
	return k
}

// SelectBuilder promotes a non-read CTE, so a WITH prefix cannot hide a write
// behind a SELECT. SELECT ... INTO creates and populates a table (DDL), and a
// row-locking SELECT (FOR UPDATE/SHARE/...) needs a write-capable session, so
// neither is reported as a plain read.
func (s *SelectBuilder) statementKind() StatementKind {
	if s == nil {
		return KindUnknown
	}
	if s.into != "" {
		return KindDDL
	}
	if s.lockMode != lockNone {
		return KindUnknown
	}
	return cteKind(s.with)
}

func (b *InsertBuilder) statementKind() StatementKind {
	if b == nil {
		return KindUnknown
	}
	if k := cteKind(b.with); k != KindSelect {
		return k
	}
	return KindInsert
}

func (b *UpdateBuilder) statementKind() StatementKind {
	if b == nil {
		return KindUnknown
	}
	if k := cteKind(b.with); k != KindSelect {
		return k
	}
	return KindUpdate
}

func (b *DeleteBuilder) statementKind() StatementKind {
	if b == nil {
		return KindUnknown
	}
	if k := cteKind(b.with); k != KindSelect {
		return k
	}
	return KindDelete
}

func (b *CreateTableBuilder) statementKind() StatementKind    { return builderKind(b, KindDDL) }
func (b *CreateTableAsBuilder) statementKind() StatementKind  { return builderKind(b, KindDDL) }
func (b *DropTableBuilder) statementKind() StatementKind      { return builderKind(b, KindDDL) }
func (b *TruncateBuilder) statementKind() StatementKind       { return builderKind(b, KindDDL) }
func (b *CreateIndexBuilder) statementKind() StatementKind    { return builderKind(b, KindDDL) }
func (b *DropIndexBuilder) statementKind() StatementKind      { return builderKind(b, KindDDL) }
func (b *AlterTableBuilder) statementKind() StatementKind     { return builderKind(b, KindDDL) }
func (b *CreateViewBuilder) statementKind() StatementKind     { return builderKind(b, KindDDL) }
func (b *DropViewBuilder) statementKind() StatementKind       { return builderKind(b, KindDDL) }
func (b *CreateSequenceBuilder) statementKind() StatementKind { return builderKind(b, KindDDL) }
func (b *DropSequenceBuilder) statementKind() StatementKind   { return builderKind(b, KindDDL) }
func (b *CreateSchemaBuilder) statementKind() StatementKind   { return builderKind(b, KindDDL) }
func (b *DropSchemaBuilder) statementKind() StatementKind     { return builderKind(b, KindDDL) }

// ValuesBuilder is a standalone VALUES row constructor: read-only, classified
// with KindSelect (the transport's read path), not DDL.
func (v *ValuesBuilder) statementKind() StatementKind { return builderKind(v, KindSelect) }

// UnionBuilder is read-only when every branch and every CTE is; a DML branch
// (which the builder does not itself produce) is promoted instead of hidden.
func (u *UnionBuilder) statementKind() StatementKind {
	if u == nil {
		return KindUnknown
	}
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
