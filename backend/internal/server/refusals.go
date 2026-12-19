package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/events"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
	"github.com/DrSamoshin/crew_system/backend/internal/roles"
	"github.com/DrSamoshin/crew_system/backend/internal/settings"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// refusal is a reason the API refuses a request with: the status it answers and its code. text is
// the answer while the languages feature is off, when it differs from the error's own text.
type refusal struct {
	err    error
	status int
	code   api.ErrorCode
	text   string
}

// refusals is every reason the API refuses with, each with a code of its own. A reason missing
// here answers 500: the tests keep this list whole. See docs/web/languages.md#errors-from-the-server.
var refusals = []refusal{
	{roles.ErrName, http.StatusBadRequest, api.ErrorCodeRoleName, ""},
	{roles.ErrLevel, http.StatusBadRequest, api.ErrorCodeRoleLevel, ""},
	{roles.ErrRight, http.StatusBadRequest, api.ErrorCodeRoleRight, ""},
	{roles.ErrPay, http.StatusBadRequest, api.ErrorCodePayAmount, ""},
	{roles.ErrPayBoth, http.StatusUnprocessableEntity, api.ErrorCodePayBothWays, ""},
	{roles.ErrNotHeld, http.StatusForbidden, api.ErrorCodeRoleRightsNotHeld, ""},
	{roles.ErrNameTaken, http.StatusConflict, api.ErrorCodeRoleNameTaken, ""},
	{roles.ErrOwnerRights, http.StatusConflict, api.ErrorCodeOwnerRights, ""},
	{roles.ErrOwner, http.StatusConflict, api.ErrorCodeOwnerNotArchived, ""},
	{roles.ErrArchived, http.StatusConflict, api.ErrorCodeRoleAlreadyArchived, ""},

	{staff.ErrName, http.StatusBadRequest, api.ErrorCodeEmployeeName, ""},
	{staff.ErrPoints, http.StatusBadRequest, api.ErrorCodeRolePoints, ""},
	{staff.ErrPay, http.StatusBadRequest, api.ErrorCodePayAmount, ""},
	{staff.ErrSchedule, http.StatusBadRequest, api.ErrorCodeSalarySchedule, ""},
	{staff.ErrChangeDate, http.StatusBadRequest, api.ErrorCodeChangeDate, ""},
	{staff.ErrEndDate, http.StatusBadRequest, api.ErrorCodeEndDate, ""},
	{staff.ErrNothingChanged, http.StatusBadRequest, api.ErrorCodeNothingChanged, ""},
	{staff.ErrPayBoth, http.StatusUnprocessableEntity, api.ErrorCodePayBothWays, ""},
	{staff.ErrOwnEmployee, http.StatusForbidden, api.ErrorCodeOwnEmployee, ""},
	{staff.ErrNotHeld, http.StatusForbidden, api.ErrorCodeGiveRightsNotHeld, ""},
	{staff.ErrPayRight, http.StatusForbidden, api.ErrorCodePayRight, ""},
	{staff.ErrArchived, http.StatusConflict, api.ErrorCodeRoleArchived, ""},
	{staff.ErrOverlap, http.StatusConflict, api.ErrorCodeRoleOverlap, ""},
	{staff.ErrLastOwner, http.StatusConflict, api.ErrorCodeLastOwner, ""},
	{staff.ErrLastOwnerUser, http.StatusConflict, api.ErrorCodeLastOwnerUser, ""},
	{staff.ErrScheduled, http.StatusConflict, api.ErrorCodeShiftsAfterEnd, ""},
	{staff.ErrChangeScheduled, http.StatusConflict, api.ErrorCodeShiftsAfterChange, ""},
	{staff.ErrAbsences, http.StatusConflict, api.ErrorCodeAbsencesAfterEnd, ""},
	{staff.ErrAlreadyLinked, http.StatusConflict, api.ErrorCodeEmployeeAlreadyLinked, ""},
	{staff.ErrNotRevocable, http.StatusConflict, api.ErrorCodeInvitationNotRevocable, ""},
	{staff.ErrNotLinked, http.StatusConflict, api.ErrorCodeEmployeeNotLinked, ""},

	{absences.ErrDays, http.StatusBadRequest, api.ErrorCodeVacationDays, ""},
	{absences.ErrKind, http.StatusBadRequest, api.ErrorCodeAbsenceKind, ""},
	{absences.ErrDates, http.StatusBadRequest, api.ErrorCodeAbsenceDates, ""},
	{absences.ErrAmount, http.StatusBadRequest, api.ErrorCodeAbsenceAmount, ""},
	{absences.ErrNoRole, http.StatusConflict, api.ErrorCodeAbsenceNoRole, ""},
	{absences.ErrOverlap, http.StatusConflict, api.ErrorCodeAbsenceOverlap, ""},
	{absences.ErrScheduled, http.StatusConflict, api.ErrorCodeShiftsInTheWay, ""},
	{absences.ErrUnpaidAmount, http.StatusConflict, api.ErrorCodeUnpaidAmount, ""},

	{shifts.ErrMonday, http.StatusBadRequest, api.ErrorCodeWeekMonday, ""},
	{shifts.ErrTime, http.StatusBadRequest, api.ErrorCodeShiftTime, ""},
	{shifts.ErrRole, http.StatusBadRequest, api.ErrorCodeShiftRole, ""},
	{shifts.ErrRecord, http.StatusBadRequest, api.ErrorCodeShiftRecord, ""},
	{shifts.ErrClosed, http.StatusConflict, api.ErrorCodePointClosedThatDay, ""},
	{shifts.ErrOverlap, http.StatusConflict, api.ErrorCodeShiftOverlap, ""},
	{shifts.ErrSalaryHours, http.StatusConflict, api.ErrorCodeSalaryHours, ""},
	{shifts.ErrStarted, http.StatusConflict, api.ErrorCodeShiftStarted, ""},
	{shifts.ErrNotYet, http.StatusConflict, api.ErrorCodeShiftNotYet, ""},
	{shifts.ErrAbsence, http.StatusConflict, api.ErrorCodeEmployeeAbsent, ""},

	{points.ErrName, http.StatusBadRequest, api.ErrorCodePointName, ""},
	{points.ErrTimezone, http.StatusBadRequest, api.ErrorCodeTimezone, ""},
	{points.ErrHours, http.StatusBadRequest, api.ErrorCodePointHours, ""},
	{points.ErrPast, http.StatusBadRequest, api.ErrorCodeDayInPast, ""},
	{points.ErrBeforeOpening, http.StatusBadRequest, api.ErrorCodeHoursBeforeOpening, ""},
	{points.ErrNotAfterOpening, http.StatusBadRequest, api.ErrorCodeClosesBeforeOpening, ""},
	{points.ErrNameTaken, http.StatusConflict, api.ErrorCodePointNameTaken, ""},
	{points.ErrOpened, http.StatusConflict, api.ErrorCodePointOpened, ""},
	{points.ErrHoursExist, http.StatusConflict, api.ErrorCodeHoursExist, ""},
	{points.ErrClosed, http.StatusConflict, api.ErrorCodePointAlreadyClosed, ""},
	{points.ErrScheduled, http.StatusConflict, api.ErrorCodeShiftsAfterClosing, ""},

	{events.ErrName, http.StatusBadRequest, api.ErrorCodeEventName, ""},
	{events.ErrTimes, http.StatusBadRequest, api.ErrorCodeEventTimes, ""},
	{events.ErrParticipant, http.StatusBadRequest, api.ErrorCodeParticipantNoRole, ""},

	{payroll.ErrMonth, http.StatusBadRequest, api.ErrorCodeMonthFormat, ""},

	{settings.ErrName, http.StatusBadRequest, api.ErrorCodeOrganisationName,
		"the organisation needs a name of 1 to 100 characters"},
	{settings.ErrDays, http.StatusBadRequest, api.ErrorCodeNormDays, "the days per year must be 0 to 32767"},
	{settings.ErrPast, http.StatusBadRequest, api.ErrorCodeNormInPast, "a new norm starts today or later"},
	{settings.ErrNormExists, http.StatusConflict, api.ErrorCodeNormExists,
		"a norm from today is in force and is not replaced"},

	{platform.ErrOrganisationName, http.StatusBadRequest, api.ErrorCodeOrganisationName,
		"the organisation needs a name of 1 to 100 characters"},
	{platform.ErrAlreadyAdministrator, http.StatusConflict, api.ErrorCodeAlreadyAdministrator,
		"the user already is an administrator"},
	{platform.ErrRemoveSelf, http.StatusConflict, api.ErrorCodeRemoveSelf, "you cannot remove yourself"},
	{platform.ErrLastAdministrator, http.StatusConflict, api.ErrorCodeLastAdministrator,
		"the last administrator cannot be removed"},
	{platform.ErrNoChange, http.StatusConflict, api.ErrorCodeOrganisationAlreadySo, "the organisation already is so"},
	{platform.ErrNotRevocable, http.StatusConflict, api.ErrorCodeInvitationNotRevocable,
		"this invitation is no longer valid"},
	{platform.ErrAuditLimit, http.StatusBadRequest, api.ErrorCodeAuditLimit,
		fmt.Sprintf("the limit must be 1 to %d", platform.MaxAuditLimit)},
}

