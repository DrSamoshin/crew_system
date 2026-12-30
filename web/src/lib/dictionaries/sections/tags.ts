// The texts of the tags list in Settings (task #1114): English first, Russian typed as the English, so a
// key missing in either fails the type check. Terms follow docs/web/languages.md#glossary: Tag — Маркер.
// {name} marks a value filled in by fill().

export const tagsEn = {
  title: "Tags",
  add: "Add",
  rename: "Rename",
  hide: "Hide",
  showAgain: "Show again",
  delete: "Delete",
  hidden: "Hidden",
  none: "No tags yet. An order of a guest takes its tags from this list.",
  newTag: "New tag",
  renameTag: "Rename the tag",
  name: "Name",
  cancel: "Cancel",
  save: "Save",
  opens: "Open {name}",
  deleteTitle: "Delete {name}?",
  deleteText: "No order carries it, so it is deleted for good.",
  loadFailed: "Tags could not be loaded",
};

export const tagsRu: typeof tagsEn = {
  title: "Маркеры",
  add: "Добавить",
  rename: "Переименовать",
  hide: "Скрыть",
  showAgain: "Показать снова",
  delete: "Удалить",
  hidden: "Скрыт",
  none: "Маркеров пока нет. Заказ гостя берёт маркеры из этого списка.",
  newTag: "Новый маркер",
  renameTag: "Переименовать маркер",
  name: "Название",
  cancel: "Отмена",
  save: "Сохранить",
  opens: "Открыть {name}",
  deleteTitle: "Удалить {name}?",
  deleteText: "Ни один заказ его не несёт, поэтому он удаляется насовсем.",
  loadFailed: "Не удалось загрузить маркеры",
};
