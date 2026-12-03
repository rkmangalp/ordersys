package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/rkmangalp/ordersys/internal/auth"
	"github.com/rkmangalp/ordersys/internal/product"
)

// Opt in with MYSQL_TEST_DSN pointing to a local server with CREATE DATABASE
// permission. Every run uses a unique database and drops only that database.
func TestMySQLAccountAndProductFlow(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("set MYSQL_TEST_DSN for isolated MySQL integration tests")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	cfg.MultiStatements = true
	cfg.ParseTime = true
	server, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	name := fmt.Sprintf("ordersys_auth_test_%d", time.Now().UnixNano())
	if _, err = server.Exec("CREATE DATABASE `" + name + "`"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := server.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Error(err)
		}
	})
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files, err := filepath.Glob("cmd/migrate/migrations/*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(body)); err != nil {
			t.Fatalf("migration %s: %v", file, err)
		}
	}
	repo := auth.NewMySQLRepository(db)
	handler := auth.NewHandler(auth.NewService(repo), false)
	router := newRouter(product.NewHandler(product.NewService(product.NewMySQLRepository(db))), handler, "http://localhost:5173")
	call := func(method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "OrderSys")
		req.Header.Set("Origin", "http://localhost:5173")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: want %d got %d: %s", method, path, want, w.Code, w.Body.String())
		}
		return w
	}
	call("GET", "/health", "", nil, 200)
	call("GET", "/api/v1/products/", "", nil, 401)
	register := `{"username":"alice","email":"alice@example.com","password":"a long original passphrase"}`
	login := `{"identifier":"alice","password":"a long original passphrase"}`
	call("POST", "/api/v1/auth/register", register, nil, 201)
	call("POST", "/api/v1/auth/register", register, nil, 409)
	call("POST", "/api/v1/auth/login", `{"identifier":"alice","password":"wrong"}`, nil, 401)
	first := call("POST", "/api/v1/auth/login", login, nil, 200).Result().Cookies()[0]
	second := call("POST", "/api/v1/auth/login", login, nil, 200).Result().Cookies()[0]
	call("GET", "/api/v1/auth/me", "", first, 200)
	call("GET", "/api/v1/products/?page=1&page_size=10", "", first, 200)
	payload := `{"sku":"TEST-1","name":"Test box","price_cents":1250,"category":"Packaging"}`
	call("POST", "/api/v1/products/", payload, first, 403)
	if _, err = db.Exec(`UPDATE users SET role='admin' WHERE username='alice'`); err != nil {
		t.Fatal(err)
	}
	w := call("POST", "/api/v1/products/", payload, first, 201)
	var p product.Product
	if err = json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/v1/products/"+p.ID, "", first, 200)
	call("POST", "/api/v1/products/", payload, first, 409)
	call("PUT", "/api/v1/products/"+p.ID, `{"name":"Updated box"}`, first, 200)
	call("DELETE", "/api/v1/products/"+p.ID, "", first, 204)
	call("GET", "/api/v1/products/"+p.ID, "", first, 404)
	// Password update revokes two persisted sessions in the same SQL transaction.
	userBefore, _ := repo.GetByIdentifier(context.Background(), "alice")
	call("PUT", "/api/v1/auth/password", `{"current_password":"a long original passphrase","new_password":"a different long passphrase"}`, first, 204)
	call("GET", "/api/v1/auth/me", "", first, 401)
	call("GET", "/api/v1/auth/me", "", second, 401)
	call("POST", "/api/v1/auth/login", login, nil, 401)
	// A login that verified an old hash cannot issue a session after the change.
	if err = repo.CreateSession(context.Background(), userBefore.ID, userBefore.PasswordHash, strings.Repeat("a", 64), time.Now().Add(time.Hour)); err != auth.ErrInvalidCredentials {
		t.Fatalf("stale credential: %v", err)
	}
	fresh := call("POST", "/api/v1/auth/login", `{"identifier":"alice@example.com","password":"a different long passphrase"}`, nil, 200).Result().Cookies()[0]
	call("POST", "/api/v1/auth/logout", "", fresh, 204)
	call("GET", "/api/v1/auth/me", "", fresh, 401)
	// Schema preserves older accounts without a username.
	if _, err = db.Exec(`INSERT INTO users (id,email,password_hash) VALUES ('legacy-id','legacy@example.com','unused')`); err != nil {
		t.Fatal(err)
	}
	legacy, err := repo.GetByIdentifier(context.Background(), "legacy@example.com")
	if err != nil || legacy.Username != "" {
		t.Fatalf("legacy lookup: %v", err)
	}
	// Force the revocation statement to fail; the password update must roll back.
	beforeFailure, err := repo.GetByIdentifier(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`RENAME TABLE auth_sessions TO auth_sessions_hold`); err != nil {
		t.Fatal(err)
	}
	if err = repo.ChangePassword(context.Background(), beforeFailure.ID, beforeFailure.PasswordHash, "should-roll-back"); err == nil {
		t.Fatal("expected storage failure")
	}
	afterFailure, err := repo.GetByIdentifier(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if afterFailure.PasswordHash != beforeFailure.PasswordHash {
		t.Fatal("password changed despite failed session revocation")
	}
	if _, err = db.Exec(`RENAME TABLE auth_sessions_hold TO auth_sessions`); err != nil {
		t.Fatal(err)
	}
}
