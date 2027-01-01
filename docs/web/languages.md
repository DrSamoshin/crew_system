---
title: Languages
type: page
tags: [crew_system, web, ui, languages, i18n]
sources: []
related: [_index.md, design.md, sign-in.md, ../architecture.md, ../operations/organisation/organisations.md, design/screens/sign-in/_index.md, design/screens/organisation/_index.md, stock.md, catalogue.md, sales.md, economics.md]
updated: 2027-01-01
stable: false
---

# Languages

The web client speaks **English and Russian**. Decided 2026-12-19.

## Which language is shown

- **The choice lives in the browser only** — no field on the user, nothing in the API. On a new device
  the language is chosen again
- **On the first visit** the browser's language decides: Russian for a Russian browser, English for
  any other
- **The switcher** — the two languages written in themselves, "English · Русский", the current one
  marked:
  - **before signing in** — at the bottom of sign-in, an invitation, registration, no access and the
    Terms and Privacy pages
  - **inside the product** — in the user's menu: under the avatar on a desktop, at the bottom of the
    ☰ menu on a phone

## What is translated

- **Everything the product writes**: menus, titles, buttons, hints, messages, refusals, empty states,
  statuses, kinds of absence
- **Nothing stored in the database**: names of organisations, points, roles, events, cost categories
  and equipment, people's names, addresses — shown as they were entered. Decided 2026-12-25
- **The fixed roles keep their names in both languages**: Owner, and the platform's Base and
  Administrator
