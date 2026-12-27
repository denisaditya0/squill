package main

import (
	"fmt"
	"strings"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/schema"
)

// DDLGenerator renders a codegen Schema as target-dialect DDL.
type DDLGenerator struct {
	targetDialect squill.Dialect
}

// NewDDLGenerator creates a new DDL generator.
func NewDDLGenerator(targetDialect squill.Dialect) *DDLGenerator {
	return &DDLGenerator{targetDialect: targetDialect}
}

// GenerateDDL produces one up/down migration pair per table in the schema.
func (g *DDLGenerator) GenerateDDL(s schema.Schema) ([]Migration, error) {
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("invalid schema: %w", err)
	}

	multiNS := len(s.Names) > 1
	var migrations []Migration
	version := 1

	for _, ns := range s.Names {
		for _, table := range ns.Tables {
			up, down, err := g.generateTableDDL(table)
			if err != nil {
				return nil, fmt.Errorf("failed to generate DDL for table %s: %w", table.Name, err)
			}

			name := fmt.Sprintf("create_%s", table.Name)
			if multiNS {
				name = fmt.Sprintf("create_%s_%s", ns.Name, table.Name)
			}

			migrations = append(migrations, Migration{
				Name:    name,
				Up:      up,
				Down:    down,
				Engine:  g.targetDialect.Name(),
				Version: version,
			})
			version++
		}
	}

	return migrations, nil
}

// generateTableDDL generates the CREATE TABLE and DROP TABLE statements for
// one table, including its primary key, unique keys and foreign keys.
func (g *DDLGenerator) generateTableDDL(table schema.Table) (string, string, error) {
	var upBuilder strings.Builder
	tableName := g.targetDialect.Quote(table.Name)

	upBuilder.WriteString(fmt.Sprintf("CREATE TABLE %s (\n", tableName))
	down := fmt.Sprintf("DROP TABLE %s;\n", tableName)

	pk := make(map[string]bool, len(table.PrimaryKey))
	for _, name := range table.PrimaryKey {
		pk[name] = true
	}

	// The table-level PRIMARY KEY is only emitted when no identity column
	// supplies an inline PRIMARY KEY (SQLite identity).
	var inlinePK bool

	for i, col := range table.Columns {
		if i > 0 {
			upBuilder.WriteString(",\n")
		}

		logicalType, ok := sourceTypeToType(col.SQLType)
		if !ok {
			return "", "", fmt.Errorf("cannot map source type %s for column %s", col.SQLType, col.Name)
		}
		sqlType, err := g.targetDialect.RenderType(logicalType)
		if err != nil {
			return "", "", fmt.Errorf("cannot render type %s for dialect %s: %w",
				col.SQLType, g.targetDialect.Name(), err)
		}

		identity := col.Identity || isSerialType(col.SQLType)
		var suffix string
		colInlinePK := false
		if identity {
			suffix, err = g.identitySuffix(col)
			if err != nil {
				return "", "", err
			}
			if strings.Contains(suffix, "PRIMARY KEY") {
				colInlinePK = true
				inlinePK = true
			}
		}

		colDef := fmt.Sprintf("  %s %s", g.targetDialect.Quote(col.Name), sqlType)
		if !colInlinePK && (!col.Nullable || pk[col.Name]) {
			colDef += " NOT NULL"
		}
		if col.Default != "" {
			colDef += fmt.Sprintf(" DEFAULT %s", col.Default)
		}
		colDef += suffix

		upBuilder.WriteString(colDef)
	}

	if len(table.PrimaryKey) > 0 && !inlinePK {
		upBuilder.WriteString(",\n  PRIMARY KEY (")
		upBuilder.WriteString(g.quoteList(table.PrimaryKey))
		upBuilder.WriteString(")")
	}

	for _, unique := range table.Unique {
		upBuilder.WriteString(",\n  UNIQUE (")
		upBuilder.WriteString(g.quoteList(unique))
		upBuilder.WriteString(")")
	}

	for _, fk := range table.ForeignKeys {
		upBuilder.WriteString(",\n  FOREIGN KEY (")
		upBuilder.WriteString(g.quoteList(fk.Columns))
		upBuilder.WriteString(") REFERENCES ")
		upBuilder.WriteString(g.targetDialect.Quote(fk.RefTable))
		if len(fk.RefColumns) > 0 {
			upBuilder.WriteString(" (")
			upBuilder.WriteString(g.quoteList(fk.RefColumns))
			upBuilder.WriteString(")")
		}
		if fk.OnDelete != "" {
			action, err := validDeleteAction(fk.OnDelete)
			if err != nil {
				return "", "", fmt.Errorf("foreign key on table %s: %w", table.Name, err)
			}
			upBuilder.WriteString(" ON DELETE " + action)
		}
	}

	upBuilder.WriteString("\n);\n")
	return upBuilder.String(), down, nil
}

