package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ryinner/go-auction/internal/store"
)

type BidsStore interface {
	GetBidsByLot(ctx context.Context, lotID int) ([]store.BidProjection, error)
}

type Bids struct {
	responder
	store BidsStore
}

func NewBids(s BidsStore, log *slog.Logger) *Bids {
	return &Bids{responder: responder{log: log}, store: s}
}

type BidDTO struct {
	ID          int       `json:"id"`
	BidderEmail string    `db:"bidder_email"`
	Amount      int       `db:"amount"`
	CreatedAt   time.Time `db:"created_at"`
}

type bidsByLotResponse struct {
	bids []BidDTO
}

func (b Bids) BidsByLot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	id := chi.URLParam(r, "id")
	idNumeric, err := strconv.Atoi(id)

	if err != nil || idNumeric <= 0 {
		b.log.WarnContext(ctx, "bids get request", "err", err)
		b.Error(w, r, http.StatusBadRequest, "id must be positive integer")
		return
	}

	bids, err := b.store.GetBidsByLot(ctx, idNumeric)

	if err != nil {
		b.Internal(w, r, "selecting lots error", err)
		return
	}

	b.JSON(w, r, http.StatusOK, bidsByLotResponse{
		bids: bidProjectionsToDTOs(bids),
	})
}

func bidProjectionToDTO(p store.BidProjection) BidDTO {
	return BidDTO{
		ID:          p.ID,
		BidderEmail: p.BidderEmail,
		Amount:      p.Amount,
		CreatedAt:   p.CreatedAt,
	}
}

func bidProjectionsToDTOs(items []store.BidProjection) []BidDTO {
	result := make([]BidDTO, len(items))
	for i, item := range items {
		result[i] = bidProjectionToDTO(item)
	}
	return result
}
