package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"user_persona/internal/platform/config"
	"user_persona/internal/platform/db"
	"user_persona/internal/platform/envfile"
)

func main() {
	if err := envfile.Load(".env"); err != nil {
		panic(err)
	}

	service := flag.String("service", "", "service name")
	flag.Parse()

	if *service == "" {
		panic("service is required")
	}

	dsn := resolveDSN(*service)
	database, err := db.OpenMySQL(dsn)
	if err != nil {
		panic(err)
	}
	defer database.Close()

	if err := ensureSchemaMigrations(database); err != nil {
		panic(err)
	}

	files, err := listMigrationFiles(filepath.Join("deployments", "migrations", *service))
	if err != nil {
		panic(err)
	}

	for _, file := range files {
		applied, err := isApplied(database, *service, filepath.Base(file))
		if err != nil {
			panic(err)
		}
		if applied {
			continue
		}

		content, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}

		if _, err := database.Exec(string(content)); err != nil {
			panic(fmt.Errorf("apply migration %s: %w", file, err))
		}

		if err := markApplied(database, *service, filepath.Base(file)); err != nil {
			panic(err)
		}
	}
}

func resolveDSN(service string) string {
	key := strings.ToUpper(strings.ReplaceAll(service, "-", "_")) + "_MYSQL_DSN"
	return config.GetString(key, "root:root@tcp(127.0.0.1:3306)/user_persona?parseTime=true&multiStatements=true")
}

func ensureSchemaMigrations(database *sql.DB) error {
	_, err := database.Exec(`
CREATE TABLE IF NOT EXISTS schema_migrations (
	id BIGINT PRIMARY KEY AUTO_INCREMENT,
	service_name VARCHAR(32) NOT NULL,
	file_name VARCHAR(191) NOT NULL,
	applied_at DATETIME NOT NULL,
	UNIQUE KEY uk_service_file (service_name, file_name)
)`)

	return err
}

func listMigrationFiles(root string) ([]string, error) {
	files := make([]string, 0)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(files)
	return files, nil
}

func isApplied(database *sql.DB, service, file string) (bool, error) {
	var count int
	err := database.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE service_name = ? AND file_name = ?`, service, file).Scan(&count)
	return count > 0, err
}

func markApplied(database *sql.DB, service, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_, err := database.ExecContext(ctx, `INSERT INTO schema_migrations(service_name, file_name, applied_at) VALUES(?, ?, ?)`, service, file, time.Now())
	return err
}
