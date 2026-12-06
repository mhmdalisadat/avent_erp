package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CustomTypeInput struct {
	Name string `json:"name" example:"واریزی‌های نامشخص"`
	// BaseType "custom" (the default) makes an independent group beside the six standard ones;
	// a standard type makes a subtype of it.
	BaseType AccountType `json:"base_type,omitempty" example:"custom" enums:"custom,asset,liability,equity,revenue,expense,memorandum"`
	// Nature defaults to the base type's usual side when omitted.
	Nature Nature `json:"nature,omitempty" example:"credit" enums:"debit,credit,none"`
}

type CustomTypeUpdateInput struct {
	Name     *string      `json:"name,omitempty" example:"واریزی‌های نامشخص"`
	BaseType *AccountType `json:"base_type,omitempty" example:"custom" enums:"custom,asset,liability,equity,revenue,expense,memorandum"`
	Nature   *Nature      `json:"nature,omitempty" example:"credit" enums:"debit,credit,none"`
}

func (s *Service) CreateCustomType(ctx context.Context, userID, orgID string, in CustomTypeInput) (*CustomType, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrInvalidInput
	}
	if in.BaseType == "" {
		in.BaseType = TypeCustom
	}
	if !ValidType(in.BaseType) {
		return nil, ErrInvalidType
	}
	nature := in.Nature
	if nature == "" {
		nature = DefaultNature(in.BaseType)
	}
	if !ValidNature(nature) {
		return nil, ErrInvalidNature
	}
	row, err := s.q.CreateAccountCustomType(ctx, sqlc.CreateAccountCustomTypeParams{
		OrganizationID: oid,
		Name:           name,
		BaseType:       string(in.BaseType),
		Nature:         string(nature),
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrCustomTypeTaken
		}
		return nil, fmt.Errorf("create custom type: %w", err)
	}
	out := mapCustomType(row, 0)
	return &out, nil
}

func (s *Service) ListCustomTypes(ctx context.Context, userID, orgID string) ([]CustomType, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListAccountCustomTypesByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list custom types: %w", err)
	}
	out := make([]CustomType, len(rows))
	for i, r := range rows {
		out[i] = mapCustomType(sqlc.AccountCustomType{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			Name:           r.Name,
			BaseType:       r.BaseType,
			Nature:         r.Nature,
			CreatedAt:      r.CreatedAt,
			UpdatedAt:      r.UpdatedAt,
		}, r.UsageCount)
	}
	return out, nil
}

func (s *Service) UpdateCustomType(ctx context.Context, userID, id string, in CustomTypeUpdateInput) (*CustomType, error) {
	row, err := s.getCustomTypeRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	if in.Name == nil && in.BaseType == nil && in.Nature == nil {
		return nil, ErrInvalidInput
	}
	name := row.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, ErrInvalidInput
		}
	}
	nature := Nature(row.Nature)
	if in.Nature != nil {
		if !ValidNature(*in.Nature) {
			return nil, ErrInvalidNature
		}
		nature = *in.Nature
	}
	base := AccountType(row.BaseType)
	if in.BaseType != nil && *in.BaseType != base {
		if !ValidType(*in.BaseType) {
			return nil, ErrInvalidType
		}
		used, err := s.q.CountAccountsByCustomType(ctx, uuidToPg(row.ID))
		if err != nil {
			return nil, fmt.Errorf("count custom type usage: %w", err)
		}
		if used > 0 {
			return nil, ErrCustomTypeInUse
		}
		base = *in.BaseType
	}
	updated, err := s.q.UpdateAccountCustomType(ctx, sqlc.UpdateAccountCustomTypeParams{
		ID:       row.ID,
		Name:     name,
		BaseType: string(base),
		Nature:   string(nature),
	})
	if err != nil {
		switch {
		case pgerr.IsUniqueViolation(err):
			return nil, ErrCustomTypeTaken
		case pgerr.IsForeignKeyViolation(err):
			return nil, ErrCustomTypeInUse
		}
		return nil, fmt.Errorf("update custom type: %w", err)
	}
	used, err := s.q.CountAccountsByCustomType(ctx, uuidToPg(row.ID))
	if err != nil {
		return nil, fmt.Errorf("count custom type usage: %w", err)
	}
	out := mapCustomType(updated, used)
	return &out, nil
}

// DeleteCustomType removes a custom type that no account uses.
func (s *Service) DeleteCustomType(ctx context.Context, userID, id string) error {
	row, err := s.getCustomTypeRow(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return err
	}
	used, err := s.q.CountAccountsByCustomType(ctx, uuidToPg(row.ID))
	if err != nil {
		return fmt.Errorf("count custom type usage: %w", err)
	}
	if used > 0 {
		return ErrCustomTypeInUse
	}
	n, err := s.q.DeleteAccountCustomType(ctx, row.ID)
	if err != nil {
		if pgerr.IsForeignKeyViolation(err) {
			return ErrCustomTypeInUse
		}
		return fmt.Errorf("delete custom type: %w", err)
	}
	if n == 0 {
		return ErrCustomTypeNotFound
	}
	return nil
}

func (s *Service) getCustomTypeRow(ctx context.Context, id string) (sqlc.AccountCustomType, error) {
	uid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return sqlc.AccountCustomType{}, ErrCustomTypeNotFound
	}
	row, err := s.q.GetAccountCustomTypeByID(ctx, uid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.AccountCustomType{}, ErrCustomTypeNotFound
		}
		return sqlc.AccountCustomType{}, fmt.Errorf("get custom type: %w", err)
	}
	return row, nil
}

// customTypeInOrg loads a custom type and hides ones that belong to another organization.
func (s *Service) customTypeInOrg(ctx context.Context, id string, orgID uuid.UUID) (sqlc.AccountCustomType, error) {
	row, err := s.getCustomTypeRow(ctx, id)
	if err != nil {
		return sqlc.AccountCustomType{}, err
	}
	if row.OrganizationID != orgID {
		return sqlc.AccountCustomType{}, ErrCustomTypeNotFound
	}
	return row, nil
}

func mapCustomType(row sqlc.AccountCustomType, usage int64) CustomType {
	return CustomType{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		Name:           row.Name,
		BaseType:       AccountType(row.BaseType),
		Nature:         Nature(row.Nature),
		UsageCount:     usage,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}
