package squill

import (
	"errors"
	"fmt"
)

// RenderTo renders stmt for target d instead of the dialect it was built with.
// It is the cross-dialect retargeting entry point: the statement's source
// dialect is discovered from the builder (external Statement implementations
// that do not expose one fail closed), and the same single-pass renderer is
// used, so dialect capability cells decide support, emulation or a fail-closed
// error exactly as ToSQL does. Origin checks accept the builder's own factory
// as the source while still rejecting statements mixed from another factory.
//
// It returns no SQL when the target cannot render the statement (for example
// *UnsupportedError, *UnsupportedFunctionError or *DialectMismatchError). Use
// CheckPortability to get the complete issue list without rendering errors
// for raw/Func calls.
func RenderTo(d Dialect, stmt Statement) (string, []any, error) {
	if d == nil {
		return "", nil, errors.New("squill: RenderTo: nil target dialect")
	}
	src, n, err := resolveStatement(stmt, "RenderTo")
	if err != nil {
		return "", nil, err
	}
	return renderDialect(d, src, nil, n)
}

// RenderLiteralTo renders stmt for target d with values inlined as dialect
// literals, like ToRawSQL but for a different dialect. Values are escaped by
// target's literal writer; dialects without one fail closed.
func RenderLiteralTo(d Dialect, stmt Statement) (string, error) {
	if d == nil {
		return "", errors.New("squill: RenderLiteralTo: nil target dialect")
	}
	src, n, err := resolveStatement(stmt, "RenderLiteralTo")
	if err != nil {
		return "", err
	}
	return renderLiteralDialect(d, src, nil, n)
}

// sourceDialecter is implemented by every built-in statement builder. It is
// optional so external Statement implementations keep compiling; a statement
// without it is reported as having unknown portability (fail closed).
type sourceDialecter interface {
	sourceDialect() Dialect
}

// externalStatementError marks a Statement that does not expose its source
// dialect (an external implementation). Retargeting and portability checks
// cannot know what dialect built it, so they refuse rather than guess.
type externalStatementError struct{ stmt Statement }

func (e *externalStatementError) Error() string {
	return fmt.Sprintf("squill: %T does not expose its source dialect; build it with a squill DB factory or wrap it in a matching builder", e.stmt)
}

func resolveStatement(stmt Statement, op string) (Dialect, Expr, error) {
	if stmt == nil {
		return nil, nil, fmt.Errorf("squill: %s: nil statement", op)
	}
	sd, ok := stmt.(sourceDialecter)
	if !ok {
		return nil, nil, &externalStatementError{stmt: stmt}
	}
	src := sd.sourceDialect()
	if src == nil {
		return nil, nil, errNoDialect
	}
	n, ok := stmt.(Expr)
	if !ok {
		return nil, nil, &externalStatementError{stmt: stmt}
	}
	return src, n, nil
}

// builderSource extracts the dialect from a builder's DB, tolerating a zero
// value builder so source discovery fails closed instead of panicking.
func builderSource(db *DB) Dialect {
	if db == nil {
		return nil
	}
	return db.d
}

// sourceDialect implementations for the built-in builders. Each tolerates a
// zero value (nil DB) by returning nil.
func (s *SelectBuilder) sourceDialect() Dialect {
	if s == nil {
		return nil
	}
	return builderSource(s.db)
}

func (b *InsertBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *UpdateBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *DeleteBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (u *UnionBuilder) sourceDialect() Dialect {
	if u == nil {
		return nil
	}
	return builderSource(u.db)
}

func (v *ValuesBuilder) sourceDialect() Dialect {
	if v == nil {
		return nil
	}
	return builderSource(v.db)
}

func (b *CreateTableBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (c *ColumnBuilder) sourceDialect() Dialect {
	if c == nil || c.owner == nil {
		return nil
	}
	return c.owner.sourceDialect()
}

func (f *ForeignKeyBuilder) sourceDialect() Dialect {
	if f == nil || f.owner == nil {
		return nil
	}
	return f.owner.sourceDialect()
}

func (b *CreateTableAsBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *DropTableBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *TruncateBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *CreateIndexBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *DropIndexBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *AlterTableBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *CreateViewBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *DropViewBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *CreateSequenceBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *DropSequenceBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *CreateSchemaBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (b *DropSchemaBuilder) sourceDialect() Dialect {
	if b == nil {
		return nil
	}
	return builderSource(b.db)
}

func (s *rawStatement) sourceDialect() Dialect {
	if s == nil {
		return nil
	}
	return builderSource(s.db)
}
