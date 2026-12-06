package invoicing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ProductInput struct {
	Code   string `json:"code" example:"1001"`
	Name   string `json:"name" example:"ساچمه نقره ۵ گرمی"`
	UnitID string `json:"unit_id"`
	// Unit2ID is an optional second unit; Unit2Ratio its default amount in one main unit.
	Unit2ID    *string `json:"unit2_id"`
	Unit2Ratio float64 `json:"unit2_ratio" example:"5"`
	// Group gathers products in the stock report (e.g. all pellets).
	Group string `json:"group" example:"ساچمه نقره"`
	// AccountID is the inventory معین; omit to use the default «معین کالاها» of the settings.
	AccountID *string `json:"account_id"`
	TafziliID *string `json:"tafzili_id"`
	// CreateTafzili makes a تفصیلی with the product's code and name (under the inventory معین
	// when it is nested, otherwise in the floating catalog) and links it.
	CreateTafzili bool   `json:"create_tafzili"`
	Description   string `json:"description"`
	IsActive      *bool  `json:"is_active"`
	// IsService, when set, marks a non-stock item. Omit on update to leave the flag unchanged.
	IsService *bool `json:"is_service"`
}

const (
	maxUnitLen  = 30
	maxGroupLen = 80
)

func (s *Service) ListProducts(ctx context.Context, userID, orgID string) ([]Product, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListProductsByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	used, err := s.q.ListUsedProductIDs(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list used products: %w", err)
	}
	names, err := s.unitNames(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	inUse := make(map[uuid.UUID]bool, len(used))
	for _, id := range used {
		inUse[id] = true
	}
	out := make([]Product, len(rows))
	for i, r := range rows {
		out[i] = mapProduct(r, inUse[r.ID], names)
	}
	return out, nil
}

func (s *Service) CreateProduct(ctx context.Context, userID, orgID string, in ProductInput) (*Product, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	return s.saveProduct(ctx, oid, nil, in)
}

func (s *Service) UpdateProduct(ctx context.Context, userID, id string, in ProductInput) (*Product, error) {
	row, err := s.getProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	return s.saveProduct(ctx, row.OrganizationID, &row, in)
}

func (s *Service) DeleteProduct(ctx context.Context, userID, id string) error {
	row, err := s.getProduct(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return err
	}
	if used, err := s.q.ProductHasLines(ctx, row.ID); err != nil {
		return fmt.Errorf("product lines: %w", err)
	} else if used {
		return ErrProductInUse
	}
	n, err := s.q.DeleteProduct(ctx, row.ID)
	if err != nil {
		if pgerr.IsForeignKeyViolation(err) {
			return ErrProductInUse
		}
		return fmt.Errorf("delete product: %w", err)
	}
	if n == 0 {
		return ErrProductNotFound
	}
	return nil
}

func (s *Service) saveProduct(ctx context.Context, oid uuid.UUID, existing *sqlc.Product, in ProductInput) (*Product, error) {
	code := strings.TrimSpace(in.Code)
	name := strings.TrimSpace(in.Name)
	group := strings.Join(strings.Fields(in.Group), " ")
	if code == "" || name == "" || strings.TrimSpace(in.UnitID) == "" || utf8.RuneCountInString(group) > maxGroupLen {
		return nil, ErrProductInput
	}
	names, err := s.unitNames(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	unitID, err := uuid.Parse(strings.TrimSpace(in.UnitID))
	if err != nil || names[unitID] == "" {
		return nil, ErrProductUnit
	}
	unit2 := pgtype.UUID{}
	var ratio int64
	if in.Unit2ID != nil && strings.TrimSpace(*in.Unit2ID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*in.Unit2ID))
		if err != nil || names[id] == "" || id == unitID {
			return nil, ErrProductUnit
		}
		unit2 = pgtype.UUID{Bytes: id, Valid: true}
		if in.Unit2Ratio != 0 {
			r, ok := QtyToMilli(in.Unit2Ratio)
			if !ok {
				return nil, ErrProductUnit
			}
			ratio = r
		}
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	} else if existing != nil {
		active = existing.IsActive
	}
	service := false
	if in.IsService != nil {
		service = *in.IsService
	} else if existing != nil {
		service = existing.IsService
	}

	account := pgtype.UUID{}
	if in.AccountID != nil && strings.TrimSpace(*in.AccountID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*in.AccountID))
		if err != nil {
			return nil, ErrBadAccount
		}
		account = pgtype.UUID{Bytes: id, Valid: true}
	}
	ledger, err := s.productLedger(ctx, oid, account)
	if err != nil {
		return nil, err
	}

	taf := pgtype.UUID{}
	if !in.CreateTafzili && in.TafziliID != nil && strings.TrimSpace(*in.TafziliID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*in.TafziliID))
		if err != nil {
			return nil, ErrProductTafzili
		}
		t, err := s.q.GetTafziliByID(ctx, id)
		if err != nil || t.OrganizationID != oid {
			return nil, ErrProductTafzili
		}
		if ledger == nil {
			return nil, ErrProductNoLedger
		}
		if !tafzili.AllowedOnLedger(pgUUIDString(t.AccountID), ledger.ID.String(), accounts.TafziliMode(ledger.TafziliMode)) {
			return nil, ErrProductTafzili
		}
		taf = pgtype.UUID{Bytes: t.ID, Valid: true}
	}
	if in.CreateTafzili && ledger == nil {
		return nil, ErrProductNoLedger
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)
	if in.CreateTafzili {
		owner := pgtype.UUID{}
		if accounts.TafziliMode(ledger.TafziliMode) == accounts.TafziliNested {
			owner = pgtype.UUID{Bytes: ledger.ID, Valid: true}
		}
		t, err := qtx.CreateTafzili(ctx, sqlc.CreateTafziliParams{OrganizationID: oid, Code: code, Name: name, AccountID: owner})
		if err != nil {
			if pgerr.IsUniqueViolation(err) {
				if owner.Valid {
					return nil, tafzili.ErrNestedCodeTaken
				}
				return nil, tafzili.ErrCodeTaken
			}
			return nil, fmt.Errorf("create tafzili: %w", err)
		}
		taf = pgtype.UUID{Bytes: t.ID, Valid: true}
	}

	var row sqlc.Product
	if existing == nil {
		row, err = qtx.CreateProduct(ctx, sqlc.CreateProductParams{
			OrganizationID: oid, Code: code, Name: name,
			UnitID: unitID, Unit2ID: unit2, Unit2RatioMilli: ratio, GroupName: group,
			AccountID: account, TafziliID: taf, Description: strings.TrimSpace(in.Description), IsActive: active, IsService: service,
		})
	} else {
		row, err = qtx.UpdateProduct(ctx, sqlc.UpdateProductParams{
			ID: existing.ID, Code: code, Name: name,
			UnitID: unitID, Unit2ID: unit2, Unit2RatioMilli: ratio, GroupName: group,
			AccountID: account, TafziliID: taf, Description: strings.TrimSpace(in.Description), IsActive: active, IsService: service,
		})
	}
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrProductCodeTaken
		}
		return nil, fmt.Errorf("save product: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	inUse := false
	if existing != nil {
		inUse, _ = s.q.ProductHasLines(ctx, row.ID)
	}
	out := mapProduct(row, inUse, names)
	return &out, nil
}

