// The Claude pages' texts (task #700, the consent page): English first, Russian typed as the
// English, so a key missing in either fails the type check. Terms follow
// docs/web/languages.md#glossary. {name} marks a value filled in by fill().

export const claudeEn = {
  consent: {
    title: "Let {application} read your data?",
    asks: "{application} asks to connect and returns to {host}",
    notYou: "Not you?",
    willRead: "It will read",
    everything:
      "Everything you see there: schedule, employees, calendars and pay",
    cannotChange: "It cannot change anything",
    allow: "Allow",
    cancel: "Cancel",
    disconnectLater: "Disconnect at any time in your menu, Claude",
    // A request refused on the page: the code's sentence follows it.
    refusedTitle: "Claude cannot connect",
    loadFailed: "The request could not be loaded",
    sendFailed: "Your answer could not be sent",
  },
};

export const claudeRu: typeof claudeEn = {
  consent: {
    title: "Разрешить {application} читать ваши данные?",
    asks: "{application} просит подключиться и вернётся на {host}",
    notYou: "Не вы?",
    willRead: "Будет читать",
    everything:
      "Всё, что вы видите там: расписание, сотрудников, календари и зарплату",
    cannotChange: "Ничего не может изменить",
    allow: "Разрешить",
    cancel: "Отмена",
    disconnectLater: "Отключить можно в любой момент в вашем меню, Claude",
    refusedTitle: "Claude не может подключиться",
    loadFailed: "Запрос не удалось загрузить",
    sendFailed: "Ваш ответ не удалось отправить",
  },
};
