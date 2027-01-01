---
title: Design
type: page
tags: [crew_system, web, ui, design-system, mock-ups]
sources: []
related: [_index.md, ../_index.md, ../_todo.md, design/_index.md, sign-in.md, organisation.md, staff.md, schedule.md, calendar.md, payroll.md, platform.md, languages.md, costs.md, stock.md, catalogue.md, economics.md]
updated: 2027-01-01
stable: false
---

# Design

How the web client looks, and how to read the mock-ups. Decided 2026-12-17: the mock-ups are the
single source of truth for the UI, as the pages of this topic are for behaviour.

## Two sources, each for its own part

| Question | Source |
|---|---|
| What a screen shows, what can be done on it, which right each action needs, which address it has | The screen's page: [sign-in](sign-in.md), [organisation](organisation.md), [staff](staff.md), [schedule](schedule.md), [calendar](calendar.md), [payroll](payroll.md), [platform](platform.md), [catalogue](catalogue.md), [stock](stock.md) |
| How it looks: layout, components, colours, type, spacing, states | The mock-ups in [design](design/_index.md) and this page |

- **They do not overlap.** A page says *what*; a mock-up shows *how*. Texts on the mock-ups — labels,
  hints, messages — are the texts to use
- **The data on the mock-ups is invented** — names, amounts, dates. Never copy it into code or tests
- **A mock-up that shows behaviour no page describes is not a decision.** Ask in a
  `type:clarification` issue instead of building it
- **The Sketch file is the source; PNG and this page are exports of it.** They are regenerated from
  Sketch after every change and never edited by hand. The Sketch file itself is not copied into the
  code repository — see [design](design/_index.md)
- **Agents work from the exports only.** The web and the backend are both built by agents in the
  cloud, where Sketch does not run; the PNG and this page are the whole contract. A detail they do
  not settle is asked in a `type:clarification` issue, never measured or guessed. Decided 2026-12-18

## How an implementer reads a screen

1. Open the screen's page and read its behaviour and rights
2. Follow its **Mock-ups** section to the PNG files — a phone version (390 px) and a desktop version
   (1440 px) for most screens
3. Build it from the tokens and components below, not by measuring pixels. Where a value is not
   listed here, take the nearest token
4. Check the states the screen needs — empty, loading, error, refused — against
   [states](design/screens/states/_index.md)

## Breakpoints

- **Phone layout below 768 px, desktop layout from 768 px.** The mock-ups show the two ends: 390 and
  1440
