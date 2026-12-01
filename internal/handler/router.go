package handler

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/ryinner/go-auction/internal/store"
)

type Deps struct {
	Store     *store.Store
	JWTSecret string
	Logger    *slog.Logger
}

func NewRouter(d Deps) http.Handler {
	tokenIssuer := NewTokenIssuer(d.JWTSecret)
	responder := NewResponder(d.Logger)
	router := chi.NewRouter()

	router.Use(RequestID)
	router.Use(AccessLog(d.Logger))
	router.Use(middleware.Recoverer)

	health := NewHealth(d.Store, d.Logger.With("handler", "health"))
	auth := NewAuth(d.Store, tokenIssuer, d.Logger.With("handler", "auth"))
	lots := NewLots(d.Store, d.Logger.With("handler", "lots"))

	router.Get("/healthz", health.Check)
	router.Post("/auth/register", auth.Register)
	router.Post("/auth/login", auth.Login)
	router.Get("/lots", lots.List)
	router.Get("/lots/{id}", lots.Get)
	router.Get("/lots/{id}/bids", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	router.Group(func(r chi.Router) {
		r.Use(IdentifyUser(tokenIssuer, responder))
		r.Use(AuthOnly(responder))
		r.Post("/lots", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		r.Post("/lots/{id}/bids", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	})

	return router
}
