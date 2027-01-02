package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/discounts"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/events"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
	"github.com/DrSamoshin/crew_system/backend/internal/paytaxes"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
	"github.com/DrSamoshin/crew_system/backend/internal/roles"
	"github.com/DrSamoshin/crew_system/backend/internal/settings"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
	"github.com/DrSamoshin/crew_system/backend/internal/tags"
)

// refusal is a reason the API refuses a request with: the status it answers and its code.
type refusal struct {
	err    error
	status int
	code   api.ErrorCode
}

// refusals is every reason the API refuses with, each with a code of its own. A reason missing
// here answers 500: the tests keep this list whole. See docs/web/languages.md#errors-from-the-server.
var refusals = []refusal{
	{roles.ErrName, http.StatusBadRequest, api.ErrorCodeRoleName},
	{roles.ErrLevel, http.StatusBadRequest, api.ErrorCodeRoleLevel},
	{roles.ErrRight, http.StatusBadRequest, api.ErrorCodeRoleRight},
	{roles.ErrPay, http.StatusBadRequest, api.ErrorCodePayAmount},
	{roles.ErrPayBoth, http.StatusUnprocessableEntity, api.ErrorCodePayBothWays},
	{roles.ErrNotHeld, http.StatusForbidden, api.ErrorCodeRoleRightsNotHeld},
	{roles.ErrNameTaken, http.StatusConflict, api.ErrorCodeRoleNameTaken},
	{roles.ErrOwnerRights, http.StatusConflict, api.ErrorCodeOwnerRights},
	{roles.ErrOwner, http.StatusConflict, api.ErrorCodeOwnerNotArchived},
	{roles.ErrArchived, http.StatusConflict, api.ErrorCodeRoleAlreadyArchived},

	{staff.ErrName, http.StatusBadRequest, api.ErrorCodeEmployeeName},
	{staff.ErrPoints, http.StatusBadRequest, api.ErrorCodeRolePoints},
	{staff.ErrPay, http.StatusBadRequest, api.ErrorCodePayAmount},
	{staff.ErrChangeDate, http.StatusBadRequest, api.ErrorCodeChangeDate},
	{staff.ErrEndDate, http.StatusBadRequest, api.ErrorCodeEndDate},
	{staff.ErrNothingChanged, http.StatusBadRequest, api.ErrorCodeNothingChanged},
	{staff.ErrPayBoth, http.StatusUnprocessableEntity, api.ErrorCodePayBothWays},
	{staff.ErrOwnEmployee, http.StatusForbidden, api.ErrorCodeOwnEmployee},
	{staff.ErrNotHeld, http.StatusForbidden, api.ErrorCodeGiveRightsNotHeld},
	{staff.ErrPayRight, http.StatusForbidden, api.ErrorCodePayRight},
	{staff.ErrArchived, http.StatusConflict, api.ErrorCodeRoleArchived},
	{staff.ErrOverlap, http.StatusConflict, api.ErrorCodeRoleOverlap},
	{staff.ErrLastOwner, http.StatusConflict, api.ErrorCodeLastOwner},
	{staff.ErrLastOwnerUser, http.StatusConflict, api.ErrorCodeLastOwnerUser},
	{staff.ErrScheduled, http.StatusConflict, api.ErrorCodeShiftsAfterEnd},
	{staff.ErrChangeScheduled, http.StatusConflict, api.ErrorCodeShiftsAfterChange},
	{staff.ErrAbsences, http.StatusConflict, api.ErrorCodeAbsencesAfterEnd},
	{staff.ErrAlreadyLinked, http.StatusConflict, api.ErrorCodeEmployeeAlreadyLinked},
	{staff.ErrHeldRole, http.StatusConflict, api.ErrorCodeEmployeeHeldRole},
	{staff.ErrNotRevocable, http.StatusConflict, api.ErrorCodeInvitationNotRevocable},
	{staff.ErrNotLinked, http.StatusConflict, api.ErrorCodeEmployeeNotLinked},

	{absences.ErrDays, http.StatusBadRequest, api.ErrorCodeVacationDays},
	{absences.ErrKind, http.StatusBadRequest, api.ErrorCodeAbsenceKind},
	{absences.ErrDates, http.StatusBadRequest, api.ErrorCodeAbsenceDates},
	{absences.ErrAmount, http.StatusBadRequest, api.ErrorCodeAbsenceAmount},
	{absences.ErrNoRole, http.StatusConflict, api.ErrorCodeAbsenceNoRole},
	{absences.ErrOverlap, http.StatusConflict, api.ErrorCodeAbsenceOverlap},
	{absences.ErrScheduled, http.StatusConflict, api.ErrorCodeShiftsInTheWay},
	{absences.ErrUnpaidAmount, http.StatusConflict, api.ErrorCodeUnpaidAmount},

	{shifts.ErrMonday, http.StatusBadRequest, api.ErrorCodeWeekMonday},
	{shifts.ErrTime, http.StatusBadRequest, api.ErrorCodeShiftTime},
	{shifts.ErrRole, http.StatusBadRequest, api.ErrorCodeShiftRole},
	{shifts.ErrRecord, http.StatusBadRequest, api.ErrorCodeShiftRecord},
	{shifts.ErrClosed, http.StatusConflict, api.ErrorCodePointClosedThatDay},
	{shifts.ErrOverlap, http.StatusConflict, api.ErrorCodeShiftOverlap},
	{shifts.ErrStarted, http.StatusConflict, api.ErrorCodeShiftStarted},
	{shifts.ErrStartPast, http.StatusConflict, api.ErrorCodeShiftStartPast},
	{shifts.ErrNotYet, http.StatusConflict, api.ErrorCodeShiftNotYet},
	{shifts.ErrAbsence, http.StatusConflict, api.ErrorCodeEmployeeAbsent},

	{points.ErrName, http.StatusBadRequest, api.ErrorCodePointName},
	{points.ErrTimezone, http.StatusBadRequest, api.ErrorCodeTimezone},
	{points.ErrHours, http.StatusBadRequest, api.ErrorCodePointHours},
	{points.ErrPast, http.StatusBadRequest, api.ErrorCodeDayInPast},
	{points.ErrBeforeOpening, http.StatusBadRequest, api.ErrorCodeHoursBeforeOpening},
	{points.ErrNotAfterOpening, http.StatusBadRequest, api.ErrorCodeClosesBeforeOpening},
	{points.ErrNameTaken, http.StatusConflict, api.ErrorCodePointNameTaken},
	{points.ErrOpened, http.StatusConflict, api.ErrorCodePointOpened},
	{points.ErrHoursExist, http.StatusConflict, api.ErrorCodeHoursExist},
	{points.ErrClosed, http.StatusConflict, api.ErrorCodePointAlreadyClosed},
	{points.ErrScheduled, http.StatusConflict, api.ErrorCodeShiftsAfterClosing},
	{points.ErrCostsRunOn, http.StatusConflict, api.ErrorCodeCostsAfterClosing},
	{points.ErrEquipmentStands, http.StatusConflict, api.ErrorCodeEquipmentAfterClosing},
	{points.ErrStockHeld, http.StatusConflict, api.ErrorCodeStockAfterClosing},
	{points.ErrOrdersOpen, http.StatusConflict, api.ErrorCodeOrdersAfterClosing},
	{points.ErrTransfersOpen, http.StatusConflict, api.ErrorCodeTransfersAfterClosing},
	{points.ErrOrderOpen, http.StatusConflict, api.ErrorCodeOrderTypeOpenOrder},
	{stock.ErrSupplyNotIngredient, http.StatusConflict, api.ErrorCodeSupplyNotIngredient},
	{stock.ErrSupplyQuantity, http.StatusBadRequest, api.ErrorCodeSupplyQuantity},
	{stock.ErrSupplyUnit, http.StatusBadRequest, api.ErrorCodeSupplyUnit},
	{stock.ErrSupplyPriceOne, http.StatusBadRequest, api.ErrorCodeSupplyPriceOne},
	{stock.ErrSupplyPrice, http.StatusBadRequest, api.ErrorCodeSupplyPrice},
	{stock.ErrSupplyFuture, http.StatusBadRequest, api.ErrorCodeSupplyFuture},
	{stock.ErrSupplyCancelled, http.StatusConflict, api.ErrorCodeSupplyCancelled},
	{stock.ErrSupplyCounted, http.StatusConflict, api.ErrorCodeSupplyCounted},
	{stock.ErrSupplyCardDeleted, http.StatusConflict, api.ErrorCodeSupplyCardDeleted},
	{stock.ErrBeforeCount, http.StatusConflict, api.ErrorCodeStockBeforeCount},
	{stock.ErrConversionQuantity, http.StatusBadRequest, api.ErrorCodeConversionQuantity},
	{stock.ErrConversionUnit, http.StatusBadRequest, api.ErrorCodeConversionUnit},
	{stock.ErrConversionFuture, http.StatusBadRequest, api.ErrorCodeConversionFuture},
	{stock.ErrConversionSame, http.StatusBadRequest, api.ErrorCodeConversionSame},
	{stock.ErrConversionNotIngredient, http.StatusConflict, api.ErrorCodeConversionNotIngredient},
	{stock.ErrConversionAvailable, http.StatusConflict, api.ErrorCodeConversionAvailable},
	{stock.ErrConversionCancelled, http.StatusConflict, api.ErrorCodeConversionCancelled},
	{stock.ErrConversionCounted, http.StatusConflict, api.ErrorCodeConversionCounted},
	{stock.ErrConversionCardDeleted, http.StatusConflict, api.ErrorCodeConversionCardDeleted},
	{stock.ErrConversionGone, http.StatusConflict, api.ErrorCodeConversionGone},
	{stock.ErrBatchPrice, http.StatusBadRequest, api.ErrorCodeBatchPrice},
	{stock.ErrLimitsBoth, http.StatusBadRequest, api.ErrorCodeStockLimitsBoth},
	{stock.ErrLimitsMinimum, http.StatusBadRequest, api.ErrorCodeStockLimitsMinimum},
	{stock.ErrLimitsUpTo, http.StatusBadRequest, api.ErrorCodeStockLimitsUpTo},
	{stock.ErrLimitsNotIngredient, http.StatusConflict, api.ErrorCodeStockLimitsNotIngredient},
	{stock.ErrRestockNotWaiting, http.StatusConflict, api.ErrorCodeRestockNotWaiting},
	{stock.ErrRequestFromRestock, http.StatusConflict, api.ErrorCodeRequestFromRestock},
	{stock.ErrSupplyRestockLine, http.StatusConflict, api.ErrorCodeSupplyRestockLine},
	{stock.ErrRestockNoLines, http.StatusBadRequest, api.ErrorCodeRestockNoLines},
	{stock.ErrRestockReason, http.StatusBadRequest, api.ErrorCodeRestockReason},
	{stock.ErrRestockNotOrdered, http.StatusConflict, api.ErrorCodeRestockNotOrdered},
	{stock.ErrRestockCame, http.StatusConflict, api.ErrorCodeRestockCame},
	{stock.ErrCountFuture, http.StatusBadRequest, api.ErrorCodeCountFuture},
	{stock.ErrCountOpen, http.StatusConflict, api.ErrorCodeCountOpen},
	{stock.ErrCountApplied, http.StatusConflict, api.ErrorCodeCountApplied},
	{stock.ErrCountQuantity, http.StatusBadRequest, api.ErrorCodeCountQuantity},
	{stock.ErrCountOutOfScope, http.StatusConflict, api.ErrorCodeCountOutOfScope},
	{stock.ErrCountPriceNotAsked, http.StatusConflict, api.ErrorCodeCountPriceNotAsked},
	{stock.ErrCountPriceMissing, http.StatusConflict, api.ErrorCodeCountPriceMissing},
	{stock.ErrOrderNotToStock, http.StatusConflict, api.ErrorCodeOrderNotToStock},
	{stock.ErrToMakePoint, http.StatusConflict, api.ErrorCodeToMakePoint},
	{stock.ErrOrderNotShipment, http.StatusConflict, api.ErrorCodeOrderNotShipment},
	{stock.ErrOrderCustomer, http.StatusBadRequest, api.ErrorCodeOrderCustomer},
	{stock.ErrOrderGuestInSales, http.StatusConflict, api.ErrorCodeOrderGuestInSales},
	{stock.ErrSaleDeliveryComplete, http.StatusConflict, api.ErrorCodeSaleDeliveryComplete},
	{stock.ErrOrderTypeFixed, http.StatusConflict, api.ErrorCodeOrderTypeFixed},
	{stock.ErrOrderNotShippedAgain, http.StatusConflict, api.ErrorCodeOrderNotShippedAgain},
	{stock.ErrOrderRefundedWhole, http.StatusConflict, api.ErrorCodeOrderRefundedWhole},
	{stock.ErrOrderNotCompleted, http.StatusConflict, api.ErrorCodeOrderNotCompleted},
	{stock.ErrOrderShipmentOpen, http.StatusConflict, api.ErrorCodeOrderShipmentOpen},
	{stock.ErrOrderReceived, http.StatusConflict, api.ErrorCodeOrderReceived},
	{stock.ErrRefund, http.StatusBadRequest, api.ErrorCodeOrderRefund},
	{stock.ErrRefundReason, http.StatusBadRequest, api.ErrorCodeRefundReason},
	{stock.ErrRefundMethod, http.StatusBadRequest, api.ErrorCodeRefundMethod},
	{stock.ErrOrderProduct, http.StatusConflict, api.ErrorCodeOrderProduct},
	{stock.ErrOrderProductTwice, http.StatusConflict, api.ErrorCodeOrderProductTwice},
	{stock.ErrOrderQuantity, http.StatusBadRequest, api.ErrorCodeOrderQuantity},
	{stock.ErrOrderNoLines, http.StatusBadRequest, api.ErrorCodeOrderNoLines},
	{stock.ErrSaleOrderType, http.StatusConflict, api.ErrorCodeSaleOrderType},
	{stock.ErrSalePayment, http.StatusBadRequest, api.ErrorCodeSalePayment},
	{stock.ErrSaleProduct, http.StatusConflict, api.ErrorCodeSaleProduct},
	{stock.ErrSaleDayFilter, http.StatusBadRequest, api.ErrorCodeInvalidRequest},
	{stock.ErrSaleDiscount, http.StatusConflict, api.ErrorCodeSaleDiscount},
	{stock.ErrSaleTag, http.StatusConflict, api.ErrorCodeSaleTag},
	{stock.ErrSaleComment, http.StatusBadRequest, api.ErrorCodeSaleComment},
	{stock.ErrSaleOrderNotOpen, http.StatusConflict, api.ErrorCodeSaleOrderNotOpen},
	{stock.ErrOrderFuture, http.StatusBadRequest, api.ErrorCodeOrderFuture},
	{stock.ErrOrderNotOpen, http.StatusConflict, api.ErrorCodeOrderNotOpen},
	{stock.ErrOrderCounted, http.StatusConflict, api.ErrorCodeOrderCounted},
	{stock.ErrOrderCardDeleted, http.StatusConflict, api.ErrorCodeOrderCardDeleted},
	{stock.ErrRefundCardDeleted, http.StatusConflict, api.ErrorCodeOrderRefundCardDeleted},
	{stock.ErrOrderMadeGone, http.StatusConflict, api.ErrorCodeOrderMadeGone},
	{stock.ErrRequestNoLines, http.StatusBadRequest, api.ErrorCodeRequestNoLines},
	{stock.ErrRequestQuantity, http.StatusBadRequest, api.ErrorCodeRequestQuantity},
	{stock.ErrRequestComment, http.StatusBadRequest, api.ErrorCodeRequestComment},
	{stock.ErrRequestPoint, http.StatusConflict, api.ErrorCodeRequestPoint},
	{stock.ErrRequestProduct, http.StatusConflict, api.ErrorCodeRequestProduct},
	{stock.ErrRequestProductTwice, http.StatusConflict, api.ErrorCodeRequestProductTwice},
	{stock.ErrRequestNotNew, http.StatusConflict, api.ErrorCodeRequestNotNew},
	{stock.ErrRequestChanged, http.StatusConflict, api.ErrorCodeRequestChanged},
	{stock.ErrRequestNotDeclinable, http.StatusConflict, api.ErrorCodeRequestNotDeclinable},
	{stock.ErrRequestDeclineReason, http.StatusBadRequest, api.ErrorCodeRequestDeclineReason},
	{stock.ErrRequestDeliveryPrice, http.StatusBadRequest, api.ErrorCodeRequestDeliveryPrice},
	{stock.ErrRequestNoPrice, http.StatusConflict, api.ErrorCodeRequestNoPrice},
	{stock.ErrRequestPaymentMethod, http.StatusBadRequest, api.ErrorCodeRequestPaymentMethod},
	{stock.ErrShipmentNotOnTheWay, http.StatusConflict, api.ErrorCodeShipmentNotOnTheWay},
	{stock.ErrShipmentNotReady, http.StatusConflict, api.ErrorCodeShipmentNotReady},
	{stock.ErrShipmentNotOpen, http.StatusConflict, api.ErrorCodeShipmentNotOpen},
	{stock.ErrShipmentAccepted, http.StatusBadRequest, api.ErrorCodeShipmentAccepted},
	{stock.ErrShipmentNothingAccepted, http.StatusConflict, api.ErrorCodeShipmentNothingAccepted},

	{events.ErrName, http.StatusBadRequest, api.ErrorCodeEventName},
	{events.ErrTimes, http.StatusBadRequest, api.ErrorCodeEventTimes},
	{events.ErrParticipant, http.StatusBadRequest, api.ErrorCodeParticipantNoRole},

	{payroll.ErrMonth, http.StatusBadRequest, api.ErrorCodeMonthFormat},

	{settings.ErrName, http.StatusBadRequest, api.ErrorCodeOrganisationName},
	{settings.ErrDays, http.StatusBadRequest, api.ErrorCodeNormDays},
	{settings.ErrPast, http.StatusBadRequest, api.ErrorCodeNormInPast},
	{settings.ErrNormExists, http.StatusConflict, api.ErrorCodeNormExists},

	{economics.ErrMonth, http.StatusBadRequest, api.ErrorCodeMonthFormat},
	{economics.ErrBase, http.StatusBadRequest, api.ErrorCodeTaxBase},
	{economics.ErrRate, http.StatusBadRequest, api.ErrorCodeTaxRate},
	{economics.ErrVATMonth, http.StatusConflict, api.ErrorCodeVatMonth},
	{economics.ErrVATRateMissing, http.StatusBadRequest, api.ErrorCodeVatRateMissing},
	{economics.ErrVATNotTaken, http.StatusConflict, api.ErrorCodeVatNotTaken},

	{paytaxes.ErrMonth, http.StatusBadRequest, api.ErrorCodeMonthFormat},
	{paytaxes.ErrEmpty, http.StatusBadRequest, api.ErrorCodePayTaxListEmpty},
	{paytaxes.ErrName, http.StatusBadRequest, api.ErrorCodePayTaxName},
	{paytaxes.ErrKind, http.StatusBadRequest, api.ErrorCodePayTaxKind},
	{paytaxes.ErrPercent, http.StatusBadRequest, api.ErrorCodePayTaxPercent},
	{paytaxes.ErrWithheldTotal, http.StatusBadRequest, api.ErrorCodePayTaxWithheldTotal},
	{paytaxes.ErrNameTwice, http.StatusBadRequest, api.ErrorCodePayTaxNameTwice},

	{platform.ErrOrganisationName, http.StatusBadRequest, api.ErrorCodeOrganisationName},
	{platform.ErrAlreadyAdministrator, http.StatusConflict, api.ErrorCodeAlreadyAdministrator},
	{platform.ErrRemoveSelf, http.StatusConflict, api.ErrorCodeRemoveSelf},
	{platform.ErrLastAdministrator, http.StatusConflict, api.ErrorCodeLastAdministrator},
	{platform.ErrNoChange, http.StatusConflict, api.ErrorCodeOrganisationAlreadySo},
	{platform.ErrNotRevocable, http.StatusConflict, api.ErrorCodeInvitationNotRevocable},
	{platform.ErrAuditLimit, http.StatusBadRequest, api.ErrorCodeAuditLimit},

	{discounts.ErrName, http.StatusBadRequest, api.ErrorCodeDiscountName},
	{discounts.ErrValue, http.StatusBadRequest, api.ErrorCodeDiscountValue},
	{discounts.ErrNameTaken, http.StatusConflict, api.ErrorCodeDiscountNameTaken},
	{discounts.ErrUsed, http.StatusConflict, api.ErrorCodeDiscountUsed},
	{tags.ErrName, http.StatusBadRequest, api.ErrorCodeTagName},
	{tags.ErrNameTaken, http.StatusConflict, api.ErrorCodeTagNameTaken},
	{tags.ErrUsed, http.StatusConflict, api.ErrorCodeTagUsed},

	{catalogue.ErrCategoryName, http.StatusBadRequest, api.ErrorCodeProductCategoryName},
	{catalogue.ErrCategoryNameTaken, http.StatusConflict, api.ErrorCodeProductCategoryNameTaken},
	{catalogue.ErrCategoryHasProducts, http.StatusConflict, api.ErrorCodeProductCategoryHasProducts},
	{catalogue.ErrCategoryCounted, http.StatusConflict, api.ErrorCodeProductCategoryCounted},
	{catalogue.ErrFieldName, http.StatusBadRequest, api.ErrorCodeProductFieldName},
	{catalogue.ErrFieldNameTaken, http.StatusConflict, api.ErrorCodeProductFieldNameTaken},
	{catalogue.ErrFieldKind, http.StatusBadRequest, api.ErrorCodeProductFieldKind},
	{catalogue.ErrFieldUnit, http.StatusBadRequest, api.ErrorCodeProductFieldUnit},
	{catalogue.ErrFieldHasValues, http.StatusConflict, api.ErrorCodeProductFieldHasValues},
	{catalogue.ErrFieldIsNumber, http.StatusConflict, api.ErrorCodeProductFieldNumber},
	{catalogue.ErrOptionName, http.StatusBadRequest, api.ErrorCodeProductFieldOptionName},
	{catalogue.ErrOptionExists, http.StatusConflict, api.ErrorCodeProductFieldOptionExists},
	{catalogue.ErrFieldsOrder, http.StatusConflict, api.ErrorCodeCategoryFieldsOrder},
	{catalogue.ErrFieldValue, http.StatusBadRequest, api.ErrorCodeProductFieldValue},
	{catalogue.ErrFieldsChanged, http.StatusConflict, api.ErrorCodeProductFieldsChanged},
	{catalogue.ErrName, http.StatusBadRequest, api.ErrorCodeProductName},
	{catalogue.ErrUnit, http.StatusBadRequest, api.ErrorCodeProductUnit},
	{catalogue.ErrMarks, http.StatusBadRequest, api.ErrorCodeProductMarks},
	{catalogue.ErrConsumableAlone, http.StatusBadRequest, api.ErrorCodeProductConsumableAlone},
	{catalogue.ErrConsumableRecipe, http.StatusConflict, api.ErrorCodeProductConsumableRecipe},
	{catalogue.ErrConsumableInStock, http.StatusConflict, api.ErrorCodeProductConsumableInStock},
	{catalogue.ErrConsumableShipped, http.StatusConflict, api.ErrorCodeProductConsumableShipped},
	{catalogue.ErrConsumableInRecipes, http.StatusConflict, api.ErrorCodeProductConsumableInRecipes},
	{catalogue.ErrConsumableGoesWith, http.StatusConflict, api.ErrorCodeProductConsumableGoesWith},
	{catalogue.ErrConsumablesOrderType, http.StatusBadRequest, api.ErrorCodeConsumablesOrderType},
	{catalogue.ErrConsumablesQuantity, http.StatusBadRequest, api.ErrorCodeConsumablesQuantity},
	{catalogue.ErrConsumablesTwice, http.StatusBadRequest, api.ErrorCodeConsumablesTwice},
	{catalogue.ErrConsumablesNotProduct, http.StatusConflict, api.ErrorCodeConsumablesNotProduct},
	{catalogue.ErrConsumablesNotConsumable, http.StatusConflict, api.ErrorCodeConsumablesNotConsumable},
	{catalogue.ErrNameTaken, http.StatusConflict, api.ErrorCodeProductNameTaken},
	{catalogue.ErrCategoryUnknown, http.StatusConflict, api.ErrorCodeProductCategoryUnknown},
	{catalogue.ErrCategoryHidden, http.StatusConflict, api.ErrorCodeProductCategoryHidden},
	{catalogue.ErrUnitFixed, http.StatusConflict, api.ErrorCodeProductUnitFixed},
	{catalogue.ErrContents, http.StatusBadRequest, api.ErrorCodeProductContents},
	{catalogue.ErrIngredientInStock, http.StatusConflict, api.ErrorCodeProductIngredientInStock},
	{catalogue.ErrIngredientShipped, http.StatusConflict, api.ErrorCodeProductIngredientShipped},
	{catalogue.ErrInUse, http.StatusConflict, api.ErrorCodeProductInUse},
	{catalogue.ErrRecipeYield, http.StatusBadRequest, api.ErrorCodeRecipeYield},
	{catalogue.ErrRecipeMinutes, http.StatusBadRequest, api.ErrorCodeRecipeMinutes},
	{catalogue.ErrRecipeQuantity, http.StatusBadRequest, api.ErrorCodeRecipeQuantity},
	{catalogue.ErrRecipeUnit, http.StatusBadRequest, api.ErrorCodeRecipeUnit},
	{catalogue.ErrRecipeInputTwice, http.StatusBadRequest, api.ErrorCodeRecipeInputTwice},
	{catalogue.ErrRecipeSelf, http.StatusBadRequest, api.ErrorCodeRecipeSelf},
	{catalogue.ErrRecipeInputUnknown, http.StatusConflict, api.ErrorCodeRecipeInputUnknown},
	{catalogue.ErrRecipeNotIngredient, http.StatusConflict, api.ErrorCodeRecipeInputNotIngredient},
	{catalogue.ErrRecipeCycle, http.StatusConflict, api.ErrorCodeRecipeCycle},
	{catalogue.ErrPriceAmount, http.StatusBadRequest, api.ErrorCodePriceAmount},
	{catalogue.ErrPriceNeedsProduct, http.StatusConflict, api.ErrorCodePriceNeedsProduct},
	{catalogue.ErrPriceNeedsRecipe, http.StatusConflict, api.ErrorCodePriceNeedsRecipe},

	{costs.ErrCategoryName, http.StatusBadRequest, api.ErrorCodeCostCategoryName},
	{costs.ErrCategoryNameTaken, http.StatusConflict, api.ErrorCodeCostCategoryNameTaken},
	{costs.ErrCategoryHasCosts, http.StatusConflict, api.ErrorCodeCostCategoryHasCosts},
	{costs.ErrName, http.StatusBadRequest, api.ErrorCodeCostName},
	{costs.ErrAmount, http.StatusBadRequest, api.ErrorCodeCostAmount},
	{costs.ErrKind, http.StatusBadRequest, api.ErrorCodeCostKind},
	{costs.ErrPeriod, http.StatusBadRequest, api.ErrorCodeCostPeriod},
	{costs.ErrDates, http.StatusBadRequest, api.ErrorCodeCostDates},
	{costs.ErrCategoryUnknown, http.StatusConflict, api.ErrorCodeCostCategoryUnknown},
	{costs.ErrCategoryHidden, http.StatusConflict, api.ErrorCodeCostCategoryHidden},
	{costs.ErrPointClosed, http.StatusConflict, api.ErrorCodePointClosedThatDay},
	{costs.ErrMustEndBy, http.StatusConflict, api.ErrorCodeCostMustEndBy},
	{costs.ErrNotRecurring, http.StatusConflict, api.ErrorCodeCostNotRecurring},
	{costs.ErrChangeDate, http.StatusConflict, api.ErrorCodeCostChangeDate},
	{costs.ErrEndDate, http.StatusConflict, api.ErrorCodeCostEndDate},
	{costs.ErrBeforeBought, http.StatusConflict, api.ErrorCodeCostBeforeBought},

	{equipment.ErrName, http.StatusBadRequest, api.ErrorCodeEquipmentName},
	{equipment.ErrPrice, http.StatusBadRequest, api.ErrorCodeEquipmentPrice},
	{equipment.ErrUsefulLife, http.StatusBadRequest, api.ErrorCodeEquipmentUsefulLife},
	{equipment.ErrPointClosing, http.StatusConflict, api.ErrorCodeEquipmentPointClosing},
	{equipment.ErrMoveDate, http.StatusConflict, api.ErrorCodeEquipmentMoveDate},
	{equipment.ErrSamePlace, http.StatusConflict, api.ErrorCodeEquipmentSamePlace},
	{equipment.ErrOutOfUse, http.StatusConflict, api.ErrorCodeEquipmentOutOfUse},
	{equipment.ErrOutOfUseDate, http.StatusConflict, api.ErrorCodeEquipmentOutOfUseDate},
	{equipment.ErrHasCosts, http.StatusConflict, api.ErrorCodeEquipmentHasCosts},
	{equipment.ErrDates, http.StatusConflict, api.ErrorCodeEquipmentDates},
}

