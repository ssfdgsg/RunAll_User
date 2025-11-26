package data

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"user/internal/conf"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/wire"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(NewData, NewUserRepository)

// Data holds application storage clients.
type Data struct {
	db *gorm.DB
}

// DB exposes the underlying GORM database connection.
func (d *Data) DB() *gorm.DB {
	return d.db
}

// NewData .
func NewData(c *conf.Data, logger log.Logger) (*Data, func(), error) {
	helper := log.NewHelper(logger)

	db, err := newPostgreSQL(c, helper)
	if err != nil {
		return nil, nil, err
	}

	cleanup := func() {
		helper.Info("closing the data resources")
		sqlDB, err := db.DB()
		if err != nil {
			helper.Errorf("failed to get sql.DB: %v", err)
			return
		}
		if err := sqlDB.Close(); err != nil {
			helper.Errorf("failed to close postgres connection: %v", err)
		}
	}

	return &Data{db: db}, cleanup, nil
}

func newPostgreSQL(c *conf.Data, helper *log.Helper) (*gorm.DB, error) {
	if c == nil || c.Database == nil {
		return nil, errors.New("database config is not provided")
	}

	driver := strings.TrimSpace(c.Database.Driver)
	if driver == "" {
		driver = "postgresql"
	}

	source, err := normalizePostgresDSN(strings.TrimSpace(c.Database.Source))
	if err != nil {
		return nil, err
	}

	switch strings.ToLower(driver) {
	case "postgresql", "postgres", "pgx":
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", driver)
	}

	gormLogger := gormlogger.Default.LogMode(gormlogger.Warn)
	dialector := postgres.New(postgres.Config{
		DSN:        source,
		DriverName: "pgx/v5",
	})
	db, err := gorm.Open(dialector, &gorm.Config{Logger: gormLogger})
	if err != nil {
		return nil, fmt.Errorf("unable to connect to postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("unable to ping postgres: %w", err)
	}

	helper.Info("connected to postgres with GORM")
	return db, nil
}

func normalizePostgresDSN(source string) (string, error) {
	if source == "" {
		return "", errors.New("empty postgres source")
	}

	source = strings.TrimSpace(source)
	if strings.HasPrefix(source, "jdbc:") {
		source = strings.TrimPrefix(source, "jdbc:")
	}

	if !strings.Contains(source, "://") {
		return "", fmt.Errorf("invalid postgres source: %s", source)
	}

	if !strings.Contains(source, "sslmode=") {
		separator := "?"
		if strings.Contains(source, "?") {
			separator = "&"
		}
		source = source + separator + "sslmode=disable"
	}

	return source, nil
}
