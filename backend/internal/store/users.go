package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound indica registro ausente.
var ErrNotFound = errors.New("nao encontrado")

// ErrDirectorExists indica que já existe um DIRECTOR ativo (bootstrap bloqueado).
var ErrDirectorExists = errors.New("diretoria ja existe")

// UserRole são os papéis do sistema (RBAC).
type UserRole string

const (
	RoleDirector UserRole = "DIRECTOR"
	RoleTeacher  UserRole = "TEACHER"
	RoleStudent  UserRole = "STUDENT"
)

// User é a conta Web2 híbrida, com vínculo opcional de carteira Web3.
type User struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Email             string    `json:"email"`
	PasswordHash      string    `json:"-"`
	Role              UserRole  `json:"role"`
	WalletAddress     string    `json:"wallet_address"`
	IdentityContract  string    `json:"identity_contract"`
	IsVerifiedOnchain bool      `json:"is_verified_onchain"`
	IsActive          bool      `json:"is_active"`
	CreatedAt         time.Time `json:"created_at"`
}

// Nonce gera e persiste um nonce de desafio para vincular carteira (EIP-191).
func (s *Store) Nonce(ctx context.Context, address string) (string, error) {
	nonce := fmt.Sprintf("EducaChain link %d", time.Now().UnixNano())
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO auth_nonces (address, nonce, expires_at)
		VALUES ($1, $2, now() + interval '10 minutes')
		ON CONFLICT (address) DO UPDATE SET nonce = EXCLUDED.nonce, expires_at = EXCLUDED.expires_at`,
		address, nonce)
	return nonce, err
}

// ConsumeNonce valida e remove o nonce de desafio.
func (s *Store) ConsumeNonce(ctx context.Context, address, nonce string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM auth_nonces
		WHERE address = $1 AND nonce = $2 AND expires_at > now()`, address, nonce)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// CreateUser cria uma conta híbrida. Email deve ser único.
func (s *Store) CreateUser(ctx context.Context, name, email, passwordHash string, role UserRole) (*User, error) {
	var u User
	var wallet, identity sql.NullString
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO users (name, email, password_hash, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, email, password_hash, role, wallet_address, identity_contract, is_verified_onchain, is_active, created_at`,
		name, email, passwordHash, role).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role,
		&wallet, &identity, &u.IsVerifiedOnchain, &u.IsActive, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.WalletAddress = wallet.String
	u.IdentityContract = identity.String
	return &u, nil
}

// GetUserByEmail busca usuário pelo email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	return s.scanUser(ctx, `SELECT id, name, email, password_hash, role, wallet_address, identity_contract, is_verified_onchain, is_active, created_at
		FROM users WHERE email = $1`, email)
}

// GetUserByID busca usuário pelo id.
func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	return s.scanUser(ctx, `SELECT id, name, email, password_hash, role, wallet_address, identity_contract, is_verified_onchain, is_active, created_at
		FROM users WHERE id = $1`, id)
}

// HasDirector informa se o bootstrap público deve continuar aberto.
func (s *Store) HasDirector(ctx context.Context) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE role = 'DIRECTOR' AND is_active)`).Scan(&exists)
	return exists, err
}

// BootstrapDirector cria o primeiro DIRECTOR de forma atômica (advisory lock),
// impedindo que dois registros concorrentes criem duas Diretorias.
func (s *Store) BootstrapDirector(ctx context.Context, name, email, passwordHash string) (*User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(202)`); err != nil {
		return nil, err
	}
	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE role = 'DIRECTOR' AND is_active`).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrDirectorExists
	}

	var u User
	var wallet, identity sql.NullString
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (name, email, password_hash, role)
		VALUES ($1, $2, $3, 'DIRECTOR')
		RETURNING id, name, email, password_hash, role, wallet_address, identity_contract, is_verified_onchain, is_active, created_at`,
		name, email, passwordHash).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role,
		&wallet, &identity, &u.IsVerifiedOnchain, &u.IsActive, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.WalletAddress = wallet.String
	u.IdentityContract = identity.String
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &u, nil
}

// ListUsers devolve todos os usuários ativos (para a Diretoria).
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, email, password_hash, role, wallet_address, identity_contract, is_verified_onchain, is_active, created_at
		FROM users WHERE is_active ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var wallet, identity sql.NullString
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role,
			&wallet, &identity, &u.IsVerifiedOnchain, &u.IsActive, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.WalletAddress = wallet.String
		u.IdentityContract = identity.String
		out = append(out, u)
	}
	return out, rows.Err()
}

// ListStudents devolve os alunos ativos (para professor selecionar destinatário).
func (s *Store) ListStudents(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, email, password_hash, role, wallet_address, identity_contract, is_verified_onchain, is_active, created_at
		FROM users WHERE role = $1 AND is_active ORDER BY name`, RoleStudent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var wallet, identity sql.NullString
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role,
			&wallet, &identity, &u.IsVerifiedOnchain, &u.IsActive, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.WalletAddress = wallet.String
		u.IdentityContract = identity.String
		out = append(out, u)
	}
	return out, rows.Err()
}

// LinkWallet vincula uma carteira verificada à conta (identidade on-chain).
func (s *Store) LinkWallet(ctx context.Context, userID, walletAddress string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET wallet_address = $1 WHERE id = $2`, walletAddress, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetIdentityContract registra o ONCHAINID (ERC-3643) vinculado à conta.
func (s *Store) SetIdentityContract(ctx context.Context, userID, identityContract string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET identity_contract = $1 WHERE id = $2`, identityContract, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetVerifiedOnchain marca se a carteira do usuário está aprovada no
// IdentityRegistry (ERC-3643) pela Diretoria.
func (s *Store) SetVerifiedOnchain(ctx context.Context, userID string, verified bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET is_verified_onchain = $1 WHERE id = $2`, verified, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddAudit insere um registro de auditoria.
func (s *Store) AddAudit(ctx context.Context, actor, action string, moduleID *int64, txHash string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit (actor, action, module_id, tx_hash)
		VALUES ($1, $2, $3, $4)`, actor, action, moduleID, txHash)
	return err
}

// AuditEntry espelha um registro de auditoria.
type AuditEntry struct {
	ID        int64  `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	ModuleID  *int64 `json:"module_id"`
	TxHash    string `json:"tx_hash"`
	CreatedAt string `json:"created_at"`
}

// ListAudit devolve a auditoria persistida, mais recente primeiro.
func (s *Store) ListAudit(ctx context.Context) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, actor, action, module_id, tx_hash, created_at
		FROM audit ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.ModuleID, &a.TxHash, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) scanUser(ctx context.Context, query string, args ...interface{}) (*User, error) {
	var u User
	var wallet, identity sql.NullString
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role,
		&wallet, &identity, &u.IsVerifiedOnchain, &u.IsActive, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.WalletAddress = wallet.String
	u.IdentityContract = identity.String
	return &u, nil
}
