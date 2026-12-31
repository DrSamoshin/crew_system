package equipment

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// placed is an item with every place it stood at.
type placed struct {
	item   Item
	places []Place
}

// everyItem reads the organisation's equipment with its places, as a month is counted from it.
func everyItem(ctx context.Context, conn db.DBTX, orgID pgtype.UUID) ([]placed, error) {
	q := db.New(conn)
	items, err := q.EquipmentList(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("equipment: read the list: %w", err)
	}
	rows, err := q.OrgItemPlaces(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("equipment: read the places: %w", err)
	}
	places := map[pgtype.UUID][]Place{}
	for _, r := range rows {
		point := payroll.Shared
		if r.PointID.Valid {
			point = payroll.IDOf(r.PointID)
		}
		places[r.EquipmentID] = append(places[r.EquipmentID], Place{PointID: point,
			StartsOn: day(r.StartsOn.Time), EndsOn: date(r.EndsOn)})
	}
	out := make([]placed, 0, len(items))
	for _, it := range items {
		l, err := listed(it.ID, it.Name, it.BoughtOn, it.Price, it.UsefulLifeMonths, it.OutOfUseOn, it.SalePrice,
			it.VatRate, it.SaleVatRate, it.PointID, it.PointName, time.Time{})
		if err != nil {
			return nil, err
		}
		out = append(out, placed{places: places[it.ID], item: Item{BoughtOn: l.BoughtOn, Price: l.Price,
			UsefulLifeMonths: l.UsefulLifeMonths, OutOfUseOn: l.OutOfUseOn, SalePrice: l.SalePrice, VATRate: l.VATRate,
			SaleVATRate: l.SaleVATRate}})
	}
	return out, nil
}

// MonthWriteOff is what the organisation's equipment writes off in a month at each place, by point
// id — payroll.Shared for shared items. byCreation lists the organisation's points first created
// first. See docs/operations/economics/equipment.md#the-price-is-written-off-evenly and
// #an-item-moves-with-its-costs.
func MonthWriteOff(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, byCreation []string, year int,
	month time.Month) (map[string]decimal.Decimal, error) {
	items, err := everyItem(ctx, conn, orgID)
	if err != nil {
		return nil, err
	}
	out := map[string]decimal.Decimal{}
	for _, it := range items {
		addShares(out, WriteOff(it.item, it.places, byCreation, year, month))
	}
	return out, nil
}

// MonthVAT is the VAT in what the organisation's equipment writes off in a month, and in the prices of what was sold in
// it, at each place as MonthWriteOff has them, not rounded (#1321).
func MonthVAT(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, byCreation []string, year int,
	month time.Month) (writtenOff, sold map[string]decimal.Decimal, err error) {
	items, err := everyItem(ctx, conn, orgID)
	if err != nil {
		return nil, nil, err
	}
	writtenOff, sold = map[string]decimal.Decimal{}, map[string]decimal.Decimal{}
	for _, it := range items {
		w, s := VAT(it.item, it.places, byCreation, year, month)
		addShares(writtenOff, w)
		addShares(sold, s)
	}
	return writtenOff, sold, nil
}

func addShares(to map[string]decimal.Decimal, shares []Share) {
	for _, sh := range shares {
		to[sh.PointID] = to[sh.PointID].Add(sh.Amount)
	}
}
