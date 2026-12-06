package integrations

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/google/uuid"
)

// UpsertProduct creates or updates the product linked to externalID. created is true on insert.
func (s *Service) UpsertProduct(ctx context.Context, userID, orgID, externalID string, in ShopProduct) (*IDCode, bool, error) {
	externalID = strings.TrimSpace(externalID)
	code := strings.TrimSpace(in.Code)
	name := strings.TrimSpace(in.Name)
	unitName := strings.TrimSpace(in.Unit)
	if externalID == "" || code == "" || name == "" || unitName == "" {
		return nil, false, invoicing.ErrProductInput
	}
	settings, err := s.inv.GetSettings(ctx, userID, orgID)
	if err != nil {
		return nil, false, err
	}
	unitID, err := s.ensureUnit(ctx, userID, orgID, unitName)
	if err != nil {
		return nil, false, err
	}
	var unit2ID *string
	var ratio float64
	if settings.UnitsCount == 2 && in.Unit2 != nil && strings.TrimSpace(*in.Unit2) != "" {
		id, err := s.ensureUnit(ctx, userID, orgID, *in.Unit2)
		if err != nil {
			return nil, false, err
		}
		unit2ID = &id
		if in.Unit2Ratio != nil {
			ratio = *in.Unit2Ratio
		}
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, false, apperr.InvalidInput
	}
	active := in.IsActive

	var out *IDCode
	var created bool
	err = s.withLock(ctx, lockKey(orgID, EntityProduct, externalID), func(ctx context.Context, q *sqlc.Queries) error {
		link, ok, err := s.findLink(ctx, q, oid, EntityProduct, externalID)
		if err != nil {
			return err
		}
		if ok {
			existing, err := s.productByID(ctx, userID, orgID, link.LocalID.String())
			if err != nil {
				return err
			}
			u2, r := unit2ID, ratio
			if settings.UnitsCount != 2 {
				u2, r = existing.Unit2ID, existing.Unit2Ratio
			}
			updated, err := s.inv.UpdateProduct(ctx, userID, existing.ID, goodsInput(code, name, unitID, u2, r, in.Group, active, existing))
			if err != nil {
				return err
			}
			out = &IDCode{ID: updated.ID, Code: updated.Code}
			return nil
		}
		row, err := s.inv.CreateProduct(ctx, userID, orgID, goodsInput(code, name, unitID, unit2ID, ratio, in.Group, active, nil))
		if err != nil {
			return err
		}
		if err := s.putLink(ctx, q, oid, EntityProduct, externalID, row.ID); err != nil {
			return err
		}
		created = true
		out = &IDCode{ID: row.ID, Code: row.Code}
		return nil
	})
	if errors.Is(err, errLinkRace) {
		return s.UpsertProduct(ctx, userID, orgID, externalID, in)
	}
	if err != nil {
		return nil, false, err
	}
	return out, created, nil
}

func goodsInput(code, name, unitID string, unit2 *string, ratio float64, group string, active bool, existing *invoicing.Product) invoicing.ProductInput {
	in := invoicing.ProductInput{
		Code: code, Name: name, UnitID: unitID, Unit2ID: unit2, Unit2Ratio: ratio,
		Group: strings.TrimSpace(group), IsActive: &active,
	}
	if existing != nil {
		in.AccountID = existing.AccountID
		in.TafziliID = existing.TafziliID
		in.Description = existing.Description
		svc := existing.IsService
		in.IsService = &svc
	}
	return in
}

