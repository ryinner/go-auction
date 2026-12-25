package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ryinner/go-auction/internal/store"
)

type BidsStore interface {
	GetBidsByLot(ctx context.Context, lotID int) ([]store.BidProjection, error)
	PlaceBid(ctx context.Context, request store.PlaceBidRequest) (store.BidProjection, error)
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
	BidderEmail string    `json:"bidder_email"`
	Amount      int       `json:"amount"`
	CreatedAt   time.Time `json:"created_at"`
}

type bidsByLotResponse struct {
	Bids []BidDTO `json:"bids"`
}

func (b *Bids) ByLot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	id := chi.URLParam(r, "id")
	idNumeric, err := strconv.Atoi(id)

	if err != nil || idNumeric <= 0 {
		b.log.WarnContext(ctx, "bids by lot request", "err", err)
		b.Error(w, r, http.StatusBadRequest, "id must be positive integer")
		return
	}

	bids, err := b.store.GetBidsByLot(ctx, idNumeric)

	if err != nil {
		b.Internal(w, r, "selecting bids error", err)
		return
	}

	b.JSON(w, r, http.StatusOK, bidsByLotResponse{
		Bids: bidProjectionsToDTOs(bids),
	})
}

type BidsPlaceRequest struct {
	Amount int `json:"amount"`
}

type bidsPlaceResponse struct {
	Bid BidDTO `json:"bid"`
}

func (b *Bids) Place(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), defaultTimeout)
	defer cancel()

	id := chi.URLParam(r, "id")
	idNumeric, err := strconv.Atoi(id)

	if err != nil || idNumeric <= 0 {
		b.log.WarnContext(ctx, "bids place request", "err", err)
		b.Error(w, r, http.StatusBadRequest, "id must be positive integer")
		return
	}

	req, err := decodeJSON[BidsPlaceRequest](w, r)
	if err != nil {
		b.log.WarnContext(r.Context(), "bids place request", "err", err)
		b.Error(w, r, http.StatusBadRequest, "invalid json")
		return
	}

	if req.Amount <= 0 {
		b.Error(w, r, http.StatusBadRequest, "amount must be positive")
		return
	}

	userID, isAuth := UserIDFrom(ctx)

	if !isAuth {
		b.Error(w, r, http.StatusUnauthorized, "only authenticated users can place bid")
		return
	}

	bid, err := b.store.PlaceBid(ctx, store.PlaceBidRequest{
		BidderID: userID,
		LotID:    idNumeric,
		Amount:   req.Amount,
	})

	if err != nil {
		if errors.Is(err, store.ErrLotNotFound) {
			b.Error(w, r, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, store.ErrBidAmountLessThanAvailable) ||
			errors.Is(err, store.ErrLotOwnerCannotPlaceBidForOwnLot) ||
			errors.Is(err, store.ErrLotLeaderCannotPlaceBid) ||
			errors.Is(err, store.ErrLotIsFinished) ||
			errors.Is(err, store.ErrUpdatingLotUnknown) {
			b.Error(w, r, http.StatusConflict, err.Error())
			return
		}

		b.Internal(w, r, "place bid error", err)
		return
	}

	b.JSON(w, r, http.StatusCreated, bidsPlaceResponse{
		Bid: bidProjectionToDTO(bid),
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
