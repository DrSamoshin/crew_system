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
  // My Claude (task #701): how to connect and the user's connections. See docs/web/claude.md#my-claude.
  mine: {
    menu: "Claude",
    title: "Claude",
    subtitle:
      "Ask Claude about your organisation. It reads what you see and changes nothing",
    subtitleShort: "It reads what you see and changes nothing",
    howTo: "How to connect",
    step1: "In Claude open Settings, Connectors and add a custom connector",
    step2: "Paste the address below and connect",
    step2Short: "Paste the address and connect",
    step3: "Sign in here and press Allow",
    address: "Address",
    copy: "Copy",
    copyTheAddress: "Copy the address",
    copied: "Copied",
    copyFailed: "Copy did not work: select the address and copy it",
    works: "Works in the Claude app and in Claude Code",
    connections: "Connections",
    none: "Nothing is connected yet",
    since: "Since {date}",
    lastUsed: "last used {when}",
    notUsed: "not used yet",
    today: "today, {time}",
    reads: "Reads {organisations}",
    disconnect: "Disconnect",
    disconnectTitle: "Disconnect {application}?",
    disconnectText:
      "{application} stops reading your organisations at once. You can connect it again while a role of yours holds the Claude right.",
    cancel: "Cancel",
    endsByItself: "A connection not used for 30 days ends by itself",
    loadFailed: "Your connections could not be loaded",
    notAvailable:
      "Claude is not available to you: no role of yours holds the Claude right",
  },
  // Claude on an employee's card (task #702). See docs/web/claude.md#on-an-employees-card.
  card: {
    title: "Claude",
    since: "Connected since {date}",
    lastUsed: "Last used {when}",
    notUsed: "Not used yet",
    today: "today, {time}",
    disconnect: "Disconnect Claude",
    disconnectShort: "Disconnect",
    disconnectTitle: "Disconnect {name}’s Claude?",
    disconnectText:
      "Claude stops reading this organisation for {name}, in every application they connected. They can connect again while a role of theirs holds the Claude right.",
    cancel: "Cancel",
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
  mine: {
    menu: "Claude",
    title: "Claude",
    subtitle:
      "Спрашивайте Claude о вашей организации. Он читает то, что видите вы, и ничего не меняет",
    subtitleShort: "Читает то, что видите вы, и ничего не меняет",
    howTo: "Как подключить",
    step1: "В Claude откройте Настройки, Коннекторы и добавьте свой коннектор",
    step2: "Вставьте адрес ниже и подключитесь",
    step2Short: "Вставьте адрес и подключитесь",
    step3: "Войдите здесь и нажмите Разрешить",
    address: "Адрес",
    copy: "Копировать",
    copyTheAddress: "Копировать адрес",
    copied: "Скопировано",
    copyFailed: "Не удалось скопировать: выделите адрес и скопируйте его",
    works: "Работает в приложении Claude и в Claude Code",
    connections: "Подключения",
    none: "Пока ничего не подключено",
    since: "С {date}",
    lastUsed: "последний раз {when}",
    notUsed: "ещё не использовалось",
    today: "сегодня, {time}",
    reads: "Читает {organisations}",
    disconnect: "Отключить",
    disconnectTitle: "Отключить {application}?",
    disconnectText:
      "{application} сразу перестанет читать ваши организации. Подключить снова можно, пока ваша роль даёт право Claude.",
    cancel: "Отмена",
    endsByItself:
      "Подключение, которым не пользовались 30 дней, завершается само",
    loadFailed: "Ваши подключения не удалось загрузить",
    notAvailable:
      "Claude вам недоступен: ни одна ваша роль не даёт право Claude",
  },
  card: {
    title: "Claude",
    since: "Подключён с {date}",
    lastUsed: "Последний раз {when}",
    notUsed: "Ещё не использовался",
    today: "сегодня, {time}",
    disconnect: "Отключить Claude",
    disconnectShort: "Отключить",
    disconnectTitle: "Отключить Claude сотрудника {name}?",
    disconnectText:
      "Claude перестанет читать эту организацию для сотрудника {name} во всех приложениях, которые сотрудник подключил. Подключить снова можно, пока роль сотрудника даёт право Claude.",
    cancel: "Отмена",
  },
};
