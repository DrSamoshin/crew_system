package server

import (
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
	"github.com/DrSamoshin/crew_system/backend/internal/report"
)

// WithMonthReport turns on the month_report feature: the month report, which answers 404 without it.
// It is given only while the flag is on, and needs the costs endpoints (WithCosts). See
// docs/operations/economics/costs.md#what-a-month-costs.
func (s *Server) WithMonthReport() *Server {
	s.monthReport = true
	return s
}

// GetMonthReport answers what each point and the organisation cost in a month.
func (s *Server) GetMonthReport(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMonthReportParams) {
	if !s.monthReport {
		notFound(w, r)
		return
	}
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	year, month, err := payroll.ParseMonth(params.Month)
	if err != nil {
		failed(w, r, err)
		return
	}
	m, err := report.Read(r.Context(), s.orgs.Pool, subject, year, month)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.MonthReport{Month: params.Month, WithLabour: m.WithLabour,
		Points: make([]api.MonthReportPoint, 0, len(m.Points)),
		Totals: api.MonthReportTotals{Total: m.Totals.Total.StringFixed(2), Own: m.Totals.Own.StringFixed(2),
			Shared: m.Totals.Shared.StringFixed(2), Undistributed: m.Totals.Undistributed.StringFixed(2)}}
	for _, p := range m.Points {
		line := api.MonthReportPoint{PointId: p.ID.Bytes, PointName: p.Name, Costs: p.Costs.StringFixed(2),
			WriteOff: p.WriteOff.StringFixed(2), Before: p.Before.StringFixed(2), WorkingDays: p.WorkingDays,
			Share: p.Share.StringFixed(2), After: p.After.StringFixed(2)}
		if p.Labour != nil {
			l := p.Labour.StringFixed(2)
			line.Labour = &l
		}
		out.Points = append(out.Points, line)
	}
	writeJSON(w, http.StatusOK, out)
}