// productLedger returns the inventory معین a product posts to: its own, else the settings
// default; nil when neither is set.
func (s *Service) productLedger(ctx context.Context, oid uuid.UUID, own pgtype.UUID) (*sqlc.Account, error) {
	id := own
	if !id.Valid {
		st, err := s.loadSettings(ctx, s.q, oid)
		if err != nil {
			return nil, err
		}
		id = st.ProductAccountID
	}
	if !id.Valid {
		return nil, nil
	}
	accs, err := s.ledgers(ctx, oid, []uuid.UUID{id.Bytes})
	if err != nil {
		return nil, err
	}
	a, ok := accs[id.Bytes]
	if !ok {
		return nil, ErrBadAccount
	}
	return &a, nil
}

func (s *Service) getProduct(ctx context.Context, id string) (sqlc.Product, error) {
	pid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return sqlc.Product{}, ErrProductNotFound
	}
	row, err := s.q.GetProductByID(ctx, pid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Product{}, ErrProductNotFound
		}
		return sqlc.Product{}, fmt.Errorf("get product: %w", err)
	}
	return row, nil
}

func mapProduct(r sqlc.Product, inUse bool, units map[uuid.UUID]string) Product {
	return Product{
		ID:          r.ID.String(),
		Code:        r.Code,
		Name:        r.Name,
		UnitID:      r.UnitID.String(),
		Unit:        units[r.UnitID],
		Unit2ID:     pgUUIDString(r.Unit2ID),
		Unit2:       units[r.Unit2ID.Bytes],
		Unit2Ratio:  MilliToQty(r.Unit2RatioMilli),
		Group:       r.GroupName,
		AccountID:   pgUUIDString(r.AccountID),
		TafziliID:   pgUUIDString(r.TafziliID),
		Description: r.Description,
		IsActive:    r.IsActive,
		IsService:   r.IsService,
		InUse:       inUse,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}