// refused answers err when it is one of the refusals and reports whether it was.
func refused(w http.ResponseWriter, r *http.Request, err error) bool {
	for _, f := range refusals {
		if errors.Is(err, f.err) {
			refuse(w, f, err)
			return true
		}
	}
	return false
}

// refuse answers a refusal: its code, with what the error names (what stands in the way, what a
// time meets) or the limit as parameters.
func refuse(w http.ResponseWriter, f refusal, err error) {
	var params map[string]any
	var named interface{ Params() map[string]any }
	switch {
	case errors.As(err, &named):
		params = named.Params()
	case f.code == api.ErrorCodeAuditLimit:
		params = map[string]any{"max": platform.MaxAuditLimit}
	}
	apierror.Refuse(w, f.status, f.code, params)
}

// failed answers a service error: a refusal with its code, not found, or 500.
func failed(w http.ResponseWriter, r *http.Request, err error) {
	if !refused(w, r, err) {
		fail(w, r, err)
	}
}

// refuseCode answers a refusal the handler finds itself and that no service error stands for.
func refuseCode(w http.ResponseWriter, status int, code api.ErrorCode) {
	apierror.Refuse(w, status, code, nil)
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

// refuseInvitation answers an invitation that cannot be accepted: 409 with the code of its status.
func refuseInvitation(w http.ResponseWriter, r *http.Request, status string) {
	code, ok := invitationRefusals[status]
	if !ok {
		fail(w, r, fmt.Errorf("server: an invitation refused with the unknown status %q", status))
		return
	}
	apierror.Refuse(w, http.StatusConflict, code, nil)
}
