package database

import (
	"database/sql"
	"fmt"
	"os"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
)

func Connect(databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, err
	}

	// test the connection
	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}

// RunMigrations is a helper function that
// - takes an exisiting *sql.DB connection, wraps it in a postgres driver,
// - creates a migration instance pointing to the migrations folder
// - and runs the migrations
func RunMigrations(db *sql.DB, migrationsPath string) error {
	// first - wrap the DB connection for migrate
	// postgres.WithInstance converts db into the driver that is needed for golang-migrate
	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		return fmt.Errorf("could not create migration driver: %w", err)
	}

	// here, we create the migrate instance
	// m is the main migration object that we will use to run migrations
	m, err := migrate.NewWithDatabaseInstance(
		"file://"+migrationsPath, // where the migration files are located
		"postgres",               // what database we are using
		driver,                   // what connection to use
	)
	if err != nil {
		return fmt.Errorf("could not create migrate instance: %w", err)
	}

	// m.Up() runs all "up" migrations that have not been applied yet
	// if there are no new migrations, it returns migrate.ErrNoChange
	// if there is a real error, we wrap and return it
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("could not run migrations: %w", err)
	}

	return nil
}

func RunSeeds(db *sql.DB) error {
	// Read and execute seed data
	files := []string{"internal/seeds/seed_users.sql"}

	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("could not read seed file %s: %w", file, err)
		}

		if _, err := db.Exec(string(b)); err != nil {
			return fmt.Errorf("could not execute seed file %s: %w", file, err)
		}
	}

	return nil
}

func InitSchema(db *sql.DB) error {
	// read SQL schema from file and execute
	b, err := os.ReadFile("scp_schema.sql")

	if err != nil {
		return err
	}

	_, err = db.Exec(string(b))

	return err
}
