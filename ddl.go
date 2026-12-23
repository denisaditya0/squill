package squill

import "errors"

// DropTableBuilder builds DROP TABLE [IF EXISTS] t [CASCADE|RESTRICT].
type DropTableBuilder struct {
	db       *DB
	table    string
	ifExists bool
	cascade  bool
	restrict bool
}

// DropTable starts a DROP TABLE t statement.
func (db *DB) DropTable(table string) *DropTableBuilder {
	return &DropTableBuilder{db: db, table: table}
}

// IfExists adds IF EXISTS. PostgreSQL/MySQL/SQLite native; Oracle returns
// *UnsupportedError (FeatureDropIfExists).
func (b *DropTableBuilder) IfExists() *DropTableBuilder {
	b.ifExists = true
	return b
}

// Cascade adds CASCADE (Oracle renders CASCADE CONSTRAINTS; FeatureDropTableCascade).
func (b *DropTableBuilder) Cascade() *DropTableBuilder {
	b.cascade = true
	return b
}

// Restrict adds RESTRICT (PostgreSQL only; FeatureDropTableCascade).
func (b *DropTableBuilder) Restrict() *DropTableBuilder {
	b.restrict = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DropTableBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the DROP TABLE with values inlined as dialect literals.
func (b *DropTableBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *DropTableBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.table == "" {
		c.fail(errors.New("squill: DROP TABLE requires a table name"))
		return
	}
	c.write("DROP TABLE ")
	if b.ifExists {
		if !c.d.Supports(FeatureDropIfExists) {
			c.unsupported(FeatureDropIfExists)
			return
		}
		c.write("IF EXISTS ")
	}
	writeQualifiedIdent(c, b.table)
	if b.cascade || b.restrict {
		if !c.d.Supports(FeatureDropTableCascade) {
			c.unsupported(FeatureDropTableCascade)
			return
		}
		keyword := ""
		if s, ok := c.d.(cascadeStyler); ok {
			if b.cascade {
				keyword = s.cascadeKeyword()
			} else {
				keyword = s.restrictKeyword()
			}
		}
		if keyword == "" {
			c.unsupported(FeatureDropTableCascade)
			return
		}
		c.writeByte(' ')
		c.write(keyword)
	}
}

// TruncateBuilder builds TRUNCATE TABLE t.
type TruncateBuilder struct {
	db    *DB
	table string
}

// Truncate starts a TRUNCATE TABLE t statement. PostgreSQL, MySQL and Oracle
// native; SQLite has no TRUNCATE and returns *UnsupportedError
// (FeatureTruncate) — use a DELETE statement there.
func (db *DB) Truncate(table string) *TruncateBuilder {
	return &TruncateBuilder{db: db, table: table}
}

// ToSQL renders the statement for the factory's dialect.
func (b *TruncateBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the TRUNCATE with values inlined as dialect literals.
func (b *TruncateBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *TruncateBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.table == "" {
		c.fail(errors.New("squill: TRUNCATE requires a table name"))
		return
	}
	if !c.d.Supports(FeatureTruncate) {
		c.unsupported(FeatureTruncate)
		return
	}
	c.write("TRUNCATE TABLE ")
	writeQualifiedIdent(c, b.table)
}
