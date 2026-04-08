package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"user_persona/services/user-service/internal/domain"
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) GetByID(ctx context.Context, userID int64) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, phone, status, created_at, updated_at FROM persona_user WHERE id = ?`, userID)
	return scanUser(row)
}

func (r *UserRepository) GetByPhone(ctx context.Context, phone string) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, phone, status, created_at, updated_at FROM persona_user WHERE phone = ?`, phone)
	return scanUser(row)
}

func (r *UserRepository) GetOrCreate(ctx context.Context, phone string) (*domain.User, error) {
	user, err := r.GetByPhone(ctx, phone)
	if err != nil {
		return nil, err
	}
	if user != nil {
		return user, nil
	}

	now := time.Now()
	result, err := r.db.ExecContext(ctx, `
INSERT INTO persona_user(phone, status, created_at, updated_at)
VALUES (?, 1, ?, ?)
ON DUPLICATE KEY UPDATE updated_at = VALUES(updated_at)`, phone, now, now)
	if err != nil {
		return nil, err
	}

	if id, err := result.LastInsertId(); err == nil && id > 0 {
		return &domain.User{
			ID:        id,
			Phone:     phone,
			Status:    1,
			CreatedAt: now,
			UpdatedAt: now,
		}, nil
	}

	return r.GetByPhone(ctx, phone)
}

func scanUser(row *sql.Row) (*domain.User, error) {
	var user domain.User
	err := row.Scan(&user.ID, &user.Phone, &user.Status, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &user, nil
}
