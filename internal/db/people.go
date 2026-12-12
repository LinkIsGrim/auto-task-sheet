package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/linkisgrim/auto-task-sheet/internal/domain"
)

// Person is someone who uses the tool.
type Person struct {
	ID             int64
	GincanaID      string
	Name           string
	TelegramUserID *int64
	Grants         []domain.Grant
	Disabled       bool
}

// Actor returns the person as a domain actor.
func (p Person) Actor() domain.Actor { return domain.Actor{PersonID: p.ID, Grants: p.Grants} }

// Errors for one-time secrets.
var (
	ErrExpired   = errors.New("expirado")
	ErrUsed      = errors.New("já usado")
	ErrConflict  = errors.New("a tarefa mudou enquanto você editava; recarregue")
	ErrTGInUse   = errors.New("esta conta do Telegram já está ligada a outra pessoa")
	ErrNoPending = errors.New("não há relato pendente")
)

// NewSecret returns a random URL-safe secret and its hash for storage.
func NewSecret() (secret string, hash []byte) {
	b := make([]byte, 18)
	rand.Read(b)
	secret = base64.RawURLEncoding.EncodeToString(b)
	return secret, HashSecret(secret)
}

// HashSecret hashes a secret for lookup.
func HashSecret(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// CreatePerson adds a person with roles.
func (s *Store) CreatePerson(ctx context.Context, gincanaID, name string, grants []domain.Grant) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO person (gincana_id, name) VALUES ($1, $2) RETURNING id`, gincanaID, name).Scan(&id); err != nil {
			return err
		}
		for _, g := range grants {
			if _, err := tx.Exec(ctx, `INSERT INTO person_role (person_id, role, setor_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, id, g.Role, g.Setor); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// GetPerson loads a person and their roles.
func (s *Store) GetPerson(ctx context.Context, id int64) (Person, error) {
	var p Person
	err := s.Pool.QueryRow(ctx, `SELECT id, gincana_id, name, telegram_user_id, disabled FROM person WHERE id = $1`, id).
		Scan(&p.ID, &p.GincanaID, &p.Name, &p.TelegramUserID, &p.Disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT role, setor_id FROM person_role WHERE person_id = $1 ORDER BY role, setor_id`, id)
	if err != nil {
		return p, err
	}
	p.Grants, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (domain.Grant, error) {
		var g domain.Grant
		return g, r.Scan(&g.Role, &g.Setor)
	})
	return p, err
}

// PersonByTelegram finds the person linked to a Telegram account.
func (s *Store) PersonByTelegram(ctx context.Context, telegramUserID int64) (Person, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `SELECT id FROM person WHERE telegram_user_id = $1 AND NOT disabled`, telegramUserID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Person{}, ErrNotFound
	}
	if err != nil {
		return Person{}, err
	}
	return s.GetPerson(ctx, id)
}

// ListPeople lists a gincana's people with their roles, by name.
func (s *Store) ListPeople(ctx context.Context, gincanaID string) ([]Person, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM person WHERE gincana_id = $1 ORDER BY name, id`, gincanaID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	out := make([]Person, 0, len(ids))
	for _, id := range ids {
		p, err := s.GetPerson(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// CreateInvite stores a single-use invite for a person and returns the code.
func (s *Store) CreateInvite(ctx context.Context, personID int64, expires time.Time) (string, error) {
	code, hash := NewSecret()
	_, err := s.Pool.Exec(ctx, `INSERT INTO invite (code_hash, person_id, expires_at) VALUES ($1, $2, $3)`, hash, personID, expires)
	return code, err
}

// InvitePerson returns who an unused, unexpired invite is for, without using it.
func (s *Store) InvitePerson(ctx context.Context, code string, now time.Time) (Person, error) {
	id, err := s.checkOneTime(ctx, `SELECT person_id, expires_at, used_at FROM invite WHERE code_hash = $1`, code, now)
	if err != nil {
		return Person{}, err
	}
	return s.GetPerson(ctx, id)
}

// RedeemInvite uses an invite. If telegramUserID is set, the Telegram account
// is linked to the person.
func (s *Store) RedeemInvite(ctx context.Context, code string, telegramUserID *int64, now time.Time) (Person, error) {
	var personID int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var expires time.Time
		var used *time.Time
		err := tx.QueryRow(ctx, `SELECT person_id, expires_at, used_at FROM invite WHERE code_hash = $1 FOR UPDATE`, HashSecret(code)).
			Scan(&personID, &expires, &used)
		if err := oneTimeErr(err, expires, used, now); err != nil {
			return err
		}
		if telegramUserID != nil {
			var other int64
			err := tx.QueryRow(ctx, `SELECT id FROM person WHERE telegram_user_id = $1`, *telegramUserID).Scan(&other)
			if err == nil && other != personID {
				return ErrTGInUse
			}
			if _, err := tx.Exec(ctx, `UPDATE person SET telegram_user_id = $2 WHERE id = $1`, personID, *telegramUserID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE invite SET used_at = $2 WHERE code_hash = $1`, HashSecret(code), now)
		return err
	})
	if err != nil {
		return Person{}, err
	}
	return s.GetPerson(ctx, personID)
}

// CreateLoginToken stores a single-use web login token.
func (s *Store) CreateLoginToken(ctx context.Context, personID int64, expires time.Time) (string, error) {
	tok, hash := NewSecret()
	_, err := s.Pool.Exec(ctx, `INSERT INTO login_token (token_hash, person_id, expires_at) VALUES ($1, $2, $3)`, hash, personID, expires)
	return tok, err
}

// LoginTokenPerson returns who a valid login token is for, without using it.
func (s *Store) LoginTokenPerson(ctx context.Context, token string, now time.Time) (Person, error) {
	id, err := s.checkOneTime(ctx, `SELECT person_id, expires_at, used_at FROM login_token WHERE token_hash = $1`, token, now)
	if err != nil {
		return Person{}, err
	}
	return s.GetPerson(ctx, id)
}

// RedeemLoginToken uses a login token.
func (s *Store) RedeemLoginToken(ctx context.Context, token string, now time.Time) (Person, error) {
	var personID int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var expires time.Time
		var used *time.Time
		err := tx.QueryRow(ctx, `SELECT person_id, expires_at, used_at FROM login_token WHERE token_hash = $1 FOR UPDATE`, HashSecret(token)).
			Scan(&personID, &expires, &used)
		if err := oneTimeErr(err, expires, used, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE login_token SET used_at = $2 WHERE token_hash = $1`, HashSecret(token), now)
		return err
	})
	if err != nil {
		return Person{}, err
	}
	return s.GetPerson(ctx, personID)
}

func (s *Store) checkOneTime(ctx context.Context, query, secret string, now time.Time) (int64, error) {
	var id int64
	var expires time.Time
	var used *time.Time
	err := s.Pool.QueryRow(ctx, query, HashSecret(secret)).Scan(&id, &expires, &used)
	return id, oneTimeErr(err, expires, used, now)
}

func oneTimeErr(err error, expires time.Time, used *time.Time, now time.Time) error {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case used != nil:
		return ErrUsed
	case !now.Before(expires):
		return ErrExpired
	}
	return nil
}

// CreateSession starts a web session and returns its token.
func (s *Store) CreateSession(ctx context.Context, personID int64, now time.Time, ttl time.Duration) (string, error) {
	tok, hash := NewSecret()
	_, err := s.Pool.Exec(ctx, `INSERT INTO session (token_hash, person_id, created_at, expires_at, last_seen_at) VALUES ($1, $2, $3, $4, $3)`,
		hash, personID, now, now.Add(ttl))
	return tok, err
}

// SessionPerson returns the person of a live session and records activity.
func (s *Store) SessionPerson(ctx context.Context, token string, now time.Time) (Person, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `UPDATE session SET last_seen_at = $2 WHERE token_hash = $1 AND expires_at > $2
		AND person_id IN (SELECT id FROM person WHERE NOT disabled) RETURNING person_id`, HashSecret(token), now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Person{}, ErrNotFound
	}
	if err != nil {
		return Person{}, err
	}
	return s.GetPerson(ctx, id)
}

// DeleteSession ends a session.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE token_hash = $1`, HashSecret(token))
	return err
}
