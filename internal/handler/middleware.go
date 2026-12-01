package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/ryinner/go-auction/internal/logger"
)

const (
	requestIDHeader     = "X-Request-ID"
	authorizationHeader = "Authorization"
	bearerAuthType      = "Bearer"
	maxRequestIDLen     = 64
)

type userIDKey struct{}

// RequestID берёт X-Request-ID из запроса (если он адекватный) или генерирует
// новый, кладёт его в контекст и возвращает клиенту в заголовке ответа.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if !validRequestID(id) {
			id = newRequestID()
		}

		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(logger.WithRequestID(r.Context(), id)))
	})
}

// AccessLog пишет одну строку на запрос: метод, путь, статус, размер, время.
// Должен стоять после RequestID, чтобы в строке был request_id.
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 { // хендлер ничего не записал — net/http отдаст 200
				status = http.StatusOK
			}

			log.InfoContext(r.Context(), "http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"bytes", ww.BytesWritten(),
				"duration_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}

type TokenParser interface {
	Parse(token string) (*Claims, error)
}

type Responder interface {
	Error(w http.ResponseWriter, r *http.Request, code int, msg string)
}

func IdentifyUser(i TokenParser, res Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get(authorizationHeader)
			token, isTokenExists := strings.CutPrefix(authHeader, bearerAuthType+" ")
			if isTokenExists && token != "" {
				claims, err := i.Parse(token)
				if err != nil {
					res.Error(w, r, http.StatusUnauthorized, "invalid or expired token")
					return
				}
				userId := strings.TrimSpace(claims.Subject)
				if userId == "" {
					res.Error(w, r, http.StatusUnauthorized, "invalid token")
					return
				}
				numericUserId, err := strconv.Atoi(userId)
				if err != nil {
					res.Error(w, r, http.StatusUnauthorized, "invalid token")
					return
				}
				ctx := context.WithValue(r.Context(), userIDKey{}, numericUserId)
				r = r.WithContext(ctx)

			}
			next.ServeHTTP(w, r)
		})
	}
}

// Может нести проблемы с истекшим токеном, @todo если останется время подумать
// func GuestOnly(res Responder) func(http.Handler) http.Handler {
// 	return func(next http.Handler) http.Handler {
// 		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 			_, ok := UserIDFrom(r.Context())

// 			if ok {
// 				res.Error(w, r, http.StatusForbidden, "available for guest only")
// 				return
// 			}
// 			next.ServeHTTP(w, r)
// 		})
// 	}
// }

func AuthOnly(res Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, ok := UserIDFrom(r.Context())

			if !ok {
				res.Error(w, r, http.StatusUnauthorized, "authentication required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func UserIDFrom(ctx context.Context) (int, bool) {
	id, ok := ctx.Value(userIDKey{}).(int)
	return id, ok
}

// validRequestID пропускает только короткие id из безопасных символов,
// чтобы клиент не мог засунуть в логи что угодно.
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func newRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read не возвращает ошибку начиная с Go 1.24
	return hex.EncodeToString(b)
}
