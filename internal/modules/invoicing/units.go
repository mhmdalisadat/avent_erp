package invoicing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type UnitInput struct {
	Name string `json:"name" example:"گرم"`
}

// defaultUnits are added to an organization the first time its units are listed.
var defaultUnits = []string{"عدد", "گرم", "کیلوگرم", "متر", "لیتر", "بسته", "کارتن"}

func (s *Service) ListUnits(ctx context.Context, userID, orgID string) ([]Unit, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListUnitsByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list units: %w", err)
	}
	if len(rows) == 0 {
		if err := s.q.SeedUnits(ctx, sqlc.SeedUnitsParams{OrganizationID: oid, Names: defaultUnits}); err != nil {
			return nil, fmt.Errorf("seed units: %w", err)
		}
		if rows, err = s.q.ListUnitsByOrg(ctx, oid); err != nil {
			return nil, fmt.Errorf("list units: %w", err)
		}
	}
	products, err := s.q.ListProductsByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	used := map[uuid.UUID]bool{}
	for _, p := range products {
		used[p.UnitID] = true
		if p.Unit2ID.Valid {
			used[p.Unit2ID.Bytes] = true
		}
	}
	out := make([]Unit, len(rows))
	for i, r := range rows {
		out[i] = Unit{ID: r.ID.String(), Name: r.Name, InUse: used[r.ID]}
	}
	return out, nil
}

func (s *Service) CreateUnit(ctx context.Context, userID, orgID string, in UnitInput) (*Unit, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	name, err := unitName(in.Name)
	if err != nil {
		return nil, err
	}
	row, err := s.q.CreateUnit(ctx, sqlc.CreateUnitParams{OrganizationID: oid, Name: name})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrUnitNameTaken
		}
		return nil, fmt.Errorf("create unit: %w", err)
	}
	return &Unit{ID: row.ID.String(), Name: row.Name}, nil
}

// RenameUnit renames a unit; products using it show the new name.
func (s *Service) RenameUnit(ctx context.Context, userID, id string, in UnitInput) (*Unit, error) {
	row, err := s.getUnit(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	name, err := unitName(in.Name)
	if err != nil {
		return nil, err
	}
	updated, err := s.q.RenameUnit(ctx, sqlc.RenameUnitParams{ID: row.ID, Name: name})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrUnitNameTaken
		}
		return nil, fmt.Errorf("rename unit: %w", err)
	}
	used, err := s.q.UnitInUse(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("unit in use: %w", err)
	}
	return &Unit{ID: updated.ID.String(), Name: updated.Name, InUse: used}, nil
}

func (s *Service) DeleteUnit(ctx context.Context, userID, id string) error {
	row, err := s.getUnit(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return err
	}
	if used, err := s.q.UnitInUse(ctx, row.ID); err != nil {
		return fmt.Errorf("unit in use: %w", err)
	} else if used {
		return ErrUnitInUse
	}
	n, err := s.q.DeleteUnit(ctx, row.ID)
	if err != nil {
		if pgerr.IsForeignKeyViolation(err) {
			return ErrUnitInUse
		}
		return fmt.Errorf("delete unit: %w", err)
	}
	if n == 0 {
		return ErrUnitNotFound
	}
	return nil
}

func unitName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || utf8.RuneCountInString(name) > maxUnitLen {
		return "", ErrUnitInput
	}
	return name, nil
}

func (s *Service) getUnit(ctx context.Context, id string) (sqlc.Unit, error) {
	uid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return sqlc.Unit{}, ErrUnitNotFound
	}
	row, err := s.q.GetUnitByID(ctx, uid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Unit{}, ErrUnitNotFound
		}
		return sqlc.Unit{}, fmt.Errorf("get unit: %w", err)
	}
	return row, nil
}
