package gen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultTimeout bounds live introspection when Config.Timeout is zero.
const DefaultTimeout = 30 * time.Second

// ValidateDSN checks the accepted "env:NAME" / "file:PATH" forms without
// reading the secret. Run/Introspect apply the same rule.
func ValidateDSN(raw string) error {
	switch {
	case strings.HasPrefix(raw, "env:"):
		if strings.TrimPrefix(raw, "env:") == "" {
			return fmt.Errorf(`DSN "env:" is missing a variable name`)
		}
		return nil
	case strings.HasPrefix(raw, "file:"):
		if strings.TrimPrefix(raw, "file:") == "" {
			return fmt.Errorf(`DSN "file:" is missing a path`)
		}
		return nil
	}
	return fmt.Errorf(`DSN must be "env:NAME" or "file:PATH"; literal DSNs are rejected so credentials never appear in argv`)
}

// resolveDSN accepts only "env:NAME" or "file:PATH". Literal DSNs are rejected
// so credentials never appear in argv or shell history.
func resolveDSN(raw string) (string, error) {
	if err := ValidateDSN(raw); err != nil {
		return "", err
	}
	switch {
	case strings.HasPrefix(raw, "env:"):
		name := strings.TrimPrefix(raw, "env:")
		v := os.Getenv(name)
		if v == "" {
			return "", fmt.Errorf("environment variable %q is empty or unset", name)
		}
		return v, nil
	case strings.HasPrefix(raw, "file:"):
		path := strings.TrimPrefix(raw, "file:")
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("reading DSN file: %w", err)
		}
		v := strings.TrimSpace(string(data))
		if v == "" {
			return "", fmt.Errorf("DSN file %q is empty", path)
		}
		return v, nil
	}
	return "", fmt.Errorf("unreachable")
}

// readOnlyStatement is the per-dialect session setting applied before
// introspection.
func readOnlyStatement(dialect string) (string, error) {
	switch dialect {
	case "postgresql":
		return "SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY", nil
	case "mysql":
		return "SET SESSION TRANSACTION READ ONLY", nil
	case "sqlite":
		return "PRAGMA query_only = ON", nil
	case "oracle12", "oracle11":
		return "SET TRANSACTION READ ONLY", nil
	}
	return "", fmt.Errorf("unknown dialect %q", dialect)
}

// Introspect runs the dialect's harvest query through database/sql and parses
// the resulting squill-harvest/1 stream. The driver must be linked by the
// caller: squill never imports one. See docs/codegen.md.
func Introspect(ctx context.Context, cfg Config) (Schema, error) {
	if cfg.Driver == "" {
		return Schema{}, fmt.Errorf("gen: missing database/sql driver name")
	}
	if cfg.Dialect == "" {
		return Schema{}, fmt.Errorf("gen: missing dialect")
	}
	query, err := HarvestSQL(cfg.Dialect, cfg.Schema)
	if err != nil {
		return Schema{}, fmt.Errorf("gen: %w", err)
	}
	stmt, err := readOnlyStatement(cfg.Dialect)
	if err != nil {
		return Schema{}, fmt.Errorf("gen: %w", err)
	}
	dsn, err := resolveDSN(cfg.DSN)
	if err != nil {
		return Schema{}, fmt.Errorf("gen: %w", err)
	}

	db, err := sql.Open(cfg.Driver, dsn)
	if err != nil {
		return Schema{}, fmt.Errorf("gen: %w", driverHint(cfg.Driver, redact(err, dsn)))
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if _, err := db.ExecContext(ctx, stmt); err != nil {
		return Schema{}, fmt.Errorf("gen: read-only session: %w", driverHint(cfg.Driver, redact(err, dsn)))
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return Schema{}, fmt.Errorf("gen: introspection query: %w", driverHint(cfg.Driver, redact(err, dsn)))
	}
	defer rows.Close()

	var b strings.Builder
	for rows.Next() {
		var line sql.NullString
		if err := rows.Scan(&line); err != nil {
			return Schema{}, fmt.Errorf("gen: scanning harvest row: %w", err)
		}
		if line.Valid {
			b.WriteString(line.String)
			b.WriteByte('\n')
		}
	}
	if err := rows.Err(); err != nil {
		return Schema{}, fmt.Errorf("gen: introspection query: %w", redact(err, dsn))
	}
	return ParseHarvest([]byte(b.String()), cfg.Dialect)
}

// redact removes the resolved DSN from a driver error so credentials never
// reach logs or the terminal.
func redact(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := err.Error()
	cleaned := strings.ReplaceAll(msg, secret, "<dsn>")
	if cleaned == msg {
		return err
	}
	return errors.New(cleaned)
}

// driverHint turns database/sql's "unknown driver" into actionable guidance.
func driverHint(driver string, err error) error {
	if strings.Contains(err.Error(), "unknown driver") {
		return fmt.Errorf("driver %q is not linked into this binary (%v); build your own main importing a driver - see docs/codegen.md §-dsn", driver, err)
	}
	return err
}

// Run introspects a live database and writes the generated files to cfg.Out.
// Warnings go to cfg.Warnf when set. Files are written in sorted order with
// 0644 permissions.
func Run(ctx context.Context, cfg Config) error {
	if cfg.Out == "" {
		return fmt.Errorf("gen: missing output directory")
	}
	s, err := Introspect(ctx, cfg)
	if err != nil {
		return err
	}
	files, warnings, err := Generate(s, cfg)
	if err != nil {
		return err
	}
	if cfg.Warnf != nil {
		for _, w := range warnings {
			cfg.Warnf("%s", w)
		}
	}
	if err := os.MkdirAll(cfg.Out, 0o755); err != nil {
		return fmt.Errorf("gen: %w", err)
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(cfg.Out, name), files[name], 0o644); err != nil {
			return fmt.Errorf("gen: %w", err)
		}
	}
	return nil
}
