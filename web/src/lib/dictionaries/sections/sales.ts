// The texts of the Sales section (task #1128): English first, Russian typed as the English, so a key missing in
// either fails the type check. Terms follow docs/web/languages.md#glossary: Sales — Продажи; New order / In
// progress / Completed — Новый заказ / В процессе / Завершённые. No explanations stand on these screens
// (docs/web/sales.md#sales). {n} marks a value filled in by fill().

export const salesEn = {
  tabs: {
    new: "New order",
    inProgress: "In progress",
    inProgressCount: "In progress {n}",
    completed: "Completed",
  },
  point: "Point",
  choosePoint: "Choose a point",
  noPoints: "No point sells here",
  pointsFailed: "The points could not be loaded",
};

export const salesRu: typeof salesEn = {
  tabs: {
    new: "Новый заказ",
    inProgress: "В процессе",
    inProgressCount: "В процессе {n}",
    completed: "Завершённые",
  },
  point: "Точка",
  choosePoint: "Выберите точку",
  noPoints: "Ни одна точка здесь не продаёт",
  pointsFailed: "Не удалось загрузить точки",
};
