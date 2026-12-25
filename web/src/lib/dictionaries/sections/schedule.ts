// The schedule screens' texts (task #359): English first, Russian typed as the English, so a key
// missing in either fails the type check. Terms follow docs/web/languages.md#glossary.

export const scheduleEn = {
  // Choosing a point
  choosePoint: "Choose a point",
  pointsLoadFailed: "The points could not be loaded",
  noScheduleTitle: "No schedule to show",
  noScheduleHelp:
    "You hold shifts at no point. A role with shifts at a point opens its schedule.",
  pointsNote:
    "Points where you hold shifts. With one point the schedule opens straight away",
  todayHours: "Today {hours}",
  closedToday: "Closed today",
  // The week
  subtitle: "Times on the point’s clock · {timezone}",
  // The schedule of all points (schedule_all_points)
  allPoints: "All points",
  subtitleAll: "Times on each point’s clock",
  allPointsNote:
    "The points where you hold shifts. Choose one at the top to see its hours.",
  scheduleLoadFailed: "The schedule could not be loaded",
  weekLoadFailed: "The week could not be loaded",
  point: "Point",
  previousWeek: "Previous week",
  nextWeek: "Next week",
  thisWeek: "This week",
  nobodyTitle: "Nobody can work here this week",
  nobodyHelp: "Give a role at this point on an employee’s card.",
  noShiftsWeek: "No shifts this week yet",
  noShiftsDay: "No shifts this day yet",
  noShiftsHelp:
    "Assign people who can work at {name}. Times come from the point’s hours.",
  noShiftsAll:
    "Assign people who can work at your points. Times come from each point’s hours.",
  closedDayNote:
    "A closed day can still be assigned — hours only suggest a time.",
  employee: "Employee",
  day: "Day",
  today: "Today",
  hours: "Hours {hours}",
  hoursClosed: "Hours Closed",
  shift: "Shift {hours}",
  noShift: "No shift",
  // Cards and cells
  markLate: "Late {time}",
  markLeft: "Left {time}",
  markChanged: "Changed {hours}",
  didNotCome: "Did not come",
  shiftLabel: "{employee} on {day}, {role} {time}",
  absent: "Absent",
  shiftsBlocked: "{dates} · shifts blocked",
  assign: "Assign",
  assignLabel: "Assign {name} on {day}",
  // Refusals of an assignment
  overlapTitle: "They already work then",
  overlapText:
    "Overlaps their shift {hours} at {point} on {day}. Change the time or that shift",
  absentTitle: "They are absent that day",
  absentText:
    "An absence blocks the day. Change the absence in their calendar or choose another day",
  closedTitle: "The point is closed that day",
  closedText: "A closed point takes no shifts from its closing date",
  timeTitle: "The time is missing",
  timeText: "The point has no hours that weekday, so give a start and an end",
  roleTitle: "No role to work with that day",
  roleText: "They hold no role at this point valid that day",
  // Assigning
  assignTitle: "Assign a shift",
  cancel: "Cancel",
  save: "Save",
  role: "Role",
  onlyRole: "Their only role at this point",
  chooseRole: "Choose a role",
  rolesHint: "Only their roles at this point",
  from: "From",
  to: "To",
  // The weekday a hint names, with its preposition: "on Monday", "во вторник".
  weekdaysOn: {
    monday: "on Monday",
    tuesday: "on Tuesday",
    wednesday: "on Wednesday",
    thursday: "on Thursday",
    friday: "on Friday",
    saturday: "on Saturday",
    sunday: "on Sunday",
  },
  hintClosed: "The point is closed {weekday} — hours only suggest a time",
  hintHours: "From the point’s hours {weekday}",
  hintMidnight:
    "{hint} · {timezone}. An end at or before the start runs past midnight",
  // Recording what happened
  planned: "planned {hours}",
  whatHappened: "What happened",
  asPlanned: "As planned",
  lateOrLeftEarly: "Came late or left early",
  lateCameAt: "Late — came at",
  cameAt: "Came at",
  leftEarlyAt: "Left early — left at",
  leftAt: "Left at",
  byAgreement: "Time changed by agreement",
  byAgreementHelp:
    "Started later or ended earlier at the manager’s request — no fault",
  startedNote:
    "A started shift cannot be removed — only what happened is recorded",
  // Removing a shift
  shiftStarted:
    "The shift has started: it can no longer be removed, only what happened recorded.",
  removeShift: "Remove shift",
  possibleUntil:
    "Possible until {time} on {day}, when the shift starts. The audit log keeps it",
  recordedFromDay:
    "Late, left early and did not come are recorded from the day of the shift",
  recordWhatHappened: "Record what happened",
  // Changing a future shift's times (schedule_details)
  possibleUntilChange:
    "Possible until {time} on {day}, when the shift starts. The audit log keeps it",
  shiftStartedChange:
    "The shift has started: it can no longer be changed or removed, only what happened recorded.",
  startPastTitle: "The new start has passed",
  startPastText:
    "Choose a start that is still to come, or record what happened",
  // Assigning from a week with no shifts
  chooseEmployee: "Choose an employee",
  // Assigning from the schedule of all points (schedule_all_points)
  choosePoint2: "Choose a point",
  pointsHint:
    "Points their roles reach — the one they last worked at is filled in",
  // Rates, events and absence kinds in the week (schedule_details)
  rateShort: "{role} · {amount}/h",
  roleRate: "{role} · {amount} / h",
  roleSalary: "{role} · salary",
  roleShift: "{role} · {amount} per shift",
  roleNoPay: "{role} · no pay",
  perShift: "{amount} per shift",
  inTheSalary: "In the salary",
  noPay: "No pay",
  costPreview: "{hours} h × {rate} = {cost}",
  // The record dialog's preview (schedule_no_cost): "7 h 35 min × €8.00 = €60.67".
  workedPreview: "{duration} × {rate} = {cost}",
  durationHours: "{hours} h",
  durationMinutes: "{minutes} min",
  durationBoth: "{hours} h {minutes} min",
  eventAt: "{name} {time}",
  eventsLabel: "Events",
  // The cards for choosing a point (schedule_details)
  peopleOnShift: {
    one: "{count} person on shift",
    few: "{count} people on shift",
    many: "{count} people on shift",
    other: "{count} people on shift",
  },
  opensNoShifts: "Opens {date} · no shifts yet",
};

