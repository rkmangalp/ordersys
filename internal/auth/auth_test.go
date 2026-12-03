package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type testSession struct {
	userID  string
	expires time.Time
}
type memoryRepo struct {
	mu       sync.Mutex
	users    map[string]User
	sessions map[string]testSession
	failure  error
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{users: map[string]User{}, sessions: map[string]testSession{}}
}
func (r *memoryRepo) Create(ctx context.Context, u *User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range r.users {
		if v.Username == u.Username || v.Email == u.Email {
			return ErrUserAlreadyExists
		}
	}
	u.ID = fmt.Sprint(len(r.users) + 1)
	r.users[u.ID] = *u
	return nil
}
func (r *memoryRepo) GetByIdentifier(ctx context.Context, id string) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failure != nil {
		return nil, r.failure
	}
	for _, v := range r.users {
		if v.Username == id || v.Email == id {
			copy := v
			return &copy, nil
		}
	}
	return nil, ErrUserNotFound
}
func (r *memoryRepo) CreateSession(ctx context.Context, id, expected, hash string, expires time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.users[id].PasswordHash != expected {
		return ErrInvalidCredentials
	}
	r.sessions[hash] = testSession{id, expires}
	return nil
}
func (r *memoryRepo) GetSessionUser(ctx context.Context, hash string, now time.Time) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failure != nil {
		return nil, r.failure
	}
	s, ok := r.sessions[hash]
	if !ok || !now.Before(s.expires) {
		return nil, ErrUnauthorized
	}
	u := r.users[s.userID]
	return &u, nil
}
func (r *memoryRepo) DeleteSession(ctx context.Context, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, hash)
	return nil
}
func (r *memoryRepo) ChangePassword(ctx context.Context, id, old, newHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.users[id]
	if u.PasswordHash != old {
		return ErrInvalidCredentials
	}
	u.PasswordHash = newHash
	r.users[id] = u
	for hash, s := range r.sessions {
		if s.userID == id {
			delete(r.sessions, hash)
		}
	}
	return nil
}

func testRouter(repo Repository, secure bool) (http.Handler, *Handler) {
	h := NewHandler(NewService(repo), secure)
	r := chi.NewRouter()
	r.Use(ProtectRequests("http://localhost:5173"))
	r.Route("/api/v1", func(r chi.Router) {
		h.RegisterRoutes(r)
		r.With(h.Middleware).Get("/protected", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, CurrentUser(r.Context())) })
		r.With(h.Middleware, RequireRole("admin")).Post("/admin", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	})
	return r, h
}
func perform(router http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "OrderSys")
	req.Header.Set("Origin", "http://localhost:5173")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}
func requireStatus(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("want %d got %d: %s", status, w.Code, w.Body.String())
	}
}

const registerBody = `{"username":"alice","email":"alice@example.com","password":"a long original passphrase"}`
const loginBody = `{"identifier":"alice","password":"a long original passphrase"}`

func TestAccountLifecycle(t *testing.T) {
	repo := newMemoryRepo()
	router, _ := testRouter(repo, true)
	w := perform(router, "POST", "/api/v1/auth/register", registerBody, nil)
	requireStatus(t, w, 201)
	if strings.Contains(w.Body.String(), "password") {
		t.Fatal("password hash leaked")
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("registration should require explicit sign-in")
	}
	u, _ := repo.GetByIdentifier(context.Background(), "alice")
	if u.Role != "customer" || u.PasswordHash == "a long original passphrase" {
		t.Fatal("unsafe account defaults")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("a long original passphrase")) != nil {
		t.Fatal("password not hashed correctly")
	}
	requireStatus(t, perform(router, "POST", "/api/v1/auth/register", registerBody, nil), 409)
	requireStatus(t, perform(router, "GET", "/api/v1/protected", "", nil), 401)
	w = perform(router, "POST", "/api/v1/auth/login", loginBody, nil)
	requireStatus(t, w, 200)
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatalf("unsafe cookie: %+v", cookie)
	}
	if _, ok := repo.sessions[cookie.Value]; ok {
		t.Fatal("raw session stored")
	}
	if _, ok := repo.sessions[hashToken(cookie.Value)]; !ok {
		t.Fatal("session hash missing")
	}
	requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", cookie), 200)
	requireStatus(t, perform(router, "POST", "/api/v1/admin", "{}", cookie), 403)
	admin := repo.users[u.ID]
	admin.Role = "admin"
	repo.users[u.ID] = admin
	requireStatus(t, perform(router, "POST", "/api/v1/admin", "{}", cookie), 204)
	// Existing sessions see role updates from MySQL rather than stale token claims.
	admin.Role = "customer"
	repo.users[u.ID] = admin
	requireStatus(t, perform(router, "POST", "/api/v1/admin", "{}", cookie), 403)
	requireStatus(t, perform(router, "POST", "/api/v1/auth/logout", "", cookie), 204)
	requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", cookie), 401)
	requireStatus(t, perform(router, "POST", "/api/v1/auth/logout", "", cookie), 204)
}

func TestPasswordChangeRevokesEverySession(t *testing.T) {
	repo := newMemoryRepo()
	router, _ := testRouter(repo, false)
	requireStatus(t, perform(router, "POST", "/api/v1/auth/register", registerBody, nil), 201)
	first := perform(router, "POST", "/api/v1/auth/login", loginBody, nil).Result().Cookies()[0]
	second := perform(router, "POST", "/api/v1/auth/login", loginBody, nil).Result().Cookies()[0]
	requireStatus(t, perform(router, "PUT", "/api/v1/auth/password", `{"current_password":"wrong","new_password":"a different long password"}`, first), 401)
	requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", second), 200)
	w := perform(router, "PUT", "/api/v1/auth/password", `{"current_password":"a long original passphrase","new_password":"a different long password"}`, first)
	requireStatus(t, w, 204)
	if w.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("cookie not cleared")
	}
	for _, c := range []*http.Cookie{first, second} {
		requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", c), 401)
	}
	requireStatus(t, perform(router, "POST", "/api/v1/auth/login", loginBody, nil), 401)
	requireStatus(t, perform(router, "POST", "/api/v1/auth/login", `{"identifier":"ALICE@example.com","password":"a different long password"}`, nil), 200)
}