- **Sign-in, invitations and Mine are designed for a phone first**; every other section for a
  computer, and works on a phone — see [devices](_index.md#devices)

## Colours

Every colour is a named token. Use the names, never a raw hex. In Tailwind 4 declare them in
`@theme` as `--color-<group>-<name>`, for example `--color-accent-default`.

| Token | Hex | Used for |
|---|---|---|
| `bg/canvas` | `#FFFFFF` | Page and card background |
| `bg/subtle` | `#F9FAFB` | Side menu, table header, info panels |
| `bg/muted` | `#F3F4F6` | Segmented control track, neutral badge, closed day |
| `border/default` | `#E5E7EB` | Card and table borders, dividers |
| `border/control` | `#D1D5DB` | Input and secondary button borders |
| `text/primary` | `#111827` | Main text |
| `text/secondary` | `#4B5563` | Secondary text, inactive menu items |
| `text/muted` | `#9CA3AF` | Hints, meta lines, column headers |
| `accent/default` | `#2563EB` | Primary buttons, focus, today |
| `accent/subtle` | `#EFF6FF` | Active menu item, selected chips, shift cards |
| `accent/border` | `#BFDBFE` | Borders of accent surfaces |
| `accent/today` | `#F5F9FF` | Today's column in the schedule |
| `accent/text` | `#1D4ED8` | Links, active labels |
| `accent/disabled` | `#93C5FD` | Disabled primary button |
| `status/positive-bg` / `-text` | `#DCFCE7` / `#15803D` | Working, Linked, Used badges |
| `status/positive-surface` / `-border` | `#F0FDF4` / `#BBF7D0` | Success banners, "no shifts in the way" |
| `status/absence-bg` / `-text` | `#FEF3C7` / `#92400E` | Absences, warnings, "waits for an amount" |
| `status/warning-surface` / `-border` / `-strong` | `#FFFBEB` / `#FCD34D` / `#F59E0B` | Warning banners, absence dots |
| `status/missed-bg` / `-text` | `#FEE2E2` / `#B91C1C` | Did not come, danger text |
| `status/danger-surface` / `-border` | `#FEF2F2` / `#FECACA` | Refusals, errors |
| `status/danger-strong` / `-outline` | `#DC2626` / `#F87171` | Destructive buttons, invalid inputs |
| `status/event-bg` / `-text` / `-strong` | `#F5F3FF` / `#6D28D9` / `#7C3AED` | Events |
| `status/closed-bg` | `#F3F4F6` | A closed day in the schedule |
| `overlay/scrim` | `#111827` at 40 % | Behind dialogs and the phone menu |
| `platform/brand` | `#111827` | The platform's logo and its menu header |

## Type

Inter everywhere. Numbers in tables and amounts use tabular figures (`font-variant-numeric:
tabular-nums`).

**The font is served by the application itself** from the npm package
`@fontsource-variable/inter`, bundled by Vite: one variable font for every weight, no request to a
third party — loading it from Google Fonts would send every visitor's address to Google. Decided
2026-12-19

| Token | Size / weight | Used for |
|---|---|---|
| `display` | 30 / 700 | The main figure of a page: a total |
| `h1` | 22 / 600 | Page title |
| `h2` | 18–20 / 600 | Dialog title |
| `h3` | 16 / 600 | Section title, card title |
| `body-strong` | 14 / 600 | Row names, button labels |
| `body` | 14 / 400 | Text and inputs |
| `small` | 13 / 400 | Table cells, secondary text |
| `caption` | 12 / 400 | Hints, column headers (600) |
| `micro` | 11 / 600 | Badges, group labels in capitals |

## Spacing, radii, sizes

- **Spacing** on a 4 px grid: 4, 8, 12, 16, 20, 24, 32
- **Radii**: 6 controls and buttons, 8 small cards and segmented controls, 10 cards, 12 large cards
  and sheets, full for badges, chips and toggles
- **Desktop**: top bar 56, side menu 220, content from 32 px after the menu to 32 px from the right
  edge. **Phone**: side margins 20, top bar 56, the main action pinned to the bottom, on every list too
- **Controls**: inputs and buttons 36–44 high; table rows 52–64; dialogs 480–560 wide; drawers
  520–560 wide

## Components

Each is a symbol on the Symbols page of the Sketch file — see
[components](design/foundations/components.png).

| Component | Variants | Notes |
|---|---|---|
| Button | Primary, Secondary, Danger, Danger outline, Disabled | One primary button per view. Destructive actions are red |
| Input | Default, Focus, Error, Locked, Placeholder | A locked field shows a lock and a hint why |
| Select | As Input; with search, without search | One component for every choice from a list, with a list of its own and not the browser's — see [choosing from a list](#choosing-from-a-list). Its `chevron-down` stands 12 px from the right edge, in `text/muted`, and a long name is cut before it. Added 2026-12-25, its own list 2026-12-31 |
| Period | Week, Month | The period of a page between two arrows; the period itself opens a calendar — see [choosing a period](#choosing-a-period). Drawn on the screens, not on the Symbols page. Added 2026-12-30 |
| Badge | Positive, Info, Neutral, Warning, Danger | Statuses: right-aligned in a table row. An order: Refunded is Neutral, as Cancelled; Partly refunded is Warning. Added 2026-12-28. The mark Consumable is Neutral, as Ingredient. Added 2026-12-30 |
| Toggle | On, Off | Settings that apply at once; the filter [Show only hidden](#patterns) and the like |
| Segmented | Two to four options | Choices of one value: kind of absence, pay, None / View / Edit |
| Nav item | Default, Active | Side menu and phone menu |
| Table | Header, Row | A row opens its card; a chevron on the right says so |
| Banner | Info, Warning, Error, Success | Above content or inside a dialog |
| Card | — | Groups a part of a page: Details, Opening hours |
| Modal | Header, Footer | Footer: secondary on the left of primary, both on the right |
| Sheet | Grabber | The phone's bottom sheet |
| Empty state | — | Title, one line of help, the action that fills it |

**Icons: Lucide** (`lucide-react`), decided 2026-12-19. Outline icons on a 24 px grid, drawn at 16
px in text and controls and 20 px in the top bar and menus, stroke 1.75, in the colour of the text
beside them. The glyphs on the mock-ups (⌕, ✕, ›, ☰, ⌂, a lock) are placeholders for the Lucide icons
of the same meaning: `search`, `x`, `chevron-right`, `menu`, `store`, `lock`. Google and Apple
sign-in buttons use the providers' official assets.

## Patterns

- **Page header**: title on the left; the page's main action, period or point switcher on the right.
  Tabs under the title when a section has more than one view
- **Every list scrolls inside its block** on a desktop: the page header, the tabs, the search and filters and the head of the table stay in view, as
  the days do in the [schedule](schedule.md); so does a row of totals, at the bottom of the block. Decided 2026-12-31, was: the catalogue only
  - **A block of a list is at least 320 px high**: the head and some five to seven rows. A list shorter than that is as high as its rows, with no
    empty space under them
  - **A page that is one list**: the block reaches the bottom of the window and the page itself does not scroll. So are the catalogue, balances,
    orders, shipments, counts, limits, purchasing, completed orders, employees, roles, points, costs, equipment and the platform's lists. So is the page
    of one count, with its total in view
  - **A page of several blocks**: the blocks with long lists share the height of the window that is left in equal parts, each with not less than
    320 px, and each scrolls by itself. A list shorter than its part is as high as its rows, and what it leaves goes to the others. When they do not fit so,
    the page scrolls too. So are a card of the catalogue, a product at a point, settings, payroll, requests and the page of an order
  - **A report is shown whole** and the page scrolls: the month report and the profit of a [month](economics.md#profit) are read from top to bottom
  - **[New order](sales.md#new-order)**: the products scroll under the search and the categories, and the order at the right stays in view. **In progress**: the
    page scrolls, its cards are not a table
  - **Dialogs and drawers**: their whole content scrolls between the title and the buttons, with no block scrolling inside
  - **On a phone nothing scrolls inside a block**: the search and the filters stay at the top, the main action at the bottom, and the page
    scrolls between them
- **Lists**: a table on a desktop, cards on a phone, with the same fields
- **What is put away has a view of its own.** A list shows what is in use; a Toggle over it shows **only** what is hidden, closed, former, archived
  or out of use, and never both together: whoever looks for a hidden thing is hindered by the rest. It is off when the page is opened from the menu. Search, filters
  and sums go on working on what is shown; with nothing there the list says so in words of its
  own, a title alone; a search or filter that fits nothing has the usual words for no match. One component in every list: on a desktop beside the
  filters or the page's action, on a phone on a line of its own above the list and under the filters. Decided 2026-12-31, was: the rest was added to the list

  | List | Toggle | По-русски | When there is nothing |
  |---|---|---|---|
  | Catalogue | Show only hidden | Показать только скрытые | Nothing hidden / Скрытых нет |
  | Categories of the catalogue | Show only hidden | Показать только скрытые | Nothing hidden / Скрытых нет |
  | Points | Show only closed | Показать только закрытые | No closed points / Закрытых точек нет |
  | Employees | Show only former | Показать только бывших | No former employees / Бывших сотрудников нет |
  | Roles | Show only archived | Показать только архивные | No archived roles / Архивных ролей нет |
  | Equipment | Show only out of use | Показать только неиспользуемое | Nothing out of use / Неиспользуемого нет |

- **A list remembers how it was looked at.** The search, the filters, the toggle and the tab of a list stand in the address of the page. Opening a
  card and coming back — by the browser's Back or by the link over the card — brings the same list, scrolled to where it was. A reload keeps it, and a
  link sent to somebody opens the same view. Opened from the menu, a list starts with nothing chosen. Holds for every list with a search or
  filters. Decided 2026-12-31
- **Dialogs**: a centred modal for a short form or a confirmation; a drawer from the right for a long
  form (a point, a role). On a phone a full-screen page for a form and a bottom sheet for a
  confirmation, with the main action pinned to the bottom. **One dialog is almost as large as the screen**, 24 px from every edge:
  [New order](sales.md#new-order), which needs the room for its products. Decided 2027-01-01
- **Refusals**: a red block names what is in the way — which shifts, which day — and how to clear
  it; the primary button stays disabled. Never a bare "not allowed"
- **Destructive actions**: red, confirmed in a dialog that says what stays and what goes. The
  heaviest — deactivating an organisation — is confirmed by typing its name
- **Empty states**: a dashed panel with a title, one line of help and the action that fills it — see
  [states](design/screens/states/_index.md)
- **Loading**: skeleton rows in the shape of the content, never a spinner over a whole page. **Errors**:
  a red panel with what failed and Try again
- **Money**: right-aligned in tables, tabular figures. Amounts are shown only with the
  right that allows them; without it the column is absent, not empty
- **Dates, times and money** follow the language of the interface; the mock-ups show the English
  forms — `18 Dec 2026`, `Thu 17 Dec`, `€1,260.00` — and [languages](languages.md) the Russian ones.
  Time is 24-hour, on the point's clock where a point is involved
- **Today** is marked in the accent colour wherever days are shown

## Choosing a period

One component wherever a page shows a week, a month or a day: the [schedule](schedule.md), the [calendars](calendar.md), the
[payroll](payroll.md) with an employee's calculation and My pay, the [month report and costs](costs.md). Decided 2026-12-30: with
arrows alone, three months back was thirteen presses.

- **The arrows stay** and move by one week or one month
- **The period between them is a button** that opens the calendar: under it on a desktop, as a bottom sheet on a phone. It opens at the
  period shown. A choice applies at once and closes it; Escape, a press outside and ✕ on the sheet close it with nothing changed
- **A week is chosen from days**: a month of six rows, Monday first, the days of the neighbouring months in `text/muted`. The week shown
  is filled, the one under the pointer is tinted, and pressing any day opens its week. On a phone that day is chosen in the strip too.
  The arrows here turn the months, and change nothing on the page
- **The name of the month opens the twelve months** of its year, where the arrows turn the years; a month chosen there comes back to its
  days
- **A month is chosen from the twelve months** at once, with no days
- **A day is chosen from the same days as a week**: the chosen day is filled, and pressing a day opens it. It is titled Choose a day and
  has Today at the bottom. Used in [Completed](sales.md#completed). Decided 2026-12-31
- **Today**, or **This month**, at the bottom goes to the current one. Today and the current month are in the accent colour, on the same
  clock as on the page
- **No period is closed to choosing**, past or future, as with the arrows
- **From the keyboard**: arrow keys move between days or months, Page Up and Page Down turn the page, Enter chooses

A date in a form — an absence, a cost, a supply — keeps the browser's own field.

## Choosing from a list

**One component, Select, for every drop-down list of the application**, in forms, dialogs and filters. The browser's own list is
used nowhere. Decided 2026-12-31. It looks and works the same everywhere; one setting turns the typing off.

| | With search | Without search |
|---|---|---|
| **For** | What the organisation has: products, ingredients, consumables, categories, employees, roles, points. And the long lists of the system: a timezone, an action in the audit log | The short lists of the system: a unit, a type of order, a way of payment, a period |
| **The field** | Typing in it narrows the list | Shows the choice, nothing is typed |

- **With search it is still a list first**: a press opens all of it, with the current choice ticked and in view. Typing keeps what
  contains the text anywhere in the name, in any case; the text found is not marked. Nothing fits: "Nothing found"
- **Typed text is not a value.** Leaving the field without a choice brings back what was chosen. Where a new thing may be added, that is an action of
  its own beside the field, not typed text. **The [fields of a product](catalogue.md#a-similar-card) are the one exception**: when no value has the typed name, in any letter
  case, the last row is "Add “Rwanda”", and pressing it chooses the new value. Decided 2026-12-31
- **On a desktop** the list stands under the field, as wide as it, up to eight rows, and scrolls inside; above the field when there is no
  room below. **On a phone** it is a bottom sheet with the name of the field, the search at its top, and the list under it; without search the sheet
  has the list alone
- **An empty choice** — "All categories", "Not chosen" — stands first and stays there while nothing is typed
- **A second line** in `text/muted` may say more about a choice, such as the category of a product
- **From the keyboard**: arrow down or typing opens it, arrows move, Enter chooses, Escape closes it with nothing changed and leaves the dialog open
- Locked, invalid and disabled are as in Input. Segmented stays for two to four choices that are all in view

## Changing the design

Change the Sketch file, export the changed frames to PNG, update this page if a token or component
changed, and link new screens from their pages. A new screen without a mock-up is designed first.
