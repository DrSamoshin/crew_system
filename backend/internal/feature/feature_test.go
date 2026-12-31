package feature

import "testing"

func TestSignInIsOnInProduction(t *testing.T) {
	if !Production().SignIn {
		t.Fatal("Production().SignIn = false, want true since the sign_in release task #80")
	}
}

func TestOrgsIsOnInProduction(t *testing.T) {
	if !Production().Orgs {
		t.Fatal("Production().Orgs = false, want true since the orgs release task #92")
	}
}

func TestPlatformAdminIsOnInProduction(t *testing.T) {
	if !Production().PlatformAdmin {
		t.Fatal("Production().PlatformAdmin = false, want true since the platform_admin release task #99")
	}
}

func TestPointsIsOnInProduction(t *testing.T) {
	if !Production().Points {
		t.Fatal("Production().Points = false, want true since the points release task #106")
	}
}

func TestSettingsIsOnInProduction(t *testing.T) {
	if !Production().Settings {
		t.Fatal("Production().Settings = false, want true since the settings release task #111")
	}
}

func TestRolesIsOnInProduction(t *testing.T) {
	if !Production().Roles {
		t.Fatal("Production().Roles = false, want true since the roles release task #117")
	}
}

func TestStaffIsOnInProduction(t *testing.T) {
	if !Production().Staff {
		t.Fatal("Production().Staff = false, want true since the staff release task #128")
	}
}

func TestShiftsIsOnInProduction(t *testing.T) {
	if !Production().Shifts {
		t.Fatal("Production().Shifts = false, want true since the shifts release task #139")
	}
}

func TestPayrollIsOnInProduction(t *testing.T) {
	if !Production().Payroll {
		t.Fatal("Production().Payroll = false, want true since the payroll release task #148")
	}
}

func TestAbsencesIsOnInProduction(t *testing.T) {
	if !Production().Absences {
		t.Fatal("Production().Absences = false, want true since the absences release task #158")
	}
}

func TestCalendarIsOnInProduction(t *testing.T) {
	if !Production().Calendar {
		t.Fatal("Production().Calendar = false, want true since the calendar release task #166")
	}
}

func TestPayrollPartsIsOnInProduction(t *testing.T) {
	if !Production().PayrollParts {
		t.Fatal("Production().PayrollParts = false, want true since the payroll_parts release task #289")
	}
}

func TestPayOneWayIsOnInProduction(t *testing.T) {
	if !Production().PayOneWay {
		t.Fatal("Production().PayOneWay = false, want true since the pay_one_way release task #326")
	}
}

func TestAbsenceClearsShiftsIsOnInProduction(t *testing.T) {
	if !Production().AbsenceClearsShifts {
		t.Fatal("Production().AbsenceClearsShifts = false, want true since the absence_clears_shifts release task #332")
	}
}

func TestMyVacationBalanceIsOnInProduction(t *testing.T) {
	if !Production().MyVacationBalance {
		t.Fatal("Production().MyVacationBalance = false, want true since the my_vacation_balance release task #337")
	}
}

func TestLandingIsOnInProduction(t *testing.T) {
	if !Production().Landing {
		t.Fatal("Production().Landing = false, want true since the landing release task #342")
	}
}

func TestLanguagesIsOnInProduction(t *testing.T) {
	if !Production().Languages {
		t.Fatal("Production().Languages = false, want true since the languages release task #361")
	}
}

func TestCurrencyIsOnInProduction(t *testing.T) {
	if !Production().Currency {
		t.Fatal("Production().Currency = false, want true since the currency release task #380")
	}
}

func TestMeIsOnInProduction(t *testing.T) {
	if !Production().Me {
		t.Fatal("Production().Me = false, want true since the me release task #385")
	}
}

func TestMeEmailIsOnInProduction(t *testing.T) {
	if !Production().MeEmail {
		t.Fatal("Production().MeEmail = false, want true since the me_email release task #406")
	}
}

func TestPointCloseNamesEmployeeIsOnInProduction(t *testing.T) {
	if !Production().PointCloseNamesEmployee {
		t.Fatal("Production().PointCloseNamesEmployee = false, want true since the point_close_names_employee release task #419")
	}
}

func TestScheduleDetailsIsOnInProduction(t *testing.T) {
	if !Production().ScheduleDetails {
		t.Fatal("Production().ScheduleDetails = false, want true since the schedule_details release task #441")
	}
}

func TestAuditFiltersIsOnInProduction(t *testing.T) {
	if !Production().AuditFilters {
		t.Fatal("Production().AuditFilters = false, want true since the audit_filters release task #464")
	}
}

func TestDeleteEmployeeIsOnInProduction(t *testing.T) {
	if !Production().DeleteEmployee {
		t.Fatal("Production().DeleteEmployee = false, want true since the delete_employee release task #496")
	}
}

func TestShiftsEveryPayIsOnInProduction(t *testing.T) {
	if !Production().ShiftsEveryPay {
		t.Fatal("Production().ShiftsEveryPay = false, want true since the shifts_every_pay release task #518")
	}
}

func TestScheduleAllPointsIsOnInProduction(t *testing.T) {
	if !Production().ScheduleAllPoints {
		t.Fatal("Production().ScheduleAllPoints = false, want true since the schedule_all_points release task #563")
	}
}

