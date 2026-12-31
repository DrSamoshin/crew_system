package server

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// WithPayroll turns the payroll endpoints on; without them they answer 404. It is given only while
// the payroll flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithPayroll() *Server {
	s.payroll = true
	return s
}

// WithPayrollParts turns on the payroll_parts feature in the payroll endpoints: the organisation's
// payroll shows the shared costs of a month in which no point has a working day as a line of their
// own. It is given only while the payroll_parts flag is on.
func (s *Server) WithPayrollParts() *Server {
	s.payrollParts = true
	return s
}

// payrollSubject returns the subject for the payroll endpoints and the month asked for: 404 while
// the feature is off, 400 for a month that is not YYYY-MM.
func (s *Server) payrollSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	month string) (*access.Subject, int, time.Month) {
	if !s.payroll {
		notFound(w, r)
		return nil, 0, 0
	}
	subject := s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
	if subject == nil {
		return nil, 0, 0
	}
	year, m, err := payroll.ParseMonth(month)
	if err != nil {
		failed(w, r, err)
		return nil, 0, 0
	}
	return subject, year, m
}

func fixed(d decimal.Decimal) api.Money { return d.StringFixed(2) }

func fixedOf(d *decimal.Decimal) *api.Money {
	if d == nil {
		return nil
	}
	v := fixed(*d)
	return &v
}

func uuidOf(s string) (openapi_types.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return openapi_types.UUID{}, fmt.Errorf("payroll: %q is not an id: %w", s, err)
	}
	return u.Bytes, nil
}

func monthText(year int, month time.Month) string { return fmt.Sprintf("%04d-%02d", year, month) }

