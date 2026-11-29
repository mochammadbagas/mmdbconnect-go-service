package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/mochammadbagas/mmdbconnect-go-service/db"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// RunMigrations executes database migrations using golang-migrate.
func RunMigrations(sqlDB *sql.DB, dbName string, fresh bool) error {
	if fresh {
		slog.Warn("Flag -fresh is active. Dropping all existing database tables...")
		if err := dropAllTables(sqlDB, dbName); err != nil {
			return fmt.Errorf("failed to reset database tables: %w", err)
		}
		slog.Info("Existing tables dropped successfully.")
	}

	sourceDriver, err := iofs.New(db.MigrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("failed to initialize migration source: %w", err)
	}

	dbDriver, err := mysql.WithInstance(sqlDB, &mysql.Config{
		DatabaseName: dbName,
	})
	if err != nil {
		return fmt.Errorf("failed to initialize database driver for migrations: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", sourceDriver, dbName, dbDriver)
	if err != nil {
		return fmt.Errorf("failed to create migration instance: %w", err)
	}

	slog.Info("Running database migrations via golang-migrate...")
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("failed to execute UP migrations: %w", err)
	}

	slog.Info("Database migrations executed successfully, schema is up-to-date.")
	return nil
}

// dropAllTables discovers and drops all base tables in the target schema on a single session
// connection so -fresh leaves no legacy or orphaned tables behind after schema refactors.
func dropAllTables(sqlDB *sql.DB, dbName string) error {
	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("failed to acquire database connection for reset: %w", err)
	}
	defer conn.Close()

	rows, err := conn.QueryContext(
		ctx,
		"SELECT table_name FROM information_schema.tables WHERE table_schema = COALESCE(NULLIF(?, ''), DATABASE()) AND table_type = 'BASE TABLE'",
		dbName,
	)
	if err != nil {
		return fmt.Errorf("failed to list database tables: %w", err)
	}

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			rows.Close()
			return fmt.Errorf("failed to scan table name: %w", err)
		}
		tables = append(tables, tableName)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("failed iterating table names: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("failed closing table list cursor: %w", err)
	}

	if len(tables) == 0 {
		return nil
	}

	if _, err := conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0"); err != nil {
		return fmt.Errorf("failed to disable foreign key checks: %w", err)
	}
	defer func() {
		if _, err := conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 1"); err != nil {
			slog.Error("Failed to re-enable foreign key checks", slog.Any("error", err))
		}
	}()

	for _, table := range tables {
		escaped := strings.ReplaceAll(table, "`", "``")
		if _, err := conn.ExecContext(ctx, "DROP TABLE IF EXISTS `"+escaped+"`"); err != nil {
			return fmt.Errorf("failed to drop table %q: %w", table, err)
		}
	}

	return nil
}