func TestScheduleOneRoleIsOnInProduction(t *testing.T) {
	if !Production().ScheduleOneRole {
		t.Fatal("Production().ScheduleOneRole = false, want true since the schedule_one_role release task #620")
	}
}

func TestCostsIsOnInProduction(t *testing.T) {
	if !Production().Costs {
		t.Fatal("Production().Costs = false, want true since the costs release task #585")
	}
}

func TestEquipmentIsOnInProduction(t *testing.T) {
	if !Production().Equipment {
		t.Fatal("Production().Equipment = false, want true since the equipment release task #599")
	}
}

func TestMonthReportIsOnInProduction(t *testing.T) {
	if !Production().MonthReport {
		t.Fatal("Production().MonthReport = false, want true since the month_report release task #606")
	}
}

func TestCostPointsOfferedIsOnInProduction(t *testing.T) {
	if !Production().CostPointsOffered {
		t.Fatal("Production().CostPointsOffered = false, want true since the cost_points_offered release task #660")
	}
}

func TestClaudeIsOnInProduction(t *testing.T) {
	if !Production().Claude {
		t.Fatal("Production().Claude = false, want true since the claude release task #703")
	}
}

func TestPayTaxesIsOnInProduction(t *testing.T) {
	if !Production().PayTaxes {
		t.Fatal("Production().PayTaxes = false, want true since the pay_taxes release task #748")
	}
}

func TestCatalogueIsOnInProduction(t *testing.T) {
	if !Production().Catalogue {
		t.Fatal("Production().Catalogue = false, want true since the catalogue release task #774")
	}
}

func TestStockIsOnInProduction(t *testing.T) {
	if !Production().Stock {
		t.Fatal("Production().Stock = false, want true since the stock release task #789")
	}
}

func TestOrdersToStockIsOnInProduction(t *testing.T) {
	if !Production().OrdersToStock {
		t.Fatal("Production().OrdersToStock = false, want true since the orders_to_stock release task #802")
	}
}

func TestShipmentsIsOnInProduction(t *testing.T) {
	if !Production().Shipments {
		t.Fatal("Production().Shipments = false, want true since the shipments release task #818")
	}
}

func TestIngredientsReportIsOnInProduction(t *testing.T) {
	if !Production().IngredientsReport {
		t.Fatal("Production().IngredientsReport = false, want true since the ingredients_report release task #825")
	}
}

func TestPackContentsIsOnInProduction(t *testing.T) {
	if !Production().PackContents {
		t.Fatal("Production().PackContents = false, want true since the pack_contents release task #991")
	}
}

func TestConversionIsOnInProduction(t *testing.T) {
	if !Production().Conversion {
		t.Fatal("Production().Conversion = false, want true since the conversion release task #1001")
	}
}

func TestStockLimitsIsOnInProduction(t *testing.T) {
	if !Production().StockLimits {
		t.Fatal("Production().StockLimits = false, want true since the stock_limits release task #1020")
	}
}

func TestRestockingIsOnInProduction(t *testing.T) {
	if !Production().Restocking {
		t.Fatal("Production().Restocking = false, want true since the restocking release task #1040")
	}
}

func TestConsumablesIsOnInProduction(t *testing.T) {
	if !Production().Consumables {
		t.Fatal("Production().Consumables = false, want true since the consumables release task #1138")
	}
}

func TestDiscountsAndTagsIsOnInProduction(t *testing.T) {
	if !Production().DiscountsAndTags {
		t.Fatal("Production().DiscountsAndTags = false, want true since the discounts_and_tags release task #1139")
	}
}

func TestSalesIsOnInProduction(t *testing.T) {
	if !Production().Sales {
		t.Fatal("Production().Sales = false, want true since the sales release task #1140")
	}
}

func TestLimitsTabAndCardIsOnInProduction(t *testing.T) {
	if !Production().LimitsTabAndCard {
		t.Fatal("Production().LimitsTabAndCard = false, want true since the limits_tab_and_card release task #1236")
	}
}

func TestCatalogueCardClearIsOnInProduction(t *testing.T) {
	if !Production().CatalogueCardClear {
		t.Fatal("Production().CatalogueCardClear = false, want true since the catalogue_card_clear release task #1250")
	}
}

func TestSelectOwnListIsOnInProduction(t *testing.T) {
	if !Production().SelectOwnList {
		t.Fatal("Production().SelectOwnList = false, want true since #1257")
	}
}

func TestCatalogueListScrollsIsOnInProduction(t *testing.T) {
	if !Production().CatalogueListScrolls {
		t.Fatal("Production().CatalogueListScrolls = false, want true since its only task #1266")
	}
}

func TestMonthEconomicsIsOnInProduction(t *testing.T) {
	if !Production().MonthEconomics {
		t.Fatal("Production().MonthEconomics = false, want true since the month_economics release task #1317")
	}
}

func TestVATIsOnInProduction(t *testing.T) {
	if !Production().VAT {
		t.Fatal("Production().VAT = false, want true since the vat release task #1323")
	}
}

func TestCategoryFieldsIsOnInProduction(t *testing.T) {
	if !Production().CategoryFields {
		t.Fatal("Production().CategoryFields = false, want true since the category_fields release task #1335")
	}
}
