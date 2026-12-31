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

// MonthWriteOff is what the organisation's equipment writes off in a month at each place, by point
// id — payroll.Shared for shared items. byCreation lists the organisation's points first created
// first. See docs/operations/economics/equipment.md#the-price-is-written-off-evenly and
// #an-item-moves-with-its-costs.
func MonthWriteOff(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, byCreation []string, year int,
	month time.Month) (map[string]decimal.Decimal, error) {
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
	out := map[string]decimal.Decimal{}
	for _, it := range items {
		l, err := listed(it.ID, it.Name, it.BoughtOn, it.Price, it.UsefulLifeMonths, it.OutOfUseOn, it.SalePrice,
			it.VatRate, it.SaleVatRate, it.PointID, it.PointName, time.Time{})
		if err != nil {
			return nil, err
		}
		item := Item{BoughtOn: l.BoughtOn, Price: l.Price, UsefulLifeMonths: l.UsefulLifeMonths,
			OutOfUseOn: l.OutOfUseOn, SalePrice: l.SalePrice}
		for _, sh := range WriteOff(item, places[it.ID], byCreation, year, month) {
			out[sh.PointID] = out[sh.PointID].Add(sh.Amount)
		}
	}
	return out, nil
}