// GetOrgPayroll reads the month's payroll as the user may see it.
func (s *Server) GetOrgPayroll(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetOrgPayrollParams) {
	subject, year, month := s.payrollSubject(w, r, orgID, params.Month)
	if subject == nil {
		return
	}
	out, err := s.readOrgPayroll(r.Context(), subject, year, month)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// WithMonthEconomics turns on the month_economics feature: what is common in a month is divided by the
// hours each point was open in place of its working days, in the payroll (with WithPayroll), the month
// report and the hour of a point behind the production price; the profit of the organisation and of each point
// is answered (with WithMonthReport), to Claude in place of the month report; and goods from own points keep what
// they really cost (#1313).
func (s *Server) WithMonthEconomics() *Server {
	s.monthEconomics = true
	return s
}

// payrollOptions are the features the payroll is read with.
func (s *Server) payrollOptions() []payroll.Option {
	if s.monthEconomics {
		return []payroll.Option{payroll.WithOpeningHours()}
	}
	return nil
}

// readOrgPayroll is what getOrgPayroll answers; Claude's get_payroll answers the same.
func (s *Server) readOrgPayroll(ctx context.Context, subject *access.Subject, year int,
	month time.Month) (api.OrgPayroll, error) {
	rep, err := payroll.OrgMonth(ctx, s.orgs.Pool, subject, year, month, s.payTaxes, s.payrollOptions()...)
	if err != nil {
		return api.OrgPayroll{}, err
	}
	out := api.OrgPayroll{Month: monthText(year, month), Points: []api.PayrollPoint{},
		Employees: []api.PayrollEmployee{}}
	for _, p := range rep.Points {
		pid, err := uuidOf(p.ID)
		if err != nil {
			return api.OrgPayroll{}, err
		}
		out.Points = append(out.Points, api.PayrollPoint{PointId: pid, Name: p.Name, Shifts: fixed(p.Shifts),
			Salaries: fixed(p.Salaries), Absences: fixed(p.Absences), Labour: fixed(p.Labour),
			WorkingDays: p.WorkingDays, OpeningHours: fixedOf(p.OpeningHours), Share: fixedOf(p.Share),
			AfterDistribution: fixedOf(p.After), Taxes: fixedOf(p.Taxes)})
	}
	for _, e := range rep.Employees {
		eid, err := uuidOf(e.ID)
		if err != nil {
			return api.OrgPayroll{}, err
		}
		pe := api.PayrollEmployee{EmployeeId: eid, Name: e.Name,
			Salaries: fixed(e.Salaries), Shifts: fixed(e.Shifts), Absences: fixed(e.Absences), Total: fixed(e.Total)}
		if rep.TaxNames != nil {
			taxes := make([]api.NamedTax, 0, len(rep.TaxNames))
			for i, n := range rep.TaxNames {
				amount := decimal.Zero
				if i < len(e.Taxes) {
					amount = e.Taxes[i]
				}
				taxes = append(taxes, api.NamedTax{Name: n, Amount: fixed(amount)})
			}
			pe.Taxes, pe.TotalWithTaxes = &taxes, fixedOf(&e.TotalWithTaxes)
		}
		out.Employees = append(out.Employees, pe)
	}
	if rep.Totals != nil {
		out.Totals = &api.PayrollTotals{Payroll: fixed(rep.Totals.Payroll), Labour: fixed(rep.Totals.Labour),
			Shared: fixed(rep.Totals.Shared)}
		if s.payrollParts {
			out.Totals.Undistributed = fixedOf(&rep.Totals.Undistributed)
		}
		if rep.TaxNames != nil {
			out.Totals.Taxes = fixedOf(&rep.Totals.Taxes)
			out.Totals.TotalWithTaxes = fixedOf(&rep.Totals.TotalWithTaxes)
		}
		warnings := []api.PayrollWarning{}
		for _, x := range rep.Warnings {
			eid, err := uuidOf(x.EmployeeID)
			if err != nil {
				return api.OrgPayroll{}, err
			}
			aid, err := uuidOf(x.Absence.ID)
			if err != nil {
				return api.OrgPayroll{}, err
			}
			warnings = append(warnings, api.PayrollWarning{Kind: api.PayrollWarningKind(x.Kind), EmployeeId: eid,
				Name: x.EmployeeName, AbsenceId: aid, StartsOn: openapi_types.Date{Time: x.Absence.StartsOn},
				EndsOn: openapi_types.Date{Time: x.Absence.EndsOn}, Amount: fixedOf(x.Absence.Amount),
				CalculatedAmount: fixedOf(x.Absence.Calculated)})
		}
		out.Warnings = &warnings
	}
	return out, nil
}

// GetEmployeePayroll reads an employee's calculation for the month.
func (s *Server) GetEmployeePayroll(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, params api.GetEmployeePayrollParams) {
	s.calculation(w, r, orgID, pgtype.UUID{Bytes: employeeID, Valid: true}, false, params.Month)
}

// GetMyPayroll reads the user's own calculation for the month: My pay.
func (s *Server) GetMyPayroll(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMyPayrollParams) {
	s.calculation(w, r, orgID, pgtype.UUID{}, true, params.Month)
}

func (s *Server) calculation(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID pgtype.UUID,
	mine bool, monthParam string) {
	subject, year, month := s.payrollSubject(w, r, orgID, monthParam)
	if subject == nil {
		return
	}
	out, err := s.readCalculation(r.Context(), subject, employeeID, mine, year, month)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readCalculation is what getEmployeePayroll and getMyPayroll answer; Claude's get_employee_payroll and
// get_my_payroll answer the same.
func (s *Server) readCalculation(ctx context.Context, subject *access.Subject, employeeID pgtype.UUID, mine bool,
	year int, month time.Month) (api.EmployeePayroll, error) {
	c, names, err := payroll.EmployeeCalculation(ctx, s.orgs.Pool, subject, employeeID, mine, year, month,
		s.payTaxes, s.payrollOptions()...)
	if err != nil {
		return api.EmployeePayroll{}, err
	}
	return calculationOut(c, names, year, month)
}

func charges(cs []payroll.Charge, names payroll.Names) ([]api.PayCharge, error) {
	out := make([]api.PayCharge, 0, len(cs))
	for _, c := range cs {
		x := api.PayCharge{Amount: fixed(c.Amount)}
		if c.PointID != payroll.Shared {
			pid, err := uuidOf(c.PointID)
			if err != nil {
				return nil, err
			}
			name := names.Points[c.PointID]
			x.PointId, x.PointName = &pid, &name
		}
		if c.Shifts > 0 {
			n := c.Shifts
			x.Shifts = &n
		}
		if c.OpeningMinutes > 0 {
			h := payroll.OpeningHours(c.OpeningMinutes)
			x.OpeningHours = fixedOf(&h)
		}
		out = append(out, x)
	}
	return out, nil
}

func calculationOut(c payroll.Calculation, names payroll.Names, year int, month time.Month) (api.EmployeePayroll,
	error) {
	eid, err := uuidOf(c.EmployeeID)
	if err != nil {
		return api.EmployeePayroll{}, err
	}
	out := api.EmployeePayroll{EmployeeId: eid, Name: c.Name, Month: monthText(year, month),
		Salaries: []api.SalaryPayLine{}, Shifts: []api.ShiftsPayLine{}, Absences: []api.AbsencePayLine{},
		Total: fixed(c.Month.Total)}
	if c.Reader != nil {
		elsewhere := c.Reader.Elsewhere
		out.ChargedElsewhere = &elsewhere
	}
	// Which lines of a point-level reader's part are only their share; none in a whole calculation.
	var salaryDivided, absenceDivided []bool
	if c.Reader != nil {
		salaryDivided, absenceDivided = c.Reader.SalaryDivided, c.Reader.AbsenceDivided
	}
	rows := map[string]payroll.Row{}
	for _, r := range c.Rows {
		rows[r.ID] = r
	}
	for i, l := range c.Month.Salaries {
		rid, err := uuidOf(l.RoleID)
		if err != nil {
			return out, err
		}
		cs, err := charges(c.SalaryCharges[i], names)
		if err != nil {
			return out, err
		}
		line := api.SalaryPayLine{RoleId: rid, RoleName: names.Roles[l.RoleID], Days: l.Days, Of: l.Of,
			Amount: fixed(l.Amount), Charges: cs}
		if i < len(salaryDivided) && salaryDivided[i] {
			// The salary would give away the part charged elsewhere.
			yes := true
			line.Divided = &yes
		} else if r, ok := rows[l.RowID]; ok && r.Salary != nil {
			line.Salary = fixedOf(r.Salary)
		}
		out.Salaries = append(out.Salaries, line)
	}
	for _, l := range c.Month.Shifts {
		pid, err := uuidOf(l.PointID)
		if err != nil {
			return out, err
		}
		line := api.ShiftsPayLine{PointId: pid, PointName: names.Points[l.PointID], Hours: l.Hours().StringFixed(2),
			Amount: fixed(l.Amount), Parts: []api.ShiftsPayPart{}}
		for _, p := range c.Parts {
			if p.PointID != l.PointID {
				continue
			}
			rid, err := uuidOf(p.RoleID)
			if err != nil {
				return out, err
			}
			part := api.ShiftsPayPart{RoleId: rid, RoleName: names.Roles[p.RoleID],
				Rate: fixed(p.Rate), Hours: p.Hours().StringFixed(2)}
			if p.PerShift {
				n := p.Shifts
				part.Shifts = &n
			}
			line.Parts = append(line.Parts, part)
		}
		out.Shifts = append(out.Shifts, line)
	}
	for i, l := range c.Month.Absences {
		a, _ := c.AbsenceOf(l.AbsenceID)
		aid, err := uuidOf(l.AbsenceID)
		if err != nil {
			return out, err
		}
		cs, err := charges(c.AbsenceCharges[i], names)
		if err != nil {
			return out, err
		}
		line := api.AbsencePayLine{AbsenceId: aid, Kind: api.AbsencePayLineKind(a.Kind),
			StartsOn: openapi_types.Date{Time: a.StartsOn}, EndsOn: openapi_types.Date{Time: a.EndsOn},
			AbsenceAmount: fixedOf(a.Amount), CalculatedAmount: fixedOf(a.Calculated), Days: l.Days, Of: l.Of,
			Amount: fixed(l.Amount), Charges: cs}
		if a.Kind == "sick_leave" && a.Amount == nil {
			waiting := true
			line.Waiting = &waiting
		}
		if i < len(absenceDivided) && absenceDivided[i] {
			// The absence's amounts would give away the part charged elsewhere.
			yes := true
			line.Divided, line.AbsenceAmount, line.CalculatedAmount = &yes, nil, nil
		}
		out.Absences = append(out.Absences, line)
	}
	if n := len(c.Month.Unpaid); n > 0 {
		out.UnpaidShifts = &n
	}
	if c.Taxes != nil {
		taxes := api.EmployeePayTaxes{TakeHome: fixed(c.Taxes.TakeHome), TotalWithTaxes: fixed(c.Taxes.Total),
			Taxes: make([]api.PayTaxAmount, 0, len(c.Taxes.Lines))}
		for _, l := range c.Taxes.Lines {
			taxes.Taxes = append(taxes.Taxes, api.PayTaxAmount{Amount: fixed(l.Amount),
				Rate: api.PayTaxRate{Name: l.Name, Kind: api.PayTaxRateKind(l.Kind), Percent: l.Percent}})
		}
		out.Taxes = &taxes
	}
	return out, nil
}

// csvCell keeps a cell from being read as a formula by a spreadsheet: text starting with =, +, -,
// @, a tab or a carriage return gets a leading apostrophe.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ExportOrgPayroll writes the month's table by employee as CSV: name, salaries, shifts, absences,
// total, and with taxes withheld, before_taxes, on_top and total_with_taxes. Only the organisation's view is exported. See docs/web/payroll.md#the-organisations-view.
func (s *Server) ExportOrgPayroll(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ExportOrgPayrollParams) {
	subject, year, month := s.payrollSubject(w, r, orgID, params.Month)
	if subject == nil {
		return
	}
	// Only the organisation's view is exported: OrgMonth would give a point's view to somebody
	// holding point.payroll.view alone.
	if _, err := subject.Can(access.OrgPayrollView, access.OrgResource{ID: subject.OrgID}); err != nil {
		fail(w, r, err)
		return
	}
	rep, err := payroll.OrgMonth(r.Context(), s.orgs.Pool, subject, year, month, s.payTaxes, s.payrollOptions()...)
	if err != nil {
		fail(w, r, err)
		return
	}
	var b bytes.Buffer
	out := csv.NewWriter(&b)
	header := []string{"Name", "Salaries", "Shifts", "Absences", "Total"}
	taxed := rep.TaxNames != nil
	if taxed {
		// See docs/web/payroll.md#with-taxes.
		header = append(header, "withheld", "before_taxes", "on_top", "total_with_taxes")
	}
	_ = out.Write(header)
	for _, e := range rep.Employees {
		row := []string{csvCell(e.Name), fixed(e.Salaries), fixed(e.Shifts), fixed(e.Absences), fixed(e.Total)}
		if taxed {
			row = append(row, fixed(e.Withheld), fixed(e.BeforeTaxes()), fixed(e.OnTop), fixed(e.TotalWithTaxes))
		}
		_ = out.Write(row)
	}
	out.Flush()
	if err := out.Error(); err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="payroll-%s.csv"`, monthText(year, month)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b.Bytes())
}