// PutInvoice posts a paid shop order once. A second call with the same order id returns the original invoice.
func (s *Service) PutInvoice(ctx context.Context, userID, orgID, orderID string, in ShopInvoice) (*InvoiceRef, bool, error) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return nil, false, invoicing.ErrInvalidInput
	}
	if in.OrderID != 0 && strconv.FormatInt(in.OrderID, 10) != orderID {
		return nil, false, invoicing.ErrInvalidInput
	}
	if in.DiscountAmount < 0 {
		return nil, false, invoicing.ErrBadDiscount
	}
	for _, l := range in.Lines {
		if _, err := LineKind(l); err != nil {
			return nil, false, err
		}
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, false, apperr.InvalidInput
	}
	if ref, ok, err := s.existingInvoice(ctx, userID, oid, orderID); err != nil || ok {
		return ref, false, err
	}

	fyID, err := s.openYear(ctx, userID, orgID, in.InvoiceDate)
	if err != nil {
		return nil, false, err
	}
	partyID, err := s.ensureCustomer(ctx, userID, orgID, in.Customer)
	if err != nil {
		return nil, false, err
	}
	lines := make([]invoicing.LineInput, len(in.Lines))
	for i, l := range in.Lines {
		kind, _ := LineKind(l)
		var productID string
		if kind == EntityService {
			productID, err = s.ensureService(ctx, userID, orgID, strings.TrimSpace(l.ServiceCode), strings.TrimSpace(l.Name))
		} else {
			productID, err = s.linkedProduct(ctx, oid, strings.TrimSpace(l.ProductExternalID))
		}
		if err != nil {
			return nil, false, err
		}
		lines[i] = invoicing.LineInput{ProductID: productID, Quantity: l.Quantity, UnitPrice: l.UnitPrice}
	}
	sale := BuildSale(in, fyID, partyID, lines)

	var ref *InvoiceRef
	var created bool
	err = s.withLock(ctx, lockKey(orgID, EntityInvoice, orderID), func(ctx context.Context, q *sqlc.Queries) error {
		if existing, ok, err := s.existingInvoice(ctx, userID, oid, orderID); err != nil || ok {
			ref = existing
			return err
		}
		inv, err := s.inv.CreateInTx(ctx, q, userID, orgID, sale)
		if err != nil {
			return err
		}
		if inv.TotalAmount != in.TotalAmount {
			return errTotalMismatch(inv.TotalAmount, in.TotalAmount)
		}
		if err := s.putLink(ctx, q, oid, EntityInvoice, orderID, inv.ID); err != nil {
			return err
		}
		created = true
		ref = &InvoiceRef{ID: inv.ID, InvoiceNo: inv.InvoiceNo, TotalAmount: inv.TotalAmount}
		return nil
	})
	if errors.Is(err, errLinkRace) {
		got, ok, gerr := s.existingInvoice(ctx, userID, oid, orderID)
		if gerr != nil {
			return nil, false, gerr
		}
		if ok {
			return got, false, nil
		}
		return nil, false, err
	}
	if err != nil {
		return nil, false, err
	}
	return ref, created, nil
}

// DeleteInvoice removes the shop invoice and its journal entry. A missing link is INVOICE_NOT_FOUND.
func (s *Service) DeleteInvoice(ctx context.Context, userID, orgID, orderID string) error {
	orderID = strings.TrimSpace(orderID)
	oid, err := uuid.Parse(orgID)
	if err != nil || orderID == "" {
		return invoicing.ErrNotFound
	}
	link, ok, err := s.findLink(ctx, s.q, oid, EntityInvoice, orderID)
	if err != nil {
		return err
	}
	if !ok {
		return invoicing.ErrNotFound
	}
	if err := s.inv.Delete(ctx, userID, link.LocalID.String()); err != nil && !errors.Is(err, invoicing.ErrNotFound) {
		return err
	}
	if err := s.q.DeleteIntegrationLink(ctx, sqlc.DeleteIntegrationLinkParams{
		OrganizationID: oid, Source: SourceShop, Entity: EntityInvoice, ExternalID: orderID,
	}); err != nil {
		return fmt.Errorf("delete invoice link: %w", err)
	}
	return nil
}

func (s *Service) existingInvoice(ctx context.Context, userID string, oid uuid.UUID, orderID string) (*InvoiceRef, bool, error) {
	link, ok, err := s.findLink(ctx, s.q, oid, EntityInvoice, orderID)
	if err != nil || !ok {
		return nil, false, err
	}
	inv, err := s.inv.Get(ctx, userID, link.LocalID.String())
	if err != nil {
		return nil, false, err
	}
	return &InvoiceRef{ID: inv.ID, InvoiceNo: inv.InvoiceNo, TotalAmount: inv.TotalAmount}, true, nil
}

func (s *Service) openYear(ctx context.Context, userID, orgID, invoiceDate string) (string, error) {
	d, err := fiscal.ParseDate(strings.TrimSpace(invoiceDate))
	if err != nil {
		return "", invoicing.ErrInvalidInput
	}
	years, err := s.fy.List(ctx, userID, orgID)
	if err != nil {
		return "", err
	}
	for _, y := range years {
		if y.Status != fiscal.StatusOpen {
			continue
		}
		if d.Before(y.StartDate.Time) || d.After(y.EndDate.Time) {
			continue
		}
		return y.ID, nil
	}
	return "", ErrFiscalYearNotOpen
}

