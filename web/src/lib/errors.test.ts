import { expect, test } from "vitest";

import { errorsEn } from "./dictionaries/errors-en";
import { errorsRu } from "./dictionaries/errors-ru";
import {
  CodedError,
  explain,
  message,
  refused,
  sentence,
  speak,
} from "./errors";

// Parameters as the server sends them, enough for every sentence that reads any.
const params = {
  shifts: [
    { point: "Mira", date: "2026-12-14", from: "08:00", to: "12:00" },
    {
      point: "Old Town",
      date: "2026-12-15",
      from: "09:00",
      to: "17:00",
      employee: "Anna Petrova",
    },
  ],
  absences: [{ first: "2026-12-14", last: "2026-12-16" }],
  more: 2,
  shift: { point: "Mira", date: "2026-12-14", from: "08:00", to: "12:00" },
  max: 500,
  costs: [
    { id: "c1", name: "Lease" },
    { id: "c2", name: "Cleaning" },
  ],
  last_day: "2026-11-30",
};

test("every code has a sentence in English and in Russian, never empty", () => {
  const codes = Object.keys(errorsEn.sentences);
  expect(Object.keys(errorsRu.sentences).sort()).toEqual([...codes].sort());
  for (const code of codes) {
    for (const language of ["en", "ru"] as const) {
      const text = sentence(language, code, params);
      expect(text.trim(), `${language} ${code}`).not.toBe("");
      expect(text, `${language} ${code}`).not.toMatch(/undefined|\[object/);
    }
  }
});

test("a sentence writes its parameters in the language", () => {
  expect(sentence("en", "shifts_in_the_way", params)).toBe(
    "Shifts lie on these days: Mira, 14 Dec 2026, 08:00–12:00; Old Town, 15 Dec 2026, 09:00–17:00, Anna Petrova; and 2 more. Remove them, or mark them missed once their day has come.",
  );
  expect(sentence("ru", "shifts_in_the_way", params)).toBe(
    "В эти дни есть смены: Mira, 14 дек. 2026, 08:00–12:00; Old Town, 15 дек. 2026, 09:00–17:00, Anna Petrova; и ещё 2. Удалите их или, когда их день наступит, отметьте «Не вышел».",
  );
  expect(
    sentence("en", "absences_after_end", { absences: params.absences }),
  ).toBe(
    "Absences lie after the employee's last role: 14 Dec 2026 – 16 Dec 2026. Remove or move them first.",
  );
  expect(sentence("en", "shift_overlap", params)).toBe(
    "They already work then: Mira, 14 Dec 2026, 08:00–12:00.",
  );
  expect(sentence("ru", "shift_overlap", params)).toBe(
    "В это время сотрудник уже работает: Mira, 14 дек. 2026, 08:00–12:00.",
  );
  expect(sentence("en", "audit_limit", { max: 500 })).toBe(
    "Ask for 1 to 500 records.",
  );
  expect(sentence("en", "costs_after_closing", params)).toBe(
    "Recurring costs of the point run past its last day: Lease; Cleaning. End them before the closing date first.",
  );
  expect(sentence("en", "costs_after_closing", {})).toBe(
    "Recurring costs of the point run past its last day: —. End them before the closing date first.",
  );
  expect(sentence("en", "cost_must_end_by", params)).toBe(
    "The point is closed: a recurring cost of it must end by its last day, 30 Nov 2026.",
  );
  expect(sentence("ru", "cost_must_end_by", params)).toBe(
    "Точка закрыта: её регулярный расход должен закончиться не позже её последнего дня, 30 нояб. 2026.",
  );
  const equipment = {
    equipment: [
      { id: "i1", name: "Grinder" },
      { id: "i2", name: "Oven" },
    ],
  };
  expect(sentence("en", "equipment_after_closing", equipment)).toBe(
    "Equipment stands at the point past its last day: Grinder; Oven. Move it to another point or to shared, or take it out of use, first.",
  );
  expect(sentence("ru", "equipment_after_closing", equipment)).toBe(
    "На точке стоит оборудование после её последнего дня: Grinder; Oven. Сначала переместите его на другую точку или в общее, или выведите из использования.",
  );
  expect(
    sentence("en", "equipment_point_closing", { closes_on: "2026-12-01" }),
  ).toBe(
    "The point's closing date is 1 Dec 2026: equipment is not left standing there after its last day. Choose another point or shared.",
  );
  expect(
    sentence("ru", "equipment_point_closing", { closes_on: "2026-12-01" }),
  ).toBe(
    "Дата закрытия точки — 1 дек. 2026: оборудование не остаётся на ней после её последнего дня. Выберите другую точку или общее.",
  );
});

test("a code the web does not know is Something went wrong in the language", () => {
  expect(sentence("en", "no_such_code")).toBe("Something went wrong");
  expect(sentence("ru", "no_such_code")).toBe("Что-то пошло не так");
  expect(explain({ code: "no_such_code" }, "ru")).toBe("Что-то пошло не так");
});

test("a coded answer is written in the interface's language; text from the server is never shown", () => {
  const coded = (() => {
    try {
      refused(new Response(null, { status: 409 }), {
        code: "point_already_closed",
      });
    } catch (e) {
      return e;
    }
  })();
  expect(coded).toBeInstanceOf(CodedError);
  speak("ru");
  expect(message(coded)).toBe("Точка уже закрыта. Снова она не открывается.");
  speak("en");
  expect(message(coded)).toBe(
    "The point is already closed. It does not reopen.",
  );
  // An answer without a code: the web shows no text the server sends.
  expect(() =>
    refused(new Response(null, { status: 409 }), { error: "the old words" }),
  ).toThrow("Something went wrong");
  expect(explain({ error: "the old words" })).toBe("Something went wrong");
});
