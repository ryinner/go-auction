package store

import (
	"context"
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

func (s *Store) GetBidsByLot(ctx context.Context, lotID int) ([]BidProjection, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT b.id, u.email as bidder_email, b.amount, b.created_At FROM bids b
		 INNER JOIN users u ON u.id = b.bidder_id
		 WHERE b.lot_id = $1
		 ORDER BY b.lot_id DESC
		 LIMIT 50
	`, lotID)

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
