package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"educachain/backend/internal/auth"
	"educachain/backend/internal/config"
	apihttp "educachain/backend/internal/http"
	"educachain/backend/internal/store"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}

	st, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if cfg.SeedDemoUsers {
		hasDirector, err := st.HasDirector(context.Background())
		if err != nil {
			log.Fatalf("seed: verificar diretoria: %v", err)
		}
		if !hasDirector {
			for _, seed := range []struct {
				name, email, password string
				role                  store.UserRole
			}{
				{"Diretoria", cfg.SeedDirectorEmail, cfg.SeedDirectorPassword, store.RoleDirector},
				{"Professor", cfg.SeedTeacherEmail, cfg.SeedTeacherPassword, store.RoleTeacher},
				{"Aluno", cfg.SeedStudentEmail, cfg.SeedStudentPassword, store.RoleStudent},
			} {
				hash, err := auth.HashPassword(seed.password)
				if err != nil {
					log.Fatalf("seed: senha: %v", err)
				}
				if _, err := st.CreateUser(context.Background(), seed.name, seed.email, hash, seed.role); err != nil {
					log.Fatalf("seed: criar %s: %v", seed.role, err)
				}
			}
			log.Println("seed: usuários padrão criados")
		}
	}

	srv := apihttp.NewServer(cfg, st)
	httpSrv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      srv.Routes(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("servidor ouvindo em :%s", cfg.Port)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.StartCycleLoop(ctx)

	<-stop
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	log.Println("servidor encerrado")
}
