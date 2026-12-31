import { expect, test } from "vitest";

import { catalogueEn, catalogueRu } from "./sections/catalogue";
import { equipmentEn, equipmentRu } from "./sections/equipment";
import { pointsEn, pointsRu } from "./sections/points";
import { rolesEn, rolesRu } from "./sections/roles";
import { staffEn, staffRu } from "./sections/staff";

// The toggle of every list and what it says when there is nothing: docs/web/design.md#patterns.
test("what is put away is named as the table of the design has it, in both languages", () => {
  expect([
    [catalogueEn.showOnlyHidden, catalogueRu.showOnlyHidden],
    [catalogueEn.nothingHidden, catalogueRu.nothingHidden],
    [pointsEn.showOnlyClosed, pointsRu.showOnlyClosed],
    [pointsEn.noClosed, pointsRu.noClosed],
    [staffEn.showOnlyFormer, staffRu.showOnlyFormer],
    [staffEn.noFormer, staffRu.noFormer],
    [rolesEn.showOnlyArchived, rolesRu.showOnlyArchived],
    [rolesEn.noArchived, rolesRu.noArchived],
    [equipmentEn.showOnlyOutOfUse, equipmentRu.showOnlyOutOfUse],
    [equipmentEn.nothingOutOfUse, equipmentRu.nothingOutOfUse],
  ]).toEqual([
    ["Show only hidden", "Показать только скрытые"],
    ["Nothing hidden", "Скрытых нет"],
    ["Show only closed", "Показать только закрытые"],
    ["No closed points", "Закрытых точек нет"],
    ["Show only former", "Показать только бывших"],
    ["No former employees", "Бывших сотрудников нет"],
    ["Show only archived", "Показать только архивные"],
    ["No archived roles", "Архивных ролей нет"],
    ["Show only out of use", "Показать только неиспользуемое"],
    ["Nothing out of use", "Неиспользуемого нет"],
  ]);
});
