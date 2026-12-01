package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type LotProjection struct {
	Id           int       `db:"id"`
	Title        string    `db:"title"`
	StartPrice   int       `db:"start_price"`
	CurrentPrice int       `db:"current_price"`
	Step         int       `db:"step"`
	Status       string    `db:"status"`
	EndsAt       time.Time `db:"ends_at"`
	SecondLeft   int       `db:"second_left"`
	OwnerEmail   string    `db:"owner_email"`
	LeaderEmail  *string   `db:"leader_email"`
}

type listsLotsRequest struct {
	limit  int
	offset int
	status string
}

const baseLotProjectioinQuery = `SELECT 
		l.id,
		l.title,
		l.start_price,
		l.current_price,
		l.step,
		l.status,
		l.ends_at,
		GREATEST(0, EXTRACT(EPOCH FROM (l.ends_at - NOW())))::int as second_left,
		u.email as owner_email,
		lu.email as leader_email
	FROM lots l
	INNER JOIN users u ON u.id = l.user_id
	LEFT JOIN users lu ON lu.id = l.leader_id`

var ErrLotNotFound = errors.New("lot not found")

func (s *Store) ListLots(ctx context.Context, req listsLotsRequest) ([]LotProjection, error) {
	var args []any
	argsID := 1
	query := baseLotProjectioinQuery

	if req.status != "" {
		query += " WHERE l.status = $1"
		args = append(args, req.status)
		argsID++
	}

	query += fmt.Sprintf(" ORDER BY l.id DESС LIMIT $%d OFFSET $%d", argsID, argsID+1)
	args = append(args, req.limit, req.offset)
	argsID++

	rows, err := s.pool.Query(ctx, query, args...)

	if err != nil {
		return nil, fmt.Errorf("selecting lots: %w", err)
	}
	defer rows.Close()
	lots, err := pgx.CollectRows(rows, pgx.RowToStructByName[LotProjection])
	if err != nil {
		return nil, fmt.Errorf("collection lots rows: %w", err)
	}

	return lots, nil
}

func (s *Store) GetLot(ctx context.Context, id int) (LotProjection, error) {
	query := baseLotProjectioinQuery + "WHERE l.id = $1"

	rows, err := s.pool.Query(ctx, query, id)
	if err != nil {
		return LotProjection{}, fmt.Errorf("querying lot by id: %w", err)
	}
	defer rows.Close()

	lot, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[LotProjection])

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LotProjection{}, ErrLotNotFound
		}
		return LotProjection{}, fmt.Errorf("collecting lot row: %w", err)
	}

	return lot, nil
}
