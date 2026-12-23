package squill

import "errors"

// CreateViewBuilder builds CREATE [OR REPLACE] VIEW name [(cols)] AS <query>.
type CreateViewBuilder struct {
	db          *DB
	name        string
	q           Expr
	cols        []string
	orReplace   bool
	ifNotExists bool
	checkOption bool
}

// CreateView starts a CREATE VIEW name AS <query> statement.
//
//	db.CreateView("active_users", pg.Default.Select(UsersID).From(Users).Where(UsersActive.Eq(true)))
func (db *DB) CreateView(name string, q any) *CreateViewBuilder {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return &CreateViewBuilder{db: db, name: name, q: e}
}

// Columns names the view's columns explicitly.
func (b *CreateViewBuilder) Columns(cols ...string) *CreateViewBuilder {
	b.cols = append(b.cols, cols...)
	return b
}

// OrReplace adds OR REPLACE (PostgreSQL, MySQL, Oracle; SQLite returns
// *UnsupportedError, FeatureCreateViewOrReplace). Cannot be combined with
// IfNotExists.
func (b *CreateViewBuilder) OrReplace() *CreateViewBuilder {
	b.orReplace = true
	return b
}

// IfNotExists adds CREATE VIEW IF NOT EXISTS (SQLite only; other dialects
// return *UnsupportedError, FeatureCreateViewIfNotExists). Cannot be combined
// with OrReplace.
func (b *CreateViewBuilder) IfNotExists() *CreateViewBuilder {
	b.ifNotExists = true
	return b
}

// WithCheckOption adds WITH CHECK OPTION (PostgreSQL, MySQL, Oracle; SQLite
// returns *UnsupportedError, FeatureViewCheckOption).
func (b *CreateViewBuilder) WithCheckOption() *CreateViewBuilder {
	b.checkOption = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *CreateViewBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the CREATE VIEW with values inlined as dialect literals.
func (b *CreateViewBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *CreateViewBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.name == "" {
		c.fail(errors.New("squill: CREATE VIEW requires a view name"))
		return
	}
	if b.orReplace && b.ifNotExists {
		c.fail(errors.New("squill: OrReplace() cannot be combined with IfNotExists()"))
		return
	}
	if b.orReplace && !c.d.Supports(FeatureCreateViewOrReplace) {
		c.unsupported(FeatureCreateViewOrReplace)
		return
	}
	if b.ifNotExists && !c.d.Supports(FeatureCreateViewIfNotExists) {
		c.unsupported(FeatureCreateViewIfNotExists)
		return
	}
	if b.checkOption && !c.d.Supports(FeatureViewCheckOption) {
		c.unsupported(FeatureViewCheckOption)
		return
	}
	c.write("CREATE ")
	if b.orReplace {
		c.write("OR REPLACE ")
	}
	c.write("VIEW ")
	if b.ifNotExists {
		c.write("IF NOT EXISTS ")
	}
	c.ident(b.name)
	if len(b.cols) > 0 {
		c.write(" (")
		writeIdentList(c, b.cols)
		c.writeByte(')')
	}
	c.write(" AS ")
	b.q.writeSQL(c)
	if b.checkOption {
		c.write(" WITH CHECK OPTION")
	}
}

// DropViewBuilder builds DROP VIEW [IF EXISTS] name.
type DropViewBuilder struct {
	db       *DB
	name     string
	ifExists bool
}

// DropView starts a DROP VIEW name statement.
func (db *DB) DropView(name string) *DropViewBuilder {
	return &DropViewBuilder{db: db, name: name}
}

// IfExists adds IF EXISTS (PostgreSQL, MySQL, SQLite; Oracle returns
// *UnsupportedError, FeatureDropViewIfExists).
func (b *DropViewBuilder) IfExists() *DropViewBuilder {
	b.ifExists = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DropViewBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the DROP VIEW with values inlined as dialect literals.
func (b *DropViewBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *DropViewBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.name == "" {
		c.fail(errors.New("squill: DROP VIEW requires a view name"))
		return
	}
	if b.ifExists && !c.d.Supports(FeatureDropViewIfExists) {
		c.unsupported(FeatureDropViewIfExists)
		return
	}
	c.write("DROP VIEW ")
	if b.ifExists {
		c.write("IF EXISTS ")
	}
	c.ident(b.name)
}