export const scheduleRu: typeof scheduleEn = {
  choosePoint: "Выберите точку",
  pointsLoadFailed: "Не удалось загрузить точки",
  noScheduleTitle: "Нет расписания",
  noScheduleHelp:
    "У вас нет смен ни на одной точке. Расписание точки открывает роль со сменами на ней.",
  pointsNote:
    "Точки, где у вас есть смены. Если точка одна, расписание открывается сразу",
  todayHours: "Сегодня {hours}",
  closedToday: "Сегодня закрыта",
  subtitle: "Время по часовому поясу точки · {timezone}",
  allPoints: "Все точки",
  subtitleAll: "Время по часовому поясу каждой точки",
  allPointsNote:
    "Точки, где у вас есть смены. Выберите точку вверху, чтобы увидеть её часы работы.",
  scheduleLoadFailed: "Не удалось загрузить расписание",
  weekLoadFailed: "Не удалось загрузить неделю",
  point: "Точка",
  previousWeek: "Предыдущая неделя",
  nextWeek: "Следующая неделя",
  thisWeek: "Текущая неделя",
  nobodyTitle: "На этой неделе здесь некому работать",
  nobodyHelp: "Назначьте сотруднику роль на этой точке в его карточке.",
  noShiftsWeek: "На этой неделе смен пока нет",
  noShiftsDay: "В этот день смен пока нет",
  noShiftsHelp:
    "Назначьте смены тем, кто может работать на точке {name}. Время берётся из часов работы точки.",
  noShiftsAll:
    "Назначьте смены тем, кто может работать на ваших точках. Время берётся из часов работы каждой точки.",
  closedDayNote:
    "На закрытый день тоже можно назначить смену — часы работы лишь подсказывают время.",
  employee: "Сотрудник",
  day: "День",
  today: "Сегодня",
  hours: "Часы {hours}",
  hoursClosed: "Закрыта",
  shift: "Смена {hours}",
  noShift: "Нет смены",
  markLate: "Опоздал: {time}",
  markLeft: "Ушёл раньше: {time}",
  markChanged: "Изменено: {hours}",
  didNotCome: "Не вышел",
  shiftLabel: "{employee}, {day}, {role} {time}",
  absent: "Отсутствует",
  shiftsBlocked: "{dates} · смены недоступны",
  assign: "Назначить смену",
  assignLabel: "Назначить смену: {name}, {day}",
  overlapTitle: "В это время сотрудник уже работает",
  overlapText:
    "Пересекается с его сменой {hours} на точке {point}, {day}. Измените время или ту смену",
  absentTitle: "В этот день сотрудник отсутствует",
  absentText:
    "День закрыт отсутствием. Измените отсутствие в календаре сотрудника или выберите другой день",
  closedTitle: "В этот день точка закрыта",
  closedText: "С даты закрытия точка не принимает смен",
  timeTitle: "Не указано время",
  timeText:
    "В этот день недели у точки нет часов работы — укажите начало и конец",
  roleTitle: "В этот день нет роли для работы",
  roleText: "У сотрудника нет роли на этой точке, действующей в этот день",
  assignTitle: "Назначить смену",
  cancel: "Отмена",
  save: "Сохранить",
  role: "Роль",
  onlyRole: "Единственная роль сотрудника на этой точке",
  chooseRole: "Выберите роль",
  rolesHint: "Только роли сотрудника на этой точке",
  from: "С",
  to: "До",
  weekdaysOn: {
    monday: "в понедельник",
    tuesday: "во вторник",
    wednesday: "в среду",
    thursday: "в четверг",
    friday: "в пятницу",
    saturday: "в субботу",
    sunday: "в воскресенье",
  },
  hintClosed: "Точка закрыта {weekday} — часы работы лишь подсказывают время",
  hintHours: "По часам работы точки {weekday}",
  hintMidnight:
    "{hint} · {timezone}. Если конец не позже начала, смена переходит через полночь",
  planned: "по плану {hours}",
  whatHappened: "Что произошло",
  asPlanned: "По плану",
  lateOrLeftEarly: "Опоздал или ушёл раньше",
  lateCameAt: "Опоздал — пришёл в",
  cameAt: "Пришёл в",
  leftEarlyAt: "Ушёл раньше — ушёл в",
  leftAt: "Ушёл в",
  byAgreement: "Время изменено по договорённости",
  byAgreementHelp:
    "Начал позже или закончил раньше по просьбе менеджера — без нарушения",
  startedNote:
    "Начавшуюся смену нельзя удалить — можно только отметить, что произошло",
  shiftStarted:
    "Смена уже началась: её нельзя удалить, можно только отметить, что произошло.",
  removeShift: "Удалить смену",
  possibleUntil:
    "Удалить можно до {time} {day}, когда начнётся смена. Журнал действий сохранит запись",
  recordedFromDay:
    "Опоздание, ранний уход и невыход отмечаются начиная со дня смены",
  recordWhatHappened: "Отметить, что произошло",
  possibleUntilChange:
    "Изменить или удалить можно до {time} {day}, когда начнётся смена. Журнал действий сохранит запись",
  shiftStartedChange:
    "Смена уже началась: её нельзя изменить или удалить, можно только отметить, что произошло.",
  startPastTitle: "Новое начало уже прошло",
  startPastText:
    "Выберите начало, которое ещё впереди, или отметьте, что произошло",
  chooseEmployee: "Выберите сотрудника",
  choosePoint2: "Выберите точку",
  pointsHint:
    "Точки, где действуют роли сотрудника, — заполнена точка его последней смены",
  rateShort: "{role} · {amount}/ч",
  roleRate: "{role} · {amount} / ч",
  roleSalary: "{role} · оклад",
  roleShift: "{role} · {amount} за смену",
  roleNoPay: "{role} · без оплаты",
  perShift: "{amount} за смену",
  inTheSalary: "Входит в оклад",
  noPay: "Без оплаты",
  costPreview: "{hours} ч × {rate} = {cost}",
  workedPreview: "{duration} × {rate} = {cost}",
  durationHours: "{hours} ч",
  durationMinutes: "{minutes} мин",
  durationBoth: "{hours} ч {minutes} мин",
  eventAt: "{name} {time}",
  eventsLabel: "События",
  peopleOnShift: {
    one: "{count} человек на смене",
    few: "{count} человека на смене",
    many: "{count} человек на смене",
    other: "{count} человека на смене",
  },
  opensNoShifts: "Откроется {date} · смен пока нет",
};