func (s *Service) ensureCustomer(ctx context.Context, userID, orgID string, c ShopCustomer) (string, error) {
	externalID := strings.TrimSpace(c.ExternalID)
	name := strings.TrimSpace(c.Name)
	if externalID == "" || name == "" {
		return "", invoicing.ErrInvalidParty
	}
	settings, err := s.inv.GetSettings(ctx, userID, orgID)
	if err != nil {
		return "", err
	}
	if settings.CustomerAccountID == nil || strings.TrimSpace(*settings.CustomerAccountID) == "" {
		return "", errSettings("معین مشتریان")
	}
	acc, err := s.acc.Get(ctx, userID, *settings.CustomerAccountID)
	if err != nil {
		return "", err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return "", apperr.InvalidInput
	}
	var id string
	err = s.withLock(ctx, lockKey(orgID, EntityCustomer, externalID), func(ctx context.Context, q *sqlc.Queries) error {
		link, ok, err := s.findLink(ctx, q, oid, EntityCustomer, externalID)
		if err != nil {
			return err
		}
		if ok {
			item, err := s.taf.Get(ctx, userID, link.LocalID.String())
			if err != nil {
				return err
			}
			if item.Name != name {
				n := name
				if _, err := s.taf.Update(ctx, userID, item.ID, tafzili.UpdateInput{Name: &n}); err != nil {
					return err
				}
			}
			id = item.ID
			return nil
		}
		var owner *string
		if acc.TafziliMode == accounts.TafziliNested {
			owner = settings.CustomerAccountID
		}
		var created *tafzili.Item
		var last error
		for attempt := 0; attempt < customerCodeAttempts; attempt++ {
			created, last = s.taf.Create(ctx, userID, orgID, tafzili.CreateInput{
				Code: CustomerCode(settings.CustomerCodePrefix, externalID, attempt), Name: name, AccountID: owner,
			})
			if last == nil {
				break
			}
			if !errors.Is(last, tafzili.ErrCodeTaken) && !errors.Is(last, tafzili.ErrNestedCodeTaken) {
				return last
			}
		}
		if last != nil {
			return last
		}
		if err := s.putLink(ctx, q, oid, EntityCustomer, externalID, created.ID); err != nil {
			return err
		}
		id = created.ID
		return nil
	})
	if errors.Is(err, errLinkRace) {
		return s.ensureCustomer(ctx, userID, orgID, c)
	}
	return id, err
}

func (s *Service) ensureService(ctx context.Context, userID, orgID, code, name string) (string, error) {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return "", apperr.InvalidInput
	}
	unitID, err := s.ensureUnit(ctx, userID, orgID, "عدد")
	if err != nil {
		return "", err
	}
	var id string
	err = s.withLock(ctx, lockKey(orgID, EntityService, code), func(ctx context.Context, q *sqlc.Queries) error {
		link, ok, err := s.findLink(ctx, q, oid, EntityService, code)
		if err != nil {
			return err
		}
		if ok {
			id = link.LocalID.String()
			return nil
		}
		active := true
		service := true
		row, err := s.inv.CreateProduct(ctx, userID, orgID, invoicing.ProductInput{
			Code: code, Name: name, UnitID: unitID, IsActive: &active, IsService: &service,
		})
		if err != nil {
			return err
		}
		if err := s.putLink(ctx, q, oid, EntityService, code, row.ID); err != nil {
			return err
		}
		id = row.ID
		return nil
	})
	if errors.Is(err, errLinkRace) {
		return s.ensureService(ctx, userID, orgID, code, name)
	}
	return id, err
}

func (s *Service) linkedProduct(ctx context.Context, oid uuid.UUID, externalID string) (string, error) {
	link, ok, err := s.findLink(ctx, s.q, oid, EntityProduct, externalID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errProductNotLinked(externalID)
	}
	return link.LocalID.String(), nil
}

func (s *Service) ensureUnit(ctx context.Context, userID, orgID, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invoicing.ErrUnitInput
	}
	find := func() (string, error) {
		units, err := s.inv.ListUnits(ctx, userID, orgID)
		if err != nil {
			return "", err
		}
		for _, u := range units {
			if u.Name == name {
				return u.ID, nil
			}
		}
		return "", nil
	}
	if id, err := find(); err != nil || id != "" {
		return id, err
	}
	u, err := s.inv.CreateUnit(ctx, userID, orgID, invoicing.UnitInput{Name: name})
	if errors.Is(err, invoicing.ErrUnitNameTaken) {
		return find()
	}
	if err != nil {
		return "", err
	}
	return u.ID, nil
}

func (s *Service) productByID(ctx context.Context, userID, orgID, id string) (*invoicing.Product, error) {
	rows, err := s.inv.ListProducts(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i], nil
		}
	}
	return nil, invoicing.ErrProductNotFound
}
