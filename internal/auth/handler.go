package auth

import (
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"io"
	"log"
	"mime"
	"net/http"
	"time"
)

const CookieName = "ordersys_session"

type Handler struct {
	service      *Service
	secureCookie bool
	limiter      *Limiter
}

func NewHandler(s *Service, secure bool) *Handler {
	return &Handler{service: s, secureCookie: secure, limiter: NewLimiter(20, time.Minute)}
}
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.With(h.limiter.Middleware).Post("/register", h.Register)
		r.With(h.limiter.Middleware).Post("/login", h.Login)
		r.Post("/logout", h.Logout)
		r.Group(func(r chi.Router) {
			r.Use(h.Middleware)
			r.Get("/me", h.Me)
			r.With(h.limiter.Middleware).Put("/password", h.ChangePassword)
		})
	})
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, 415, "unsupported_media_type", "Use Content-Type: application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(dst); err == nil {
		if decoder.Decode(&struct{}{}) == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, 413, "payload_too_large", "Request body is too large.")
	} else {
		writeError(w, 400, "invalid_json", "Send one JSON object with the documented fields.")
	}
	return false
}
func serviceError(w http.ResponseWriter, err error) {
	var validation *ValidationError
	switch {
	case errors.As(err, &validation):
		writeError(w, 400, "validation_failed", validation.Error())
	case errors.Is(err, ErrPasswordUnchanged):
		writeError(w, 400, "validation_failed", err.Error())
	case errors.Is(err, ErrUserAlreadyExists):
		writeError(w, 409, "account_exists", err.Error())
	case errors.Is(err, ErrInvalidCredentials):
		writeError(w, 401, "invalid_credentials", err.Error())
	case errors.Is(err, ErrUnauthorized):
		writeError(w, 401, "unauthorized", err.Error())
	default:
		log.Printf("auth operation failed: %v", err)
		writeError(w, 500, "internal_error", "Unable to complete this request. Try again.")
	}
}
func (h *Handler) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteStrictMode, MaxAge: int(SessionLifetime.Seconds()), Expires: time.Now().Add(SessionLifetime)})
}
func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0)})
}
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	u, err := h.service.Register(r.Context(), req)
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"user": u, "message": "Account created. Sign in to continue."})
}
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	u, token, err := h.service.Login(r.Context(), req)
	if err != nil {
		serviceError(w, err)
		return
	}
	// Replace any prior browser session rather than leaving it active.
	if old, err := r.Cookie(CookieName); err == nil {
		if err = h.service.Logout(r.Context(), old.Value); err != nil {
			_ = h.service.Logout(r.Context(), token)
			serviceError(w, err)
			return
		}
	}
	h.setCookie(w, token)
	writeJSON(w, 200, map[string]any{"user": u})
}
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(CookieName); err == nil {
		if err = h.service.Logout(r.Context(), cookie.Value); err != nil {
			serviceError(w, err)
			return
		}
	}
	h.clearCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
}
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"user": CurrentUser(r.Context())})
}
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req ChangePasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.service.ChangePassword(r.Context(), CurrentUser(r.Context()), req); err != nil {
		serviceError(w, err)
		return
	}
	h.clearCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
}
