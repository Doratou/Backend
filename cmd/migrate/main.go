package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"net"
	"net/url"
	"os"

	"github.com/Doratou/Backend/bootstrap"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	logInfra "github.com/Doratou/Backend/internal/infrastructure/logger"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const migrationsDir = "migrations"

func main() {
	flag.Parse()
	if err := run(flag.Args()); err != nil {
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := bootstrap.Run()
	if err != nil {
		logInfra.StartupFailure("migrate")
		return err
	}
	log, err := logInfra.NewApplication(cfg.Environment, "migrate")
	if err != nil {
		logInfra.StartupFailure("migrate")
		return err
	}
	defer log.Close()
	defer logInfra.RedirectStandard(log)()
	ctx := domainlogger.ContextWithLogger(context.Background(), log)
	if len(args) < 1 {
		err = errors.New("usage: go run ./cmd/migrate [up|down|status|reset]")
		log.Error(ctx, "missing migration command", domainlogger.Error(err))
		return err
	}
	command := args[0]
	dbCfg := cfg.Environment.DataBase
	dsn := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(dbCfg.User, dbCfg.Password),
		Host:     net.JoinHostPort(dbCfg.Host, dbCfg.Port),
		Path:     "/" + dbCfg.Name,
		RawQuery: url.Values{"sslmode": {dbCfg.SSLMode}}.Encode(),
	}

	if command == "reset" {
		query := dsn.Query()
		query.Set("doratou.full_reset", "on")
		dsn.RawQuery = query.Encode()
	}

	db, err := sql.Open("pgx", dsn.String())
	if err != nil {
		log.Error(ctx, "open migration database failed", domainlogger.Error(err))
		return err
	}
	defer db.Close()
	if err = goose.SetDialect("postgres"); err != nil {
		log.Error(ctx, "set migration dialect failed", domainlogger.Error(err))
		return err
	}
	switch command {
	case "up":
		err = goose.UpContext(ctx, db, migrationsDir)
	case "down":
		err = goose.DownContext(ctx, db, migrationsDir)
	case "status":
		err = goose.StatusContext(ctx, db, migrationsDir)
	case "reset":
		err = goose.ResetContext(ctx, db, migrationsDir)
	default:
		err = errors.New("unknown migration command")
	}
	if err != nil {
		log.Error(ctx, "migration command failed", domainlogger.String("command", command), domainlogger.Error(err))
		return err
	}
	log.Info(ctx, "migration command completed", domainlogger.String("command", command))
	return nil
}