- **The payroll CSV is not translated**: English column names, numbers with a dot, the same file
  for every language — see [payroll](payroll.md#the-organisations-view). Decided 2026-12-19
- **Terms of Service and Privacy Policy are in English only**: one text each, shown in both
  languages; the consent line around their links is translated — see
  [sign-in](sign-in.md#sign-in). Decided 2026-12-19
- **The mock-ups are in English**; the Russian texts follow the [glossary](#glossary) for its terms,
  and everything else is translated in the same voice

## Errors from the server

The server knows no language, so **it answers a refusal or an error with a code and its
parameters**, never with text — for example `shifts_in_the_way` with the shifts. The web turns the
code into a sentence in the current language; a code the web does not know shows "Something went
wrong" in that language. Every text a person reads therefore lives in the web. Changes the public
API — see [architecture](../architecture.md#api). Decided 2026-12-19

- **Every answer that is not a success has one shape:** `{"code": "...", "params": {...}}`;
  `params` is absent when the code needs none
- **Every error gets a code**, the generic ones too: `invalid_request` (400), `sign_in_again` (401),
  `not_found` (404), `something_went_wrong` (500), next to the refusals such as
  `shifts_in_the_way`
- **The codes are listed as an enum in the API contract**, so the web knows every code it must
  write a sentence for
- **The refusals that already answer a status of their own** (the invitation's refusal and status)
  become codes in the same shape
- **A failed sign-in** is not an API answer but a browser navigation back from Google or Apple:
  the server redirects to the page with `?error=<code>` and the page writes the sentence — see
  [authentication](../operations/access/authentication.md#the-sign-in-flow)

## Formats

Dates, numbers and money follow the language of the interface, through the browser's `Intl`:

| | English | Русский |
|---|---|---|
| Date | 18 Dec 2026, Thu 17 Dec | 18 дек. 2026, чт 17 дек. |
| Money | €1,260.00 | 1 260,00 € |
| Time | 07:30–15:00 | 07:30–15:00 |

- **Time is 24-hour in both languages**, and **a week starts on Monday** in both
- Plural forms come from `Intl.PluralRules`: "1 смена, 2 смены, 5 смен"
- One currency per installation, as before; the web reads its code from the `currency` field of
  `/v1/me/organisations` — see
  [organisations](../operations/organisation/organisations.md#currency-is-an-environment-setting)

## Glossary

The terms every screen uses. A translation of anything else keeps to them.

| English | Русский |
|---|---|
| Mine | Моё |
| Schedule | Расписание |
| Employees | Сотрудники |
| Economics | Экономика |
| Payroll | Зарплата |
| Points | Точки |
| Settings | Настройки |
| Platform | Платформа |
| Organisation | Организация |
| Point | Точка |
| All points | Все точки |
| All roles | Все роли |
| Employee | Сотрудник |
| Role | Роль |
| Shift | Смена |
| Absence | Отсутствие |
| Paid vacation / Unpaid vacation / Sick leave | Оплачиваемый отпуск / Отпуск без оплаты / Больничный |
| Event | Событие |
| Salary / Hourly rate / Rate per shift / No pay | Оклад / Почасовая ставка / Ставка за смену / Без оплаты |
| On the pay choice (segmented control): Salary · Hourly · Per shift · No pay | На выборе оплаты (переключатель): Оклад · Почасовая · За смену · Без оплаты |
| In the salary / per shift | Входит в оклад / за смену |
| Labour of the point | Оплата труда точки |
| Taxes on pay | Налоги с зарплаты |
| Take-home / Total with taxes | На руки / Всего с налогами |
| Withheld from pay / Paid on top | Удерживается из зарплаты / Платит организация |
| Shared costs | Общие расходы |
| Month report | Итоги месяца |
| Costs / Cost | Расходы / Расход |
| Categories / Category (of costs) | Категории / Категория |
| Equipment | Оборудование |
| Write-off / Left / Useful life | Списание / Остаток / Срок использования |
| One-off / Recurring | Разовый / Постоянный |
| Month / Quarter / Half-year / Year (how often a cost repeats) | Месяц / Квартал / Полгода / Год |
| Take out of use / Out of use | Вывести из использования / Не используется |
| After distribution | После распределения |
| Working days | Рабочие дни |
| Vacation balance / Vacation norm | Остаток отпуска / Норма отпуска |
| Today / This month (choosing a period) | Сегодня / Этот месяц |
| Choose a week / Choose a month / Choose a day | Выберите неделю / Выберите месяц / Выберите день |
| Sales | Продажи |
| Requests / In progress / Shipments / Completed, the tabs of Sales | Заявки / В процессе / Отгрузки / Завершённые |
| New order | Новый заказ |
| For a point | Для точки |
| Send / Delivered / Not accepted | Отправить / Доставлен / Не принят |
| On site / Takeaway / Delivery | На месте / С собой / Доставка |
| Cash / Card / Transfer | Наличные / Карта / Перевод |
| Take payment / Paid and completed | Оплатить / Оплатить и завершить |
| Discount / Tag / Comment | Скидка / Маркер / Комментарий |
| Refund / Reason | Возврат / Причина |
| Refunded / Partly refunded | Возвращён / Частично возвращён |
| Consumable | Расходник |
| Sales to guests / Without a recipe | Продажи гостям / Без рецепта |
| Internal income / Goods from own points | Внутренний доход / Товары от своих точек |
| Audit log | Журнал действий |
| Working / Opens on … / Closed | Работает / Откроется … / Закрыта |
| Late / Left early / Did not come | Опоздал / Ушёл раньше / Не вышел |
| Linked / Invitation sent / No account | Аккаунт привязан / Приглашение отправлено / Нет аккаунта |
| None / View / Edit (rights) | Нет / Просмотр / Изменение |
| Connect / Disconnect (Claude) | Подключить / Отключить |
| Sign in / Sign out | Войти / Выйти |
| Invite / Invitation | Пригласить / Приглашение |
| Give a role | Назначить роль |
| Change from a date | Изменить с даты |
| Dismiss | Уволить |
| Archive | В архив |
| Assign (a shift) | Назначить смену |

Not translated: Owner, Base, Administrator, Crew.

## In the code

- **No translation library**: a typed dictionary per language in the web, with English as the one
  every key must exist in, and `Intl` for formats and plurals. Two languages need nothing more
- A text missing in Russian is a failed check, not a silent fallback to English

## Mock-ups

- [sign in phone russian](design/screens/sign-in/sign-in-phone-russian.png) — the Russian texts and the switcher before signing in
- [menu user menu with language desktop](design/screens/settings/menu-user-menu-with-language-desktop.png) — the switcher in the user's menu
- [menu organisation phone](design/screens/settings/menu-organisation-phone.png) — the switcher at the bottom of the ☰ menu
