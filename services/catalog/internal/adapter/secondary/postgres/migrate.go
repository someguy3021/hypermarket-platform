package postgres

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// migrateLogger routes goose output into the service's structured logger.
type migrateLogger struct{ log *slog.Logger }

func (l migrateLogger) Fatalf(format string, v ...any)  { l.log.Error(fmt.Sprintf(format, v...)) }
func (l migrateLogger) Fatal(v ...any)                  { l.log.Error(fmt.Sprint(v...)) }
func (l migrateLogger) Print(v ...any)                  { l.log.Info(fmt.Sprint(v...)) }
func (l migrateLogger) Println(v ...any)                { l.log.Info(fmt.Sprint(v...)) }
func (l migrateLogger) Printf(format string, v ...any)  { l.log.Info(fmt.Sprintf(format, v...)) }

// Migrate applies schema migrations in the given direction ("up", "down",
// "status"). It is invoked by the `catalog migrate` subcommand — migrations
// run as a separate lifecycle step before the service starts serving, not
// implicitly on boot.
func Migrate(ctx context.Context, dsn, direction string, log *slog.Logger) error {
	pgxCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("migrate: parse dsn: %w", err)
	}
	db := sql.OpenDB(stdlib.GetConnector(*pgxCfg))
	defer db.Close()

	goose.SetBaseFS(migrationsFS)
	goose.SetLogger(migrateLogger{log: log})

	switch direction {
	case "up":
		return goose.UpContext(ctx, db, "migrations")
	case "down":
		return goose.DownContext(ctx, db, "migrations")
	case "status":
		return goose.StatusContext(ctx, db, "migrations")
	default:
		return fmt.Errorf("migrate: unknown direction %q (want up|down|status)", direction)
	}
}
