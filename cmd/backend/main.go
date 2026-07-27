package main

import (
	"flag"
	"log"
	"net/http"

	"stock-analysis-desktop/internal/backend"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "HTTP listen address")
	dbPath := flag.String("db", ".local/app.db", "SQLite database path")
	migrations := flag.String("migrations", "migrations", "SQLite migrations directory")
	python := flag.String("python", "python3", "Python executable")
	sidecar := flag.String("sidecar", "analysis/sidecar.py", "Python analysis sidecar path")
	frontend := flag.String("frontend-dir", "", "optional directory containing the built frontend")
	noDemo := flag.Bool("no-demo", false, "start with an empty user database")
	migrateOnly := flag.Bool("migrate-only", false, "run migrations and exit")
	flag.Parse()

	app, err := backend.New(backend.Config{
		DBPath:          *dbPath,
		MigrationsDir:   *migrations,
		Python:          *python,
		SidecarPath:     *sidecar,
		HTTPAddr:        *addr,
		FrontendDir:     *frontend,
		DisableDemoSeed: *noDemo,
	})
	if err != nil {
		log.Fatalf("backend init failed: %v", err)
	}
	defer app.Close()

	if *migrateOnly {
		log.Printf("migrations applied: %s", *dbPath)
		return
	}

	log.Printf("stock analysis backend listening on http://%s", *addr)
	log.Printf("sqlite=%s sidecar=%s", *dbPath, *sidecar)
	if err := http.ListenAndServe(*addr, app.Router()); err != nil {
		log.Fatalf("backend server stopped: %v", err)
	}
}
