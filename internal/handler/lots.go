package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/ryinner/go-auction/internal/store"
)

type LotsStore interface {
	ListLots(ctx context.Context, req store.ListsLotsRequest) ([]store.LotProjection, error)
	GetLot(ctx context.Context, id int) (store.LotProjection, error)
	CreateLot(ctx context.Context, req store.CreateLotRequest) (store.LotProjection, error)
}

type Lots struct {
	responder
	store LotsStore
}

func NewLots(s LotsStore, log *slog.Logger) *Lots {
	return &Lots{responder: responder{log: log}, store: s}
}

type listResponse struct {
	Lots []LotDTO `json:"lots"`
}

func (l *Lots) List(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	q := r.URL.Query()

	req := store.ListsLotsRequest{
		Limit:  20,
		Offset: 0,
		Status: q.Get("status"),
	}

	var err error

	if limitStr := q.Get("limit"); limitStr != "" {
		limit, errTypecast := strconv.Atoi(limitStr)
		if errTypecast != nil || limit <= 0 || limit > 100 {
			err = errors.Join(err, errors.New("limit must be between 1 and 100"))
		} else {
			req.Limit = limit
		}
	}
	if offsetStr := q.Get("offset"); offsetStr != "" {
		offset, errTypecast := strconv.Atoi(offsetStr)
		if errTypecast != nil || offset < 0 {
			err = errors.Join(err, errors.New("offset must be zero or positive integer"))
		} else {
			req.Offset = offset
		}
	}

	if req.Status != "" && req.Status != "active" && req.Status != "finished" {
		err = errors.Join(err, errors.New("invalid status value"))
	}

	if err != nil {
		l.Error(w, r, http.StatusBadRequest, err.Error())
		return
	}

	lots, err := l.store.ListLots(ctx, req)

	if err != nil {
		l.Internal(w, r, "selecting lots error", err)
		return
	}

	l.JSON(w, r, http.StatusOK, listResponse{
		Lots: lotProjectionsToDTOs(lots),
	})
}

type getResponse struct {
	Lot LotDTO `json:"lot"`
}

func (l *Lots) Get(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	id := chi.URLParam(r, "id")
	idNumeric, err := strconv.Atoi(id)

	if err != nil || idNumeric <= 0 {
		l.log.WarnContext(ctx, "lots get request", "err", err)
		l.Error(w, r, http.StatusBadRequest, "id must be positive integer")
		return
	}

	lot, err := l.store.GetLot(ctx, idNumeric)

	if err != nil {
		if errors.Is(err, store.ErrLotNotFound) {
			l.Error(w, r, http.StatusNotFound, "lot not found")
			return
		}
		l.Internal(w, r, "selecting lots error", err)
		return
	}

	l.JSON(w, r, http.StatusOK, getResponse{
		Lot: lotProjectionToDTO(lot),
	})
}

type CreateRequest struct {
	Title      string    `json:"title"`
	Step       int       `json:"step"`
	StartPrice int       `json:"start_price"`
	EndsAt     time.Time `json:"ends_at"`
}

type createResponse struct {
	Lot LotDTO `json:"lot"`
}

const maxTitleLength = 255

func (l *Lots) Create(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	req, err := decodeJSON[CreateRequest](w, r)

	if err != nil {
		l.log.WarnContext(r.Context(), "create lot invalid json", "err", err)
		l.Error(w, r, http.StatusBadRequest, "invalid json")
		return
	}

	req.Title = strings.TrimSpace(req.Title)

	if req.Title == "" {
		err = errors.Join(err, errors.New("title is required"))
	} else if utf8.RuneCountInString(req.Title) > maxTitleLength {
		err = errors.Join(err, fmt.Errorf("title must not exceed %d characters", maxTitleLength))
	}

	if req.Step <= 0 {
		err = errors.Join(err, errors.New("step must be positive integer"))
	}

	if req.StartPrice <= 0 {
		err = errors.Join(err, errors.New("start price must be positive integer"))
	}

	if !req.EndsAt.After(time.Now()) {
		err = errors.Join(err, errors.New("ends at must be future"))
	}

	if err != nil {
		l.Error(w, r, http.StatusBadRequest, err.Error())
		return
	}

	userID, isAuth := UserIDFrom(ctx)

	if !isAuth {
		l.Error(w, r, http.StatusUnauthorized, "only authenticated users can create lot")
		return
	}

	lot, err := l.store.CreateLot(ctx, store.CreateLotRequest{
		UserId:     userID,
		Title:      req.Title,
		StartPrice: req.StartPrice,
		Step:       req.Step,
		EndsAt:     req.EndsAt,
	})

	if err != nil {
		l.Internal(w, r, "create lot error", err)
		return
	}

	l.JSON(w, r, http.StatusCreated, createResponse{
		Lot: lotProjectionToDTO(lot),
	})
}

type LotDTO struct {
	ID           int       `json:"id"`
	Title        string    `json:"title"`
	StartPrice   int       `json:"start_price"`
	CurrentPrice int       `json:"current_price"`
	Step         int       `json:"step"`
	Status       string    `json:"status"`
	EndsAt       time.Time `json:"ends_at"`
	SecondsLeft  int       `json:"seconds_left"`
	OwnerEmail   string    `json:"owner_email"`
	LeaderEmail  *string   `json:"leader_email"`
}

func lotProjectionToDTO(p store.LotProjection) LotDTO {
	return LotDTO{
		ID:           p.Id,
		Title:        p.Title,
		StartPrice:   p.StartPrice,
		CurrentPrice: p.CurrentPrice,
		Step:         p.Step,
		Status:       p.Status,
		EndsAt:       p.EndsAt,
		SecondsLeft:  p.SecondsLeft,
		OwnerEmail:   p.OwnerEmail,
		LeaderEmail:  p.LeaderEmail,
	}
}

func lotProjectionsToDTOs(items []store.LotProjection) []LotDTO {
	result := make([]LotDTO, len(items))
	for i, item := range items {
		result[i] = lotProjectionToDTO(item)
	}
	return result
}
