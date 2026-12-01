package handler

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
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
	router.Use(IdentifyUser(tokenIssuer, responder))

	health := NewHealth(d.Store, d.Logger.With("handler", "health"))
	auth := NewAuth(d.Store, tokenIssuer, d.Logger.With("handler", "auth"))

	router.Get("/healthz", health.Check)

	router.Group(func(r chi.Router) {
		r.Use(GuestOnly(responder))
		r.Post("/auth/register", auth.Register)
		r.Post("/auth/login", auth.Login)
	})

	return router
}
