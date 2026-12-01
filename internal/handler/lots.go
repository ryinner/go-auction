package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/ryinner/go-auction/internal/store"
)

type LotsStore interface {
	ListLots(ctx context.Context, req store.ListsLotsRequest) ([]store.LotProjection, error)
	GetLot(ctx context.Context, id int) (store.LotProjection, error)
}

type Lots struct {
	responder
	store LotsStore
}

func NewLots(s LotsStore, log *slog.Logger) *Lots {
	return &Lots{responder: responder{log: log}, store: s}
}

type listResponse struct {
	Lots []store.LotProjection `json:"lots"`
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
		limit, err := strconv.Atoi(limitStr)
		if err != nil || limit <= 0 || limit > 100 {
			err = errors.Join(err, errors.New("limit must be between 1 and 100"))
		} else {
			req.Limit = limit
		}
	}
	if offsetStr := q.Get("offset"); offsetStr != "" {
		offset, err := strconv.Atoi(offsetStr)
		if err != nil || offset < 0 {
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
		Lots: lots,
	})
}

type getResponse struct {
	Lot store.LotProjection `json:"lot"`
}

func (l *Lots) Get(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	id := chi.URLParam(r, "id")

	if id == "" {
		l.log.WarnContext(ctx, "lots get request", "err", errors.New("lots get id empty"))
		l.Error(w, r, http.StatusBadRequest, "invalid param")
		return
	}

	idNumeric, err := strconv.Atoi(id)

	if err != nil || idNumeric <= 0 {
		l.log.WarnContext(ctx, "lots get request", "err", err)
		l.Error(w, r, http.StatusBadRequest, "id must be positive integrer")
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
		Lot: lot,
	})
}