// refused answers err when it is one of the refusals and reports whether it was.
func refused(w http.ResponseWriter, r *http.Request, err error) bool {
	for _, f := range refusals {
		if errors.Is(err, f.err) {
			refuse(w, r, f, err)
			return true
		}
	}
	return false
}

// refuse answers a refusal: its code, with what the error names (what stands in the way, what a
// time meets) or the limit as parameters.
func refuse(w http.ResponseWriter, r *http.Request, f refusal, err error) {
	text := f.text
	if text == "" {
		text = err.Error()
	}
	var params map[string]any
	var named interface{ Params() map[string]any }
	switch {
	case errors.As(err, &named):
		params = named.Params()
	case f.code == api.ErrorCodeAuditLimit:
		params = map[string]any{"max": platform.MaxAuditLimit}
	}
	apierror.Refuse(w, r, f.status, f.code, params, text)
}

// failed answers a service error: a refusal with its code, not found, or 500.
func failed(w http.ResponseWriter, r *http.Request, err error) {
	if !refused(w, r, err) {
		fail(w, r, err)
	}
}

// refuseText answers a refusal the handler finds itself and that no service error stands for.
func refuseText(w http.ResponseWriter, r *http.Request, status int, code api.ErrorCode, text string) {
	apierror.Refuse(w, r, status, code, nil, text)
}

// invitationRefusals are the codes of the reasons an invitation, to become an employee or to
// register an organisation, cannot be accepted, by the invitation's status.
var invitationRefusals = map[string]api.ErrorCode{
	"used":           api.ErrorCodeInvitationUsed,
	"expired":        api.ErrorCodeInvitationExpired,
	"revoked":        api.ErrorCodeInvitationRevoked,
	"deactivated":    api.ErrorCodeInvitationDeactivated,
	"linked":         api.ErrorCodeInvitationLinked,
	"other_employee": api.ErrorCodeInvitationOtherEmployee,
}

// refuseInvitation answers an invitation that cannot be accepted: 409 with the code of its status,
// or without codes the status in the body it answered before.
func refuseInvitation(w http.ResponseWriter, r *http.Request, status string, before any) {
	code, ok := invitationRefusals[status]
	if !apierror.On(r.Context()) || !ok {
		writeJSON(w, http.StatusConflict, before)
		return
	}
	apierror.Refuse(w, r, http.StatusConflict, code, nil, "")
}