// identitySuffix returns the target dialect's identity clause using the core
// capability cell + identity style (same policy as create.go).
func (g *DDLGenerator) identitySuffix(col schema.Column) (string, error) {
	switch g.targetDialect.Support(squill.FeatureIdentity) {
	case squill.SupportNone:
		return "", fmt.Errorf("dialect %s does not support identity columns (column %s)",
			g.targetDialect.Name(), col.Name)
	case squill.SupportEmulated:
		// SQLite: INTEGER PRIMARY KEY AUTOINCREMENT
		if g.targetDialect.IdentityStyle() != squill.IdentitySQLite {
			return "", fmt.Errorf("no identity emulation for dialect %s (column %s)",
				g.targetDialect.Name(), col.Name)
		}
		if col.Default != "" {
			return "", fmt.Errorf("identity column %s cannot also have a DEFAULT", col.Name)
		}
		return " PRIMARY KEY AUTOINCREMENT", nil
	case squill.SupportNative:
		switch g.targetDialect.IdentityStyle() {
		case squill.IdentityGenerated:
			return " GENERATED BY DEFAULT AS IDENTITY", nil
		case squill.IdentityAutoIncrement:
			return " AUTO_INCREMENT", nil
		default:
			return "", fmt.Errorf("dialect %s has no identity syntax (column %s)",
				g.targetDialect.Name(), col.Name)
		}
	default:
		return "", fmt.Errorf("unknown identity support level for dialect %s", g.targetDialect.Name())
	}
}

func (g *DDLGenerator) quoteList(names []string) string {
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = g.targetDialect.Quote(name)
	}
	return strings.Join(parts, ", ")
}

// validDeleteAction accepts only SQL-standard referential actions so values
// coming from a JSON or TSV schema document cannot inject SQL text.
func validDeleteAction(action string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case "CASCADE":
		return "CASCADE", nil
	case "RESTRICT":
		return "RESTRICT", nil
	case "NO ACTION":
		return "NO ACTION", nil
	case "SET NULL":
		return "SET NULL", nil
	case "SET DEFAULT":
		return "SET DEFAULT", nil
	default:
		return "", fmt.Errorf("unsupported ON DELETE action %q", action)
	}
}

func isSerialType(sqlType string) bool {
	switch strings.ToUpper(strings.TrimSpace(sqlType)) {
	case "SERIAL", "BIGSERIAL", "SMALLSERIAL":
		return true
	}
	return false
}

// sourceTypeToType converts a source SQL type string to a logical squill.Type.
// Unknown types fail closed; passing them through as raw type names would let
// input text reach rendered SQL verbatim.
func sourceTypeToType(sourceType string) (squill.Type, bool) {
	sourceType = strings.TrimSpace(sourceType)
	v := strings.SplitN(sourceType, "(", 2)
	typeName := strings.ToUpper(strings.TrimSpace(v[0]))

	var n, scale int
	if len(v) > 1 {
		params := strings.Trim(v[1], ")")
		paramParts := strings.Split(params, ",")
		if len(paramParts) > 0 {
			fmt.Sscanf(strings.TrimSpace(paramParts[0]), "%d", &n)
		}
		if len(paramParts) > 1 {
			fmt.Sscanf(strings.TrimSpace(paramParts[1]), "%d", &scale)
		}
	}

	switch typeName {
	case "INT", "INTEGER", "SERIAL":
		return squill.Int32, true
	case "SMALLSERIAL", "SMALLINT", "TINYINT":
		return squill.SmallInt, true
	case "BIGINT", "BIGSERIAL":
		return squill.BigInt, true
	case "BOOL", "BOOLEAN":
		return squill.Bool, true
	case "TEXT", "CLOB", "LONGTEXT", "MEDIUMTEXT", "TINYTEXT":
		return squill.Text, true
	case "VARCHAR", "VARCHAR2", "CHARACTER VARYING":
		return squill.VarChar(n), true
	case "CHAR", "CHARACTER", "NCHAR":
		return squill.Char(n), true
	case "DECIMAL", "NUMERIC", "NUMBER":
		if n > 0 {
			return squill.Decimal(n, scale), true
		}
		return squill.Decimal(10, 0), true
	case "TIMESTAMP", "TIMESTAMP WITHOUT TIME ZONE", "DATETIME":
		return squill.Timestamp, true
	case "DATE":
		return squill.Date, true
	case "FLOAT", "DOUBLE", "REAL", "DOUBLE PRECISION":
		return squill.Float64, true
	case "BYTEA", "BLOB", "VARBINARY", "BINARY":
		return squill.Bytes, true
	default:
		return squill.Type{}, false
	}
}
