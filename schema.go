package squill

import "errors"

// CreateSchemaBuilder builds CREATE SCHEMA [IF NOT EXISTS] name.
type CreateSchemaBuilder struct {
	db          *DB
	name        string
	ifNotExists bool
}

// CreateSchema starts a CREATE SCHEMA name statement. Native on PostgreSQL and
// MySQL (`CREATE SCHEMA IF NOT EXISTS` also); SQLite and Oracle return
// *UnsupportedError (FeatureCreateSchema / FeatureCreateSchemaIfNotExists).
func (db *DB) CreateSchema(name string) *CreateSchemaBuilder {
	return &CreateSchemaBuilder{db: db, name: name}
}

// IfNotExists adds IF NOT EXISTS (PostgreSQL, MySQL;
// FeatureCreateSchemaIfNotExists).
func (b *CreateSchemaBuilder) IfNotExists() *CreateSchemaBuilder {
	b.ifNotExists = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *CreateSchemaBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the CREATE SCHEMA with values inlined as dialect literals.
func (b *CreateSchemaBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *CreateSchemaBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.name == "" {
		c.fail(errors.New("squill: CREATE SCHEMA requires a schema name"))
		return
	}
	if b.ifNotExists && !c.d.Supports(FeatureCreateSchemaIfNotExists) {
		c.unsupported(FeatureCreateSchemaIfNotExists)
		return
	}
	if !c.d.Supports(FeatureCreateSchema) {
		c.unsupported(FeatureCreateSchema)
		return
	}
	c.write("CREATE SCHEMA ")
	if b.ifNotExists {
		c.write("IF NOT EXISTS ")
	}
	c.ident(b.name)
}

// DropSchemaBuilder builds DROP SCHEMA [IF EXISTS] name [CASCADE].
type DropSchemaBuilder struct {
	db       *DB
	name     string
	ifExists bool
	cascade  bool
}

// DropSchema starts a DROP SCHEMA name statement (PostgreSQL, MySQL).
func (db *DB) DropSchema(name string) *DropSchemaBuilder {
	return &DropSchemaBuilder{db: db, name: name}
}

// IfExists adds IF EXISTS (PostgreSQL, MySQL; FeatureDropSchemaIfExists).
func (b *DropSchemaBuilder) IfExists() *DropSchemaBuilder {
	b.ifExists = true
	return b
}

// Cascade adds CASCADE (PostgreSQL only; FeatureDropSchemaCascade).
func (b *DropSchemaBuilder) Cascade() *DropSchemaBuilder {
	b.cascade = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DropSchemaBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the DROP SCHEMA with values inlined as dialect literals.
func (b *DropSchemaBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *DropSchemaBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.name == "" {
		c.fail(errors.New("squill: DROP SCHEMA requires a schema name"))
		return
	}
	if b.cascade && !c.d.Supports(FeatureDropSchemaCascade) {
		c.unsupported(FeatureDropSchemaCascade)
		return
	}
	if b.ifExists && !c.d.Supports(FeatureDropSchemaIfExists) {
		c.unsupported(FeatureDropSchemaIfExists)
		return
	}
	if !c.d.Supports(FeatureDropSchema) {
		c.unsupported(FeatureDropSchema)
		return
	}
	c.write("DROP SCHEMA ")
	if b.ifExists {
		c.write("IF EXISTS ")
	}
	c.ident(b.name)
	if b.cascade {
		c.write(" CASCADE")
	}
}
