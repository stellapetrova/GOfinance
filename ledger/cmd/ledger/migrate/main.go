package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: migrate <command> [dsn]")
	}

	command := os.Args[1]
	dsn := "postgres://postgres:postgres@127.0.0.1:5432/gofinance?sslmode=disable"
	if len(os.Args) > 2 {
		dsn = os.Args[2]
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("ping db: %v", err)
	}

	switch command {
	case "up":
		if err := goose.Up(db, "./migrations"); err != nil {
			log.Fatalf("migrate up: %v", err)
		}
	case "down":
		if err := goose.Down(db, "./migrations"); err != nil {
			log.Fatalf("migrate down: %v", err)
		}
	case "status":
		if err := goose.Version(db, "./migrations"); err != nil {
			log.Fatalf("version: %v", err)
		}
	default:
		log.Fatalf("unknown command: %s", command)
	}

	fmt.Println("Done")
}