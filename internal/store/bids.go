package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type BidProjection struct {
	ID          int       `db:"id"`
	BidderEmail string    `db:"bidder_email"`
	Amount      int       `db:"amount"`
	CreatedAt   time.Time `db:"created_at"`
}

const baseProjectionQuery = `SELECT b.id, u.email as bidder_email, b.amount, b.created_At FROM bids b
		 INNER JOIN users u ON u.id = b.bidder_id`

var ErrBidNotFound = errors.New("bid not found")
var ErrLotIsFinished = errors.New("lot already finished")
var ErrBidAmountLessThanAvailable = errors.New("bid amount less than available")
var ErrLotOwnerCannotPlaceBidForOwnLot = errors.New("owner of the lot cannot place bid for own lot")
var ErrLotLeaderCannotPlaceBid = errors.New("leader of the lot cannot place bid")
var ErrUpdatingLotUnknown = errors.New("unknown updating lot error")

func (s *Store) GetBidsByLot(ctx context.Context, lotID int) ([]BidProjection, error) {
	query := baseProjectionQuery + ` WHERE b.lot_id = $1
		 ORDER BY b.id DESC
		 LIMIT 50`
	rows, err := s.pool.Query(ctx, query, lotID)

	if err != nil {
		return nil, fmt.Errorf("selecting bids: %w", err)
	}

	defer rows.Close()

	bids, err := pgx.CollectRows(rows, pgx.RowToStructByName[BidProjection])
	if err != nil {
		return nil, fmt.Errorf("collecting bids: %w", err)
	}

	return bids, nil
}

func (s *Store) GetBidById(ctx context.Context, bidID int) (BidProjection, error) {
	query := baseProjectionQuery + " WHERE b.id = $1"

	bidProjection := BidProjection{}

	err := s.pool.QueryRow(ctx, query, bidID).Scan(&bidProjection.ID, &bidProjection.BidderEmail, &bidProjection.Amount, &bidProjection.CreatedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BidProjection{}, ErrBidNotFound
		}

		return BidProjection{}, fmt.Errorf("get bid by id error: %w", err)
	}

	return bidProjection, nil
}

type PlaceBidRequest struct {
	BidderID int
	LotID    int
	Amount   int
}

func (s *Store) PlaceBid(ctx context.Context, req PlaceBidRequest) (BidProjection, error) {
	tx, err := s.pool.Begin(ctx)

	if err != nil {
		return BidProjection{}, fmt.Errorf("starting transaction error: %w", err)
	}

	tag, err := tx.Exec(ctx, `UPDATE lots SET current_price = $1, leader_id = $2
		WHERE id = $3 AND status = $4 AND current_price + step <= $1 AND owner_id != $2 AND leader_id IS DISTINCT FROM $2 AND ends_at > now()`,
		req.Amount, req.BidderID, req.LotID, LotsStatuses.Active)
	if err != nil {
		tx.Rollback(ctx)
		return BidProjection{}, fmt.Errorf("updating lot error: %w", err)
	} else if tag.RowsAffected() == 0 {
		tx.Rollback(ctx)
		lot, err := s.GetLot(ctx, req.LotID)

		if err != nil {
			return BidProjection{}, err
		}

		if lot.Status != LotsStatuses.Active || lot.SecondsLeft < 1 {
			return BidProjection{}, ErrLotIsFinished
		}

		if lot.CurrentPrice+lot.Step > req.Amount {
			return BidProjection{}, ErrBidAmountLessThanAvailable
		}
		if lot.OwnerID == req.BidderID {
			return BidProjection{}, ErrLotOwnerCannotPlaceBidForOwnLot
		}
		if lot.LeaderId != nil && *lot.LeaderId == req.BidderID {
			return BidProjection{}, ErrLotLeaderCannotPlaceBid
		}

		return BidProjection{}, ErrUpdatingLotUnknown
	}

	var bidID int
	err = tx.QueryRow(ctx, `INSERT INTO bids (lot_id, bidder_id, amount) VALUES ($1, $2, $3) RETURNING id`, req.LotID, req.BidderID, req.Amount).Scan(&bidID)

	if err != nil {
		tx.Rollback(ctx)
		return BidProjection{}, fmt.Errorf("creating bid error: %w", err)
	}
	err = tx.Commit(ctx)

	if err != nil {
		return BidProjection{}, fmt.Errorf("creating bid commit tx error: %w", err)
	}

	return s.GetBidById(ctx, bidID)
}
