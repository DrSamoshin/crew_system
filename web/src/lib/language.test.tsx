import { fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { token } from "./session";
import { renderAt, stubGet } from "../test/render";
import { en } from "./dictionaries/en";
import { ru } from "./dictionaries/ru";
import { leadingDays } from "../pages/Calendar";
import { mondayOf } from "../pages/Schedule";
import { formatDate, formatDay, formatMoney, formatTime } from "./format";
import { initialLanguage, LOCALES, plural, STORAGE_KEY } from "./language";

vi.mock("./session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  window.localStorage.clear();
});

afterEach(() => {
  vi.restoreAllMocks();
});

/** Every text of a dictionary by its dotted key. */
function texts(d: object, prefix = ""): Map<string, unknown> {
  const out = new Map<string, unknown>();
  for (const [k, v] of Object.entries(d)) {
    const key = `${prefix}${k}`;
    if (typeof v === "object" && v !== null) {
      for (const [kk, vv] of texts(v, `${key}.`)) {
        out.set(kk, vv);
      }
    } else {
      out.set(key, v);
    }
  }
  return out;
}

test("Russian has every English text, and no text is empty", () => {
  const english = texts(en);
  const russian = texts(ru);
  expect([...russian.keys()].sort()).toEqual([...english.keys()].sort());
  for (const [key, text] of [...english, ...russian]) {
    expect(typeof text, key).toBe("string");
    expect((text as string).trim(), key).not.toBe("");
  }
});

test("a first visit: Russian for a Russian browser, English for any other; a choice made wins", () => {
  expect(initialLanguage(["ru-RU", "en"])).toBe("ru");
  expect(initialLanguage(["ru"])).toBe("ru");
  expect(initialLanguage(["en-US", "ru"])).toBe("en");
  expect(initialLanguage(["lt"])).toBe("en");
  expect(initialLanguage([])).toBe("en");
  window.localStorage.setItem(STORAGE_KEY, "en");
  expect(initialLanguage(["ru-RU"])).toBe("en");
});

test("plurals come from Intl.PluralRules", () => {
  const shifts = { one: "смена", few: "смены", many: "смен", other: "смены" };
  expect(plural("ru", 1, shifts)).toBe("1 смена");
  expect(plural("ru", 2, shifts)).toBe("2 смены");
  expect(plural("ru", 5, shifts)).toBe("5 смен");
  expect(plural("ru", 21, shifts)).toBe("21 смена");
  expect(plural("en", 1, { one: "shift", other: "shifts" })).toBe("1 shift");
  expect(plural("en", 3, { one: "shift", other: "shifts" })).toBe("3 shifts");
});

test("money, dates and times follow the language; time is 24-hour in both", () => {
  const spaces = (s: string) => s.replace(/[\u00a0\u202f]/g, " ");
  expect(formatMoney("1260", "EUR", LOCALES.en)).toBe("€1,260.00");
  expect(spaces(formatMoney("1260", "EUR", LOCALES.ru))).toBe("1 260,00 €");
  const moment = new Date("2026-12-17T07:30:00Z");
  expect(formatTime(moment, LOCALES.en, "UTC")).toBe("07:30");
  expect(formatTime(moment, LOCALES.ru, "UTC")).toBe("07:30");
  expect(formatTime(new Date("2026-12-17T19:05:00Z"), LOCALES.ru, "UTC")).toBe(
    "19:05",
  );
  expect(formatDay(moment, LOCALES.en, "UTC")).toBe("Thu 17 Dec");
  expect(formatDay(moment, LOCALES.ru, "UTC")).toBe("чт 17 дек.");
  expect(formatDate(moment, LOCALES.ru, "UTC")).toBe("17 дек. 2026");
  expect(formatDate(moment, LOCALES.en, "UTC")).toBe("17 Dec 2026");
  // A week starts on Monday in both: the grids count from Monday whatever the language.
  expect(leadingDays("2026-12")).toBe(1);
  expect(mondayOf("2026-12-20")).toBe("2026-12-14");
});

test("before signing in the switch is at the bottom; the choice stays in the browser", async () => {
  vi.mocked(token).mockResolvedValue(undefined as never);
  stubGet({ "/v1/auth/providers": { google: true, apple: true } });
  renderAt("/sign-in", { design: true, languages: true });

  const group = await screen.findByRole("group", { name: "Language" });
  const english = within(group).getByRole("button", { name: "English" });
  const russian = within(group).getByRole("button", { name: "Русский" });
  expect(english.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(russian);
  expect(russian.getAttribute("aria-pressed")).toBe("true");
  expect(window.localStorage.getItem(STORAGE_KEY)).toBe("ru");
  expect(document.documentElement.lang).toBe("ru");
  // The switch names itself in the chosen language now.
  expect(screen.getByRole("group", { name: "Язык" })).toBeTruthy();
});

test("the Terms and Privacy pages have the switch too", async () => {
  renderAt("/terms", { design: true, languages: true });
  expect(await screen.findByRole("group", { name: "Language" })).toBeTruthy();
});

test("the Privacy page has the switch", async () => {
  renderAt("/privacy", { design: true, languages: true });
  expect(await screen.findByRole("group", { name: "Language" })).toBeTruthy();
});

test("a first visit from a Russian browser comes up in Russian", async () => {
  vi.spyOn(navigator, "languages", "get").mockReturnValue(["ru-RU", "en"]);
  renderAt("/terms", { design: true, languages: true });

  const group = await screen.findByRole("group", { name: "Язык" });
  expect(
    within(group)
      .getByRole("button", { name: "Русский" })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  expect(document.documentElement.lang).toBe("ru");
});

test("without the languages feature there is no switch and the web is English", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  vi.mocked(token).mockResolvedValue(undefined as never);
  stubGet({ "/v1/auth/providers": { google: true, apple: true } });
  renderAt("/sign-in", { design: true });

  await screen.findByRole("heading", { name: "Sign in to Crew" });
  expect(screen.queryByRole("group", { name: /Language|Язык/ })).toBeNull();
});

test("inside the product the switch is in the user's menu and at the bottom of the phone's menu", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        {
          id: "o1",
          name: "Coffee",
          active: true,
          employee: true,
          roles: ["Owner"],
        },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.points.view", via_platform_role: false }],
      points: [],
    },
  });
  renderAt("/orgs/o1/points", { design: true, languages: true });

  fireEvent.click(await screen.findByRole("button", { name: "Your menu" }));
  const group = screen.getByRole("group", { name: "Language" });
  within(group).getByRole("button", { name: "English" });
  within(group).getByRole("button", { name: "Русский" });

  fireEvent.click(screen.getByRole("button", { name: "Open the menu" }));
  const menu = screen.getByRole("dialog", { name: "Menu" });
  const choice = within(menu).getByRole("radiogroup", { name: "Language" });
  fireEvent.click(within(choice).getByRole("radio", { name: "Русский" }));
  expect(window.localStorage.getItem(STORAGE_KEY)).toBe("ru");
});
