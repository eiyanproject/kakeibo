package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"kakeibo/internal/config"
	"kakeibo/internal/db"
	"kakeibo/internal/handlers"
	"kakeibo/internal/repo"
)

func main() {
	cfg := config.Load()

	if err := db.RunMigrations(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}
	defer pool.Close()

	// Previews that were never committed leave the uploaded statement in the
	// temp dir: sweep them now (left from before a restart) and every hour.
	go func() {
		for {
			if n, err := handlers.SweepStaleUploads(os.TempDir(), handlers.UploadMaxAge, time.Now()); err != nil {
				log.Printf("sweep uploads: %v", err)
			} else if n > 0 {
				log.Printf("removed %d uncommitted upload(s)", n)
			}
			time.Sleep(handlers.UploadMaxAge)
		}
	}()

	store := repo.New(pool)

	// Expired sessions are ignored by GetSession but never removed: prune them
	// at startup and then every hour.
	go func() {
		for {
			if n, err := store.DeleteExpiredSessions(ctx); err != nil {
				log.Printf("prune sessions: %v", err)
			} else if n > 0 {
				log.Printf("removed %d expired session(s)", n)
			}
			time.Sleep(time.Hour)
		}
	}()

	mux := handlers.NewRouter(store, cfg)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("kakeibo listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctxShutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctxShutdown)
	log.Println("shutdown complete")
}
