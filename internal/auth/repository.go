package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"time"
)

type Repository interface {
	Create(context.Context, *User) error
	GetByIdentifier(context.Context, string) (*User, error)
	CreateSession(ctx context.Context, userID, expectedHash, tokenHash string, expires time.Time) error
	GetSessionUser(context.Context, string, time.Time) (*User, error)
	DeleteSession(context.Context, string) error
	ChangePassword(ctx context.Context, userID, oldHash, newHash string) error
}
type MySQLRepository struct{ db *sql.DB }

func NewMySQLRepository(db *sql.DB) *MySQLRepository { return &MySQLRepository{db: db} }
func (r *MySQLRepository) Create(ctx context.Context, u *User) error {
	u.ID = uuid.NewString()
	u.CreatedAt = time.Now()
	u.UpdatedAt = u.CreatedAt
	_, err := r.db.ExecContext(ctx, `INSERT INTO users (id,username,email,password_hash,role,created_at,updated_at) VALUES (?,?,?,?,?,?,?)`, u.ID, u.Username, u.Email, u.PasswordHash, u.Role, u.CreatedAt, u.UpdatedAt)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrUserAlreadyExists
	}
	return err
}

type scanner interface{ Scan(...any) error }

func scanUser(row scanner) (*User, error) {
	u := &User{}
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read user: %w", err)
	}
	return u, nil
}
func (r *MySQLRepository) GetByIdentifier(ctx context.Context, identifier string) (*User, error) {
	return scanUser(r.db.QueryRowContext(ctx, `SELECT id,COALESCE(username,''),email,password_hash,role,created_at,updated_at FROM users WHERE username=? OR email=? LIMIT 1`, identifier, identifier))
}
func (r *MySQLRepository) CreateSession(ctx context.Context, userID, expectedHash, tokenHash string, expires time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var currentHash string
	if err = tx.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=? FOR UPDATE`, userID).Scan(&currentHash); err != nil {
		return err
	}
	if currentHash != expectedHash {
		return ErrInvalidCredentials
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE user_id=? AND expires_at<=?`, userID, time.Now()); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO auth_sessions (token_hash,user_id,expires_at) VALUES (?,?,?)`, tokenHash, userID, expires); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *MySQLRepository) GetSessionUser(ctx context.Context, hash string, now time.Time) (*User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, `SELECT u.id,COALESCE(u.username,''),u.email,u.password_hash,u.role,u.created_at,u.updated_at FROM auth_sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?`, hash, now))
	if errors.Is(err, ErrUserNotFound) {
		return nil, ErrUnauthorized
	}
	return u, err
}
func (r *MySQLRepository) DeleteSession(ctx context.Context, hash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE token_hash=?`, hash)
	return err
}
func (r *MySQLRepository) ChangePassword(ctx context.Context, userID, oldHash, newHash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=?,updated_at=? WHERE id=? AND BINARY password_hash=?`, newHash, time.Now(), userID, oldHash)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrInvalidCredentials
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE user_id=?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}
