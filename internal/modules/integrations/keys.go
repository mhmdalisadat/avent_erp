package integrations

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const customerCodeAttempts = 20

var errLinkRace = errors.New("integration link race")

type Service struct {
	q    *sqlc.Queries
	pool *pgxpool.Pool
	org  *organization.Service
	fy   *fiscal.Service
	acc  *accounts.Service
	taf  *tafzili.Service
	inv  *invoicing.Service
}

func NewService(
	q *sqlc.Queries,
	pool *pgxpool.Pool,
	org *organization.Service,
	fy *fiscal.Service,
	acc *accounts.Service,
	taf *tafzili.Service,
	inv *invoicing.Service,
) *Service {
	return &Service{q: q, pool: pool, org: org, fy: fy, acc: acc, taf: taf, inv: inv}
}

func (s *Service) mapOrgErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, organization.ErrForbidden) {
		return apperr.Forbidden
	}
	return err
}

func (s *Service) withLock(ctx context.Context, key string, fn func(context.Context, *sqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)
	if err := qtx.LockIntegration(ctx, key); err != nil {
		return fmt.Errorf("lock integration: %w", err)
	}
	if err := fn(ctx, qtx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (s *Service) findLink(ctx context.Context, q *sqlc.Queries, orgID uuid.UUID, entity, externalID string) (sqlc.IntegrationLink, bool, error) {
	row, err := q.GetIntegrationLink(ctx, sqlc.GetIntegrationLinkParams{
		OrganizationID: orgID, Source: SourceShop, Entity: entity, ExternalID: externalID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.IntegrationLink{}, false, nil
	}
	if err != nil {
		return sqlc.IntegrationLink{}, false, fmt.Errorf("get link: %w", err)
	}
	return row, true, nil
}

func (s *Service) putLink(ctx context.Context, q *sqlc.Queries, orgID uuid.UUID, entity, externalID, localID string) error {
	lid, err := uuid.Parse(localID)
	if err != nil {
		return invoicing.ErrInvalidInput
	}
	_, err = q.InsertIntegrationLink(ctx, sqlc.InsertIntegrationLinkParams{
		OrganizationID: orgID, Source: SourceShop, Entity: entity, ExternalID: externalID, LocalID: lid,
	})
	if pgerr.IsUniqueViolation(err) {
		return errLinkRace
	}
	if err != nil {
		return fmt.Errorf("insert link: %w", err)
	}
	return nil
}

/* ——— API keys ——— */

type CreateKeyInput struct {
	Name   string `json:"name" example:"فروشگاه"`
	Source string `json:"source" example:"shop" enums:"shop"`
}

type APIKey struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	KeyPrefix  string  `json:"key_prefix"`
	LastUsedAt *string `json:"last_used_at,omitempty"`
	RevokedAt  *string `json:"revoked_at,omitempty"`
	CreatedAt  string  `json:"created_at"`
}

type APIKeyCreated struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Source    string `json:"source"`
	Key       string `json:"key"`
	KeyPrefix string `json:"key_prefix"`
	CreatedAt string `json:"created_at"`
}

func (s *Service) CreateKey(ctx context.Context, userID, orgID string, in CreateKeyInput) (*APIKeyCreated, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.TrimSpace(in.Source) != SourceShop {
		return nil, apperr.New(apperr.CodeInvalidInput, 400,
			"name is required and source must be shop",
			"نام کلید الزامی است و منبع باید shop باشد")
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, apperr.InvalidInput
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, apperr.InvalidInput
	}
	full, prefix, hash, err := newAPIKey()
	if err != nil {
		return nil, fmt.Errorf("api key: %w", err)
	}
	row, err := s.q.InsertIntegrationKey(ctx, sqlc.InsertIntegrationKeyParams{
		OrganizationID: oid, Source: SourceShop, Name: name, KeyPrefix: prefix, KeyHash: hash, CreatedByUserID: uid,
	})
	if err != nil {
		return nil, fmt.Errorf("insert api key: %w", err)
	}
	return &APIKeyCreated{
		ID: row.ID.String(), Name: row.Name, Source: row.Source, Key: full, KeyPrefix: row.KeyPrefix,
		CreatedAt: row.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

func (s *Service) ListKeys(ctx context.Context, userID, orgID string) ([]APIKey, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, apperr.InvalidInput
	}
	rows, err := s.q.ListIntegrationKeysByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	out := make([]APIKey, len(rows))
	for i, r := range rows {
		out[i] = mapKey(r)
	}
	return out, nil
}

func (s *Service) RevokeKey(ctx context.Context, userID, id string) (*APIKey, error) {
	kid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return nil, apperr.NotFound
	}
	row, err := s.q.GetIntegrationKeyByID(ctx, kid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound
		}
		return nil, fmt.Errorf("get api key: %w", err)
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	updated, err := s.q.RevokeIntegrationKey(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("revoke api key: %w", err)
	}
	out := mapKey(updated)
	return &out, nil
}

func mapKey(r sqlc.IntegrationKey) APIKey {
	k := APIKey{
		ID: r.ID.String(), Name: r.Name, Source: r.Source, KeyPrefix: r.KeyPrefix,
		CreatedAt: r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	k.LastUsedAt = formatTS(r.LastUsedAt)
	k.RevokedAt = formatTS(r.RevokedAt)
	return k
}

func formatTS(t pgtype.Timestamptz) *string {
	if !t.Valid {
		return nil
	}
	s := t.Time.Format("2006-01-02T15:04:05Z07:00")
	return &s
}

// Authenticate resolves an active shop key. The plaintext is never stored.
func (s *Service) Authenticate(ctx context.Context, raw string) (orgID, userID string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", apperr.New(apperr.CodeUnauthorized, 401, "invalid api key", "کلید API نامعتبر است")
	}
	row, err := s.q.GetActiveShopKeyByHash(ctx, hashKey(raw))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", apperr.New(apperr.CodeUnauthorized, 401, "invalid api key", "کلید API نامعتبر است")
		}
		return "", "", fmt.Errorf("lookup api key: %w", err)
	}
	_ = s.q.TouchIntegrationKey(ctx, row.ID)
	return row.OrganizationID.String(), row.CreatedByUserID.String(), nil
}
