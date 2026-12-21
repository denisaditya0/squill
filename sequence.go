package squill

import (
	"errors"
	"fmt"
	"strconv"
)

// CreateSequenceBuilder builds CREATE SEQUENCE name with optional
// START WITH / INCREMENT BY / MINVALUE / MAXVALUE / CACHE / CYCLE.
type CreateSequenceBuilder struct {
	db        *DB
	name      string
	start     *uint64
	increment *uint64
	min       *uint64
	max       *uint64
	cache     *uint64
	cycle     bool
}

// CreateSequence starts a CREATE SEQUENCE name statement. Native on PostgreSQL
// and Oracle; MySQL and SQLite return *UnsupportedError (FeatureCreateSequence).
func (db *DB) CreateSequence(name string) *CreateSequenceBuilder {
	return &CreateSequenceBuilder{db: db, name: name}
}

// Start adds START WITH n.
func (b *CreateSequenceBuilder) Start(n uint64) *CreateSequenceBuilder {
	b.start = &n
	return b
}

// IncrementBy adds INCREMENT BY n.
func (b *CreateSequenceBuilder) IncrementBy(n uint64) *CreateSequenceBuilder {
	b.increment = &n
	return b
}

// MinValue adds MINVALUE n.
func (b *CreateSequenceBuilder) MinValue(n uint64) *CreateSequenceBuilder {
	b.min = &n
	return b
}

// MaxValue adds MAXVALUE n.
func (b *CreateSequenceBuilder) MaxValue(n uint64) *CreateSequenceBuilder {
	b.max = &n
	return b
}

// Cache adds CACHE n.
func (b *CreateSequenceBuilder) Cache(n uint64) *CreateSequenceBuilder {
	b.cache = &n
	return b
}

// Cycle adds CYCLE. Oracle requires an explicit MaxValue() when cycling, so
// squill reports an error there instead of emitting SQL Oracle rejects.
func (b *CreateSequenceBuilder) Cycle() *CreateSequenceBuilder {
	b.cycle = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *CreateSequenceBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *CreateSequenceBuilder) writeSQL(c *ctx) {
	if b.name == "" {
		c.fail(errors.New("squill: CREATE SEQUENCE requires a sequence name"))
		return
	}
	if !c.d.Supports(FeatureCreateSequence) {
		c.unsupported(FeatureCreateSequence)
		return
	}
	c.write("CREATE SEQUENCE ")
	c.ident(b.name)
	if b.start != nil {
		c.write(" START WITH ")
		c.write(strconv.FormatUint(*b.start, 10))
	}
	if b.increment != nil {
		c.write(" INCREMENT BY ")
		c.write(strconv.FormatUint(*b.increment, 10))
	}
	if b.min != nil {
		c.write(" MINVALUE ")
		c.write(strconv.FormatUint(*b.min, 10))
	}
	if b.max != nil {
		c.write(" MAXVALUE ")
		c.write(strconv.FormatUint(*b.max, 10))
	}
	if b.cache != nil {
		c.write(" CACHE ")
		c.write(strconv.FormatUint(*b.cache, 10))
	}
	if b.cycle {
		if b.max == nil {
			if s, ok := c.d.(sequenceStyler); ok && s.sequenceCycleNeedsMax() {
				c.fail(fmt.Errorf("squill: Cycle() requires MaxValue() on %s", c.d.Name()))
				return
			}
		}
		c.write(" CYCLE")
	}
}

// DropSequenceBuilder builds DROP SEQUENCE [IF EXISTS] name.
type DropSequenceBuilder struct {
	db       *DB
	name     string
	ifExists bool
}

// DropSequence starts a DROP SEQUENCE name statement.
func (db *DB) DropSequence(name string) *DropSequenceBuilder {
	return &DropSequenceBuilder{db: db, name: name}
}

// IfExists adds IF EXISTS (PostgreSQL only; other dialects return
// *UnsupportedError, FeatureDropSequenceIfExists).
func (b *DropSequenceBuilder) IfExists() *DropSequenceBuilder {
	b.ifExists = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DropSequenceBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *DropSequenceBuilder) writeSQL(c *ctx) {
	if b.name == "" {
		c.fail(errors.New("squill: DROP SEQUENCE requires a sequence name"))
		return
	}
	if b.ifExists && !c.d.Supports(FeatureDropSequenceIfExists) {
		c.unsupported(FeatureDropSequenceIfExists)
		return
	}
	if !c.d.Supports(FeatureDropSequence) {
		c.unsupported(FeatureDropSequence)
		return
	}
	c.write("DROP SEQUENCE ")
	if b.ifExists {
		c.write("IF EXISTS ")
	}
	c.ident(b.name)
}
