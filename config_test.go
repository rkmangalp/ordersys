package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rkmangalp/ordersys/internal/auth"
)

func TestDefaultFrontendOriginMatchesLocalUI(t *testing.T) {
	t.Setenv("APP_ORIGIN", "")
	if origin := configuredAppOrigin(); origin != "http://localhost:5174" {
		t.Fatalf("unexpected default origin: %s", origin)
	}
	protected := auth.ProtectRequests(configuredAppOrigin())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		name, origin, header string
		status               int
	}{
		{"local UI", "http://localhost:5174", "OrderSys", 204},
		{"other app", "http://localhost:5173", "OrderSys", 403},
		{"untrusted origin", "https://evil.example", "OrderSys", 403},
		{"missing CSRF header", "http://localhost:5174", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("X-Requested-With", tc.header)
			w := httptest.NewRecorder()
			protected.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("want %d got %d", tc.status, w.Code)
			}
		})
	}
}

func TestFrontendOriginCanBeConfigured(t *testing.T) {
	t.Setenv("APP_ORIGIN", "https://ordersys.example")
	if configuredAppOrigin() != "https://ordersys.example" {
		t.Fatal("APP_ORIGIN override was ignored")
	}
}