func TestInputAndLoginFailures(t *testing.T) {
	repo := newMemoryRepo()
	router, _ := testRouter(repo, false)
	cases := []struct {
		name, body string
		status     int
	}{
		{"malformed", `{`, 400}, {"trailing", registerBody + ` {}`, 400}, {"role injection", `{"username":"alice","email":"alice@example.com","password":"a long original passphrase","role":"admin"}`, 400},
		{"short password", `{"username":"alice","email":"alice@example.com","password":"short"}`, 400}, {"bad email", `{"username":"alice","email":"bad","password":"a long original passphrase"}`, 400},
		{"bad username", `{"username":"a@b","email":"alice@example.com","password":"a long original passphrase"}`, 400}, {"too large", `{"password":"` + strings.Repeat("x", 17000) + `"}`, 413},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, perform(router, "POST", "/api/v1/auth/register", tt.body, nil), tt.status)
		})
	}
	requireStatus(t, perform(router, "POST", "/api/v1/auth/register", registerBody, nil), 201)
	a := perform(router, "POST", "/api/v1/auth/login", `{"identifier":"alice","password":"wrong"}`, nil)
	b := perform(router, "POST", "/api/v1/auth/login", `{"identifier":"missing","password":"wrong"}`, nil)
	requireStatus(t, a, 401)
	requireStatus(t, b, 401)
	if a.Body.String() != b.Body.String() {
		t.Fatal("login reveals account existence")
	}
	repo.failure = errors.New("database unavailable")
	w := perform(router, "POST", "/api/v1/auth/login", loginBody, nil)
	requireStatus(t, w, 500)
	if strings.Contains(w.Body.String(), "database") {
		t.Fatal("internal error leaked")
	}
}

func TestCSRFAndMediaType(t *testing.T) {
	router, _ := testRouter(newMemoryRepo(), false)
	for _, tt := range []struct {
		header, origin, media string
		status                int
	}{
		{"", "http://localhost:5173", "application/json", 403}, {"OrderSys", "https://evil.example", "application/json", 403}, {"OrderSys", "http://localhost:5173", "text/plain", 415},
	} {
		req := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(registerBody))
		req.Header.Set("Origin", tt.origin)
		req.Header.Set("Content-Type", tt.media)
		req.Header.Set("X-Requested-With", tt.header)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		requireStatus(t, w, tt.status)
	}
	requireStatus(t, perform(router, "GET", "/api/v1/auth/login", "", nil), 405)
	requireStatus(t, perform(router, "POST", "/api/v1/api/v1/auth/login", loginBody, nil), 404)
}

func TestSessionExpiryAndReplacement(t *testing.T) {
	repo := newMemoryRepo()
	router, _ := testRouter(repo, false)
	perform(router, "POST", "/api/v1/auth/register", registerBody, nil)
	first := perform(router, "POST", "/api/v1/auth/login", loginBody, nil).Result().Cookies()[0]
	second := perform(router, "POST", "/api/v1/auth/login", loginBody, first).Result().Cookies()[0]
	if first.Value == second.Value {
		t.Fatal("session did not rotate")
	}
	requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", first), 401)
	session := repo.sessions[hashToken(second.Value)]
	session.expires = time.Now().Add(-time.Second)
	repo.sessions[hashToken(second.Value)] = session
	requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", second), 401)
	requireStatus(t, perform(router, "GET", "/api/v1/auth/me", "", &http.Cookie{Name: CookieName, Value: "bad"}), 401)
}

func TestLimiterConcurrentAndBounded(t *testing.T) {
	limiter := NewLimiter(3, time.Minute)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	now := time.Now()
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if limiter.allow("ip", now) {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 3 {
		t.Fatalf("allowed %d", allowed)
	}
	if !limiter.allow("ip", now.Add(time.Minute)) {
		t.Fatal("window not reset")
	}
	for i := 0; i < 10000; i++ {
		limiter.entries[fmt.Sprint(i)] = window{until: now.Add(time.Hour)}
	}
	if limiter.allow("new", now) {
		t.Fatal("capacity must fail closed")
	}
}

func TestHTTPRateLimit(t *testing.T) {
	router, _ := testRouter(newMemoryRepo(), false)
	for i := 0; i < 20; i++ {
		requireStatus(t, perform(router, "POST", "/api/v1/auth/login", `{}`, nil), 401)
	}
	w := perform(router, "POST", "/api/v1/auth/login", `{}`, nil)
	requireStatus(t, w, 429)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("retry guidance missing")
	}
}

func TestPasswordPolicyAndSerialization(t *testing.T) {
	for _, password := range []string{"abcdef", "界界界界界界"} {
		if err := validatePassword(password); err != nil {
			t.Fatalf("six-character password rejected: %v", err)
		}
	}
	for _, v := range []string{"short", strings.Repeat("a", 73), strings.Repeat("界", 25)} {
		if validatePassword(v) == nil {
			t.Fatal("invalid password accepted")
		}
	}
	if validatePassword("a long password with spaces") != nil {
		t.Fatal("passphrase rejected")
	}
	data, _ := json.Marshal(User{PasswordHash: "must-stay-secret"})
	if strings.Contains(string(data), "must-stay-secret") {
		t.Fatal("hash serialized")
	}
}
