// The Costs tab's texts (task #581): English first, Russian typed as the English, so a key missing
// in either fails the type check. Terms follow docs/web/languages.md#glossary. {name} marks a value
// filled in by fill(); a count's texts come in the plural forms, used with pluralText(), and English
// fills few and many like other. Names of costs, categories and points are shown as entered.

export const costsEn = {
  loadFailed: "The costs could not be loaded",
  allPointsAndShared: "All points and shared",
  allPoints: "All points",
  shared: "Shared",
  allCategories: "All categories",
  point: "Point",
  category: "Category",
  cost: "Cost",
  for: "For",
  when: "When",
  amount: "Amount",
  inMonth: "In {month}",
  total: "Total",
  costCount: {
    one: "{count} cost in {month}",
    few: "{count} costs in {month}",
    many: "{count} costs in {month}",
    other: "{count} costs in {month}",
  },
  none: "No costs in {month}",
  noneHelp: "Costs that reach the month show here.",
  // How often a recurring cost repeats, by its period in months.
  period: {
    1: "Monthly",
    3: "Quarterly",
    6: "Half-yearly",
    12: "Yearly",
  },
  since: "{period} since {date}",
  fromTo: "{period}, {from} – {to}",
};

export const costsRu: typeof costsEn = {
  loadFailed: "Не удалось загрузить расходы",
  allPointsAndShared: "Все точки и общие",
  allPoints: "Все точки",
  shared: "Общий",
  allCategories: "Все категории",
  point: "Точка",
  category: "Категория",
  cost: "Расход",
  for: "Чей",
  when: "Когда",
  amount: "Сумма",
  inMonth: "За {month}",
  total: "Итого",
  costCount: {
    one: "{count} расход за {month}",
    few: "{count} расхода за {month}",
    many: "{count} расходов за {month}",
    other: "{count} расхода за {month}",
  },
  none: "За {month} расходов нет",
  noneHelp: "Здесь показываются расходы, которые приходятся на месяц.",
  period: {
    1: "Ежемесячно",
    3: "Ежеквартально",
    6: "Раз в полгода",
    12: "Ежегодно",
  },
  since: "{period} с {date}",
  fromTo: "{period}, {from} – {to}",
};
