---
title: Points, Settings and Roles
type: page
tags: [crew_system, web, ui, points, settings, roles]
sources: []
related: [../operations/staff/pay-taxes.md, ../operations/economics/costs.md, costs.md, _index.md, staff.md, ../operations/points/points.md, ../operations/organisation/organisations.md, ../operations/access/memberships.md, ../operations/access/rights-and-roles.md, platform.md, design.md, design/screens/organisation/_index.md, design/screens/states/_index.md, design/screens/points/_index.md, design/screens/roles/_index.md, design/screens/settings/_index.md, ../operations/points/capabilities.md, sales.md, ../operations/discounts/directory.md, ../operations/selling/tags.md, economics.md]
updated: 2027-01-02
stable: false
---

# Points, Settings and Roles

Screens 4 to 6 of the [web](_index.md). Decided 2026-12-13. Since 2026-12-17 Points and Settings
are sections of the side menu of their own, and Roles is a tab of the Employees section — see
[the frame](_index.md#the-frame).

## Points

`/orgs/{org_id}/points` — `points.view` to see, `points.edit` to change — see
[points](../operations/points/points.md).

- **The list**: name, address and status — opens on a date, working, closed since a date. Hours and
  timezone are read on the point's card, not in the list (2026-12-17). Closed points are hidden by
  default and seen alone with [Show only closed](design.md#patterns)
- **Creating a point**: name, address, timezone — the browser's by default — opening date and
  opening hours, set per weekday as open from and to, or closed
- **A point's card**:
  - **Name and address** change freely
  - **Timezone** changes only before the point opens: after that a change would move the boundaries
    of days already past
  - **Opening date** changes only while it is in the future
  - **Hours** — the current ones, "change from a date" (today or later) and their history
  - **Close the point** — a closing date of today or later, confirmed; refused while shifts exist on
    or after that date, which are named one per line: day, employee and time, "31 Dec · Anna
    Petraitė · 07:30–15:00". **A closed point does not
    reopen**; a coffee shop working again is a new point
  - **Closing is also refused** while recurring costs run past the closing date or equipment stands
    there; each is named with a link: a cost opens the Costs tab filtered by the point, in the month of
    the closing date, since a cost has no page of its own — see
    [costs](../operations/economics/costs.md#closing-a-point). Decided 2026-12-25
  - **Costs and equipment** — links to those of the point, with `costs.view` there — see
    [costs](costs.md#from-a-points-card). Added 2026-12-25
  - **Orders** — which [types](../operations/points/capabilities.md) the point works with: on site, takeaway,
    shipment, to stock, each on or off, changed with `points.edit`. Also in the dialog of a new point, all off by default.
    Decided 2026-12-27

## Settings

`/orgs/{org_id}/settings` — `settings.view` to see, `settings.edit` to change — see
[organisations](../operations/organisation/organisations.md#settings-are-columns-and-are-data).

- **Name** changes freely
- **Vacation norm** — the current one, "change from a date" (today or later) and its history, with a
  note that a new norm counts only from its date
- **Taxes on pay** — under the same rights as the rest of the page. The list in force: name, rate, who pays, and under it an example, "Take-home
  €1,000.00 costs €1,565.12". **Change from a month** opens the whole list to edit — add, change, remove a
  line — with the month, this one by default; for a past or present month the dialog names the months it
  recalculates. Save waits for at least one line. The
  history keeps every list, and Delete for one entered by mistake. With no list the
  section says that pay is counted without taxes and offers to add them — see
  [taxes on pay](../operations/staff/pay-taxes.md).

- **Discounts** — the list a till chooses from: a name and a percentage or a sum; Add, Change, Hide, and Delete for an unused one.
  See [discounts](../operations/discounts/directory.md). Added 2026-12-30
- **Tags** — the list for orders: Add, Rename, Hide, and Delete for an unused one. See
  [tags](../operations/selling/tags.md). Added 2026-12-30

- **Tax**, **VAT** and **Card fee** — in force from a month, with their history. See [economics](economics.md#settings). Added 2026-12-31

Deactivating an organisation is not here: the platform does it — see [platform](platform.md).

## Roles

`/orgs/{org_id}/roles` — `roles.view` to see, `roles.edit` to change — see
[memberships](../operations/access/memberships.md#roles).

- **The list**: name, level (organisation or point), how many employees hold it now, default pay.
  Owner comes first, marked as a role whose rights do not change
- **Creating a role and its editor**:
  - **Name**
  - **Level** — organisation or point, chosen when the role is created and fixed after: whether it is
    given on points depends on it, and employees already hold it
  - **Rights**, grouped by feature, each as none, view or edit. Features of the role's level and below are
    offered: an organisation role gets organisation and point features — a `point.*` right in it
    reaches every point — and a point role gets point features only. A right the editor does not hold is shown disabled with a note: a role is assembled only
    from rights its author holds
  - **Under the name of every right stands what it is about**, in a role of either level — see [the texts](#what-a-right-says-of-itself). Decided 2027-01-02, was:
    only in a role of a point
  - **Default pay** — a choice of Salary, Hourly rate, Rate per shift or No pay, one of them (rate per shift added 2026-12-20); No pay is for a role that only gives access, such as Owner or an outside accountant, and its shifts cost nothing — with a note that it is the default
    for new assignments and changes nobody's current pay
  - **Changing rights warns** how many employees hold the role and that the new rights apply to them
    at once
- **Removing a role**:
  - **A role nobody has ever held is deleted**
  - **A role with a history is archived**: it is no longer offered when roles are given, and the
    assignments it has run on to their end. It cannot be deleted, because past assignments and payroll
    refer to it. The list shows archived roles alone with [Show only archived](design.md#patterns)

### What a right says of itself

The text says what the right is about; what None, View and Edit mean is clear from their names. Rights of a point have the same text in a role of a point and in
a role of the organisation. The mock-ups of a role of the organisation were drawn before it and show none. A new right comes with its name and its text in both languages. Decided 2027-01-02.

**Rights of the organisation**

| Right | Name | Text | In Russian |
|---|---|---|---|
| `org.points` | Points | The list of points, their addresses and hours | **Точки** — Список точек, их адреса и часы работы |
| `org.settings` | Settings | The name and settings of the organisation, taxes and the vacation norm | **Настройки** — Название и настройки организации, налоги и норма отпуска |
| `org.roles` | Roles | Roles, their rights and default pay | **Роли** — Роли, их права и оплата по умолчанию |
| `org.staff` | Employees | All employees, their roles and invitations, without amounts | **Сотрудники** — Все сотрудники, их роли и приглашения, без сумм |
| `org.absences` | Absences | Vacations and sick leaves of employees, without amounts | **Отсутствия** — Отпуска и больничные сотрудников, без сумм |
| `org.events` | Events | Events and their participants | **События** — События и их участники |
| `org.payroll` | Payroll | Pay and rates of all employees | **Зарплата** — Зарплата и ставки всех сотрудников |
| `org.costs` | Costs | Shared costs, categories and equipment of the organisation | **Расходы** — Общие расходы, категории и оборудование организации |
| `org.claude` | Claude | Claude reads what the role sees in the organisation | **Claude** — Claude читает то, что роль видит в организации |
| `org.catalog` | Catalogue | Products, categories and recipes | **Каталог** — Товары, категории и рецепты |

**Rights of a point**

| Right | Name | Text | In Russian |
|---|---|---|---|
| `point.staff` | Employees | Employees and their roles at the point | **Сотрудники** — Сотрудники и их роли на точке |
| `point.shifts` | Shifts | The point's schedule | **Смены** — Расписание точки |
| `point.payroll` | Payroll | Pay and labour of the point | **Зарплата** — Зарплата и оплата труда точки |
| `point.costs` | Costs | Costs and equipment of the point | **Расходы** — Расходы и оборудование точки |
| `point.claude` | Claude | Claude reads what the role sees at the point | **Claude** — Claude читает то, что роль видит на точке |
| `point.stock` | Stock | Balances, supplies, orders to stock and receiving | **Склад** — Остатки, поставки, заказы на склад и приёмка |
| `point.sales` | Sales | Requests to the point, orders, payment, shipments and refunds | **Продажи** — Заявки к точке, заказы, оплата, отгрузки и возвраты |
| `point.purchasing` | Purchasing | Restock requests of the point, deciding them and setting limits | **Закупки** — Заявки точки на пополнение, решения по ним и лимиты |
| `point.inventory` | Counts | Counting the stock of the point and applying the count | **Пересчёты** — Пересчёт склада точки и его применение |
| `point.prices` | Prices | Costs, internal and external prices of the point | **Цены** — Себестоимость, внутренние и внешние цены точки |

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [point change hours from a date desktop](design/screens/points/point-change-hours-from-a-date-desktop.png)
- [point close refused desktop](design/screens/points/point-close-refused-desktop.png)
- [points list desktop](design/screens/points/points-list-desktop.png)
- [points list phone](design/screens/points/points-list-phone.png)
- [points new point desktop](design/screens/points/points-new-point-desktop.png)
- [points new point phone](design/screens/points/points-new-point-phone.png)
- [points point card desktop](design/screens/points/points-point-card-desktop.png)
- [points point card phone scrolled page](design/screens/points/points-point-card-phone-scrolled-page.png)
- [employees role editor desktop](design/screens/roles/employees-role-editor-desktop.png)
- [employees role editor phone](design/screens/roles/employees-role-editor-phone.png)
- [employees roles tab desktop](design/screens/roles/employees-roles-tab-desktop.png)
- [employees roles tab phone](design/screens/roles/employees-roles-tab-phone.png)
- [new role organisation level desktop](design/screens/roles/new-role-organisation-level-desktop.png)
- [settings add a discount desktop](design/screens/settings/settings-add-a-discount-desktop.png)
- [settings add a discount phone](design/screens/settings/settings-add-a-discount-phone.png)
- [settings change vacation norm desktop](design/screens/settings/settings-change-vacation-norm-desktop.png)
- [settings desktop](design/screens/settings/settings-desktop.png)
- [settings discounts and tags desktop](design/screens/settings/settings-discounts-and-tags-desktop.png)
- [settings discounts and tags phone](design/screens/settings/settings-discounts-and-tags-phone.png)
- [settings phone](design/screens/settings/settings-phone.png)
- [settings taxes on pay change desktop](design/screens/settings/settings-taxes-on-pay-change-desktop.png)
- [settings taxes on pay change phone](design/screens/settings/settings-taxes-on-pay-change-phone.png)
- [settings taxes on pay desktop](design/screens/settings/settings-taxes-on-pay-desktop.png)
- [settings taxes on pay phone](design/screens/settings/settings-taxes-on-pay-phone.png)
- [empty no points yet desktop](design/screens/states/empty-no-points-yet-desktop.png)
