package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rkmangalp/ordersys/internal/auth"
	"github.com/rkmangalp/ordersys/internal/database"
	"github.com/rkmangalp/ordersys/internal/product"
)

func main() {
	// -------------------------------------------------------------------------
	// 1. DATABASE CONNECTION
	// -------------------------------------------------------------------------
	db, err := database.NewConnection(database.DefaultConfig())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	log.Println("Database connected")

	// -------------------------------------------------------------------------
	// 2. DEPENDENCY INJECTION (Repository -> Service -> Handler)
	// -------------------------------------------------------------------------
	productRepo := product.NewMySQLRepository(db)
	productService := product.NewService(productRepo)
	productHandler := product.NewHandler(productService)

	authRepo := auth.NewMySQLRepository(db)
	authService := auth.NewService(authRepo)
	secureCookie := os.Getenv("AUTH_COOKIE_SECURE") != "false"
	appOrigin := configuredAppOrigin()
	log.Printf("Allowed frontend origin: %s", appOrigin)
	authHandler := auth.NewHandler(authService, secureCookie)

	// -------------------------------------------------------------------------
	// 3. ROUTER SETUP (chi)
	// -------------------------------------------------------------------------
	r := newRouter(productHandler, authHandler, appOrigin)
	runServer(r)
}

func configuredAppOrigin() string {
	if origin := os.Getenv("APP_ORIGIN"); origin != "" {
		return origin
	}
	return "http://localhost:5174"
}

func newRouter(productHandler *product.Handler, authHandler *auth.Handler, appOrigin string) http.Handler {
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))
	r.Use(auth.ProtectRequests(appOrigin))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "route not found", http.StatusNotFound) })

	// Health endpoint (no API version)
	r.Get("/health", healthHandler)

	// API v1 routes
	r.Route("/api/v1", func(r chi.Router) {
		// Public auth routes
		authHandler.RegisterRoutes(r)
		// Protected product routes (auth required)
		r.Group(func(r chi.Router) {
			r.Use(authHandler.Middleware)
			productHandler.RegisterRoutes(r)
		})
	})
	return r
}

func runServer(r http.Handler) {

	// -------------------------------------------------------------------------
	// 4. HTTP SERVER CONFIG
	// -------------------------------------------------------------------------
	srv := &http.Server{
		Addr:         ":8080",
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// -------------------------------------------------------------------------
	// 5. GRACEFUL SHUTDOWN
	// -------------------------------------------------------------------------
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Println("Server starting on :8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutdown signal received, stopping server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited gracefully")
}
