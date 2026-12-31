// Package report holds the economics of a month: the profit of the organisation and of each point, what
// discounts took off by name, costs by category, and what an hour of a point cost. Nothing of it is stored; it is
// calculated when it is read.
//
// See docs/operations/economics/point-economics.md.
package report

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// Category is a row of the table by category: a category with a cost in the month, the card fee when CardFee is
// set (#1315), or the write-off of equipment when Equipment is set. Points holds an
// amount for each point of the report, in its order; Shared is nil in a point reader's report.
type Category struct {
	ID        pgtype.UUID
	Name      string
	CardFee   bool
	Equipment bool
	Points    []decimal.Decimal
	Shared    *decimal.Decimal
	Total     decimal.Decimal
}

// readerReach is where the reader reads the report: the organisation's view with org.costs.view, or
// the points where point.costs.view is held; and whether payroll.view covers that reach.
type readerReach struct {
	org    bool
	points map[string]bool
	labour bool
}

func reachOf(s *access.Subject) (readerReach, error) {
	r := readerReach{points: map[string]bool{}}
	if _, err := s.Can(access.OrgCostsView, access.OrgResource{ID: s.OrgID}); err == nil {
		r.org = true
	} else if !errors.Is(err, access.ErrNotFound) {
		return r, err
	}
	orgPay := false
	if _, err := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID}); err == nil {
		orgPay = true
	} else if !errors.Is(err, access.ErrNotFound) {
		return r, err
	}
	if r.org {
		r.labour = orgPay
		return r, nil
	}
	all, points, _ := s.PointsWith(access.PointCostsView)
	if !all && len(points) == 0 {
		return r, access.ErrNotFound
	}
	if all {
		r.points = nil
	}
	for _, p := range points {
		r.points[payroll.IDOf(p)] = true
	}
	// Labour is in the report when payroll.view reaches every point the report shows: a reader of every
	// point needs it at every point, a reader of listed points at each of them.
	payAll, payPoints, _ := s.PointsWith(access.PointPayrollView)
	r.labour = orgPay || payAll
	if !r.labour && !all {
		held := map[string]bool{}
		for _, p := range payPoints {
			held[payroll.IDOf(p)] = true
		}
		r.labour = true
		for p := range r.points {
			r.labour = r.labour && held[p]
		}
	}
	return r, nil
}

// has reports whether the report shows the point; a nil set is every point.
func (r readerReach) has(point string) bool { return r.org || r.points == nil || r.points[point] }

// monthCosts are the costs that reach a month within the reader's reach: each point's by its id, the
// organisation's own, and both by category.
type monthCosts struct {
	own        map[string]decimal.Decimal
	shared     decimal.Decimal
	categories map[pgtype.UUID]*categoryCosts
	// vat is the VAT in them, unrounded, by the point's id and payroll.Shared (#1321).
	vat map[string]decimal.Decimal
}

type categoryCosts struct {
	id     pgtype.UUID
	name   string
	points map[string]decimal.Decimal
	shared decimal.Decimal
}

// readCosts reads the costs by point and category; costs.MonthCosts already keeps to the reader's reach.
func readCosts(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month) (monthCosts, error) {
	out := monthCosts{own: map[string]decimal.Decimal{}, categories: map[pgtype.UUID]*categoryCosts{},
		vat: map[string]decimal.Decimal{}}
	m, err := costs.MonthCosts(ctx, conn, s, year, month, costs.Filter{})
	if err != nil {
		return out, err
	}
	for _, c := range m.Costs {
		row := out.categories[c.CategoryID]
		if row == nil {
			row = &categoryCosts{id: c.CategoryID, name: c.CategoryName, points: map[string]decimal.Decimal{}}
			out.categories[c.CategoryID] = row
		}
		vat := economics.VATWithin(c.InMonth, c.VATRate)
		if !c.PointID.Valid {
			out.vat[payroll.Shared] = out.vat[payroll.Shared].Add(vat)
			out.shared = out.shared.Add(c.InMonth)
			row.shared = row.shared.Add(c.InMonth)
			continue
		}
		k := payroll.IDOf(c.PointID)
		out.own[k] = out.own[k].Add(c.InMonth)
		out.vat[k] = out.vat[k].Add(vat)
		row.points[k] = row.points[k].Add(c.InMonth)
	}
	return out, nil
}

// table is the table by category, by name, then the card fee unless it is nil, then the write-off of equipment: a
// column for each point shown, and shared costs in the organisation's view.
func (m monthCosts) table(shown []string, org bool, cardFees, writeOff map[string]decimal.Decimal,
	sharedWriteOff decimal.Decimal) []Category {
	rows := make([]*categoryCosts, 0, len(m.categories))
	for _, r := range m.categories {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(a, b int) bool {
		if x, y := strings.ToLower(rows[a].name), strings.ToLower(rows[b].name); x != y {
			return x < y
		}
		return payroll.IDOf(rows[a].id) < payroll.IDOf(rows[b].id)
	})
	column := func(byPoint map[string]decimal.Decimal, sharedPart decimal.Decimal) Category {
		c := Category{Points: make([]decimal.Decimal, len(shown)), Total: decimal.Zero}
		for i, id := range shown {
			c.Points[i] = byPoint[id]
			c.Total = c.Total.Add(byPoint[id])
		}
		if org {
			sp := sharedPart
			c.Shared = &sp
			c.Total = c.Total.Add(sp)
		}
		return c
	}
	out := make([]Category, 0, len(rows)+2)
	for _, r := range rows {
		c := column(r.points, r.shared)
		c.ID, c.Name = r.id, r.name
		out = append(out, c)
	}
	if cardFees != nil {
		fee := column(cardFees, decimal.Zero)
		fee.CardFee = true
		out = append(out, fee)
	}
	equip := column(writeOff, sharedWriteOff)
	equip.Equipment = true
	return append(out, equip)
}
