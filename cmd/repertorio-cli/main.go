// SPDX-License-Identifier: AGPL-3.0-or-later

// Command repertorio-cli performs database maintenance tasks for Repertório:
// creating/migrating the SQLite database, seeding sample songs, and creating
// users (including the initial administrator).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"software.drimotta.dev/repertorio/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)

	defaultDB := os.Getenv("REPERTORIO_DB")
	if defaultDB == "" {
		defaultDB = "repertorio.db"
	}
	dbPath := fs.String("db", defaultDB, "SQLite database file path")

	ctx := context.Background()

	switch cmd {
	case "create", "migrate":
		structurePath := fs.String("structure", "structure.sql", "Path to write the SQL schema dump")
		_ = fs.Parse(os.Args[2:])
		st, err := store.OpenSQLite(*dbPath)
		if err != nil {
			log.Fatalf("%s database: %v", cmd, err)
		}
		defer st.Close()
		schema, err := st.DumpSchema(ctx)
		if err != nil {
			log.Fatalf("dump schema: %v", err)
		}
		if err := os.WriteFile(*structurePath, []byte(schema), 0o644); err != nil {
			log.Fatalf("write %s: %v", *structurePath, err)
		}
		fmt.Printf("Database ready and migrated: %s (schema dumped to %s)\n", *dbPath, *structurePath)

	case "seed":
		_ = fs.Parse(os.Args[2:])
		st, err := store.OpenSQLite(*dbPath)
		if err != nil {
			log.Fatalf("open database: %v", err)
		}
		defer st.Close()
		if err := st.SeedIfEmpty(ctx); err != nil {
			log.Fatalf("seed database: %v", err)
		}
		fmt.Printf("Database seeded (if empty): %s\n", *dbPath)

	case "create-user":
		email := fs.String("email", "", "User email (required)")
		name := fs.String("name", "", "User display name (required)")
		password := fs.String("password", "", "User password (required)")
		phone := fs.String("phone", "", "User phone number (optional)")
		isAdmin := fs.Bool("admin", false, "Grant administrator privileges (is_admin=1)")
		_ = fs.Parse(os.Args[2:])

		if *email == "" || *name == "" || *password == "" {
			log.Fatal("create-user requires -email, -name, and -password")
		}

		st, err := store.OpenSQLite(*dbPath)
		if err != nil {
			log.Fatalf("open database: %v", err)
		}
		defer st.Close()

		var errCreate error
		if *isAdmin {
			u, err := st.CreateAdminUser(ctx, *email, *phone, *name, *password)
			errCreate = err
			if err == nil {
				fmt.Printf("Created admin user %s (%s)\n", u.Email, u.ID)
			}
		} else {
			u, err := st.CreateUser(ctx, *email, *phone, *name, *password)
			errCreate = err
			if err == nil {
				fmt.Printf("Created user %s (%s)\n", u.Email, u.ID)
			}
		}
		if errCreate != nil {
			log.Fatalf("create user: %v", errCreate)
		}

	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: repertorio-cli <create|migrate|seed|create-user> [flags]")
	fmt.Fprintln(os.Stderr, "  create       [-db path]")
	fmt.Fprintln(os.Stderr, "  migrate      [-db path]")
	fmt.Fprintln(os.Stderr, "  seed         [-db path]")
	fmt.Fprintln(os.Stderr, "  create-user  [-db path] -email <email> -name <name> -password <pass> [-phone <phone>] [-admin]")
}
