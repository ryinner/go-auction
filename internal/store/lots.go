package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type LotProjection struct {
		Id           int       `db:"id" `
		Title        string    `db:"title" `
		StartPrice   int       `db:"start_price" `
		CurrentPrice int       `db:"current_price"`
		Step         int       `db:"step" `
		Status       string    `db:"status" `
		EndsAt       time.Time `db:"ends_at" `
		SecondsLeft  int       `db:"seconds_left" `
		OwnerID      int       `db:"owner_id"`
		OwnerEmail   string    `db:"owner_email"`
		LeaderId     *int      `db:"leader_id"`
		LeaderEmail  *string   `db:"leader_email"`
}

type ListsLotsRequest struct {
	Limit  int
	Offset int
	Status string
}

type lotsStatuses struct {
	Active   string
	Finished string
}

var LotsStatuses = lotsStatuses{
	Active:   "active",
	Finished: "finished",
}

const baseLotProjectionQuery = `SELECT 
		l.id,
		l.title,
		l.start_price,
		l.current_price,
		l.step,
		l.status,
		l.ends_at,
		GREATEST(0, EXTRACT(EPOCH FROM (l.ends_at - NOW())))::int as seconds_left,
		u.id as owner_id,
		u.email as owner_email,
		lu.id as leader_id
		lu.email as leader_email
	FROM lots l
	INNER JOIN users u ON u.id = l.user_id
	LEFT JOIN users lu ON lu.id = l.leader_id`

var ErrLotNotFound = errors.New("lot not found")

func (s *Store) ListLots(ctx context.Context, req ListsLotsRequest) ([]LotProjection, error) {
	var args []any
	argsID := 1
	query := baseLotProjectionQuery

	if req.Status != "" {
		query += " WHERE l.status = $1"
		args = append(args, req.Status)
		argsID++
	}

	query += fmt.Sprintf(" ORDER BY l.id DESC LIMIT $%d OFFSET $%d", argsID, argsID+1)
	args = append(args, req.Limit, req.Offset)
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
	query := baseLotProjectionQuery + " WHERE l.id = $1"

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

type CreateLotRequest struct {
	Title      string
	StartPrice int
	Step       int
	EndsAt     time.Time
	UserId     int
}

func (s *Store) CreateLot(ctx context.Context, req CreateLotRequest) (LotProjection, error) {
	var lotID int

	err := s.pool.QueryRow(ctx,
		"INSERT INTO lots (title, start_price, current_price, step, ends_at, user_id, leader_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id",
		req.Title, req.StartPrice, req.StartPrice, req.Step, req.EndsAt, req.UserId, nil,
	).Scan(&lotID)

	if err != nil {
		return LotProjection{}, fmt.Errorf("creating lot error: %w", err)
	}

	return s.GetLot(ctx, lotID)
}
