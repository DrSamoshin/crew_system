import { screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  window.localStorage.clear();
  window.localStorage.setItem(STORAGE_KEY, "ru");
});

afterEach(() => {
  vi.restoreAllMocks();
});

const on = { languages: true };
const providers = "/v1/auth/providers";

test("sign-in in Russian follows the mock-up; the consent line stays hidden while the documents are placeholders", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in", on);

  await screen.findByRole("heading", { name: "Вход в Crew" });
  screen.getByText("Смены, зарплата и ваша команда в одном месте");
  await screen.findByRole("link", { name: "Продолжить с Google" });
  screen.getByRole("link", { name: "Продолжить с Apple" });
  screen.getByText("Пароль не нужен — войдите через Google или Apple");
  screen.getByText("Есть приглашение? Откройте ссылку из него.");
  expect(screen.queryByText("Условиями использования")).toBeNull();
});

test("the Terms page's frame is in Russian, the document stays in English", async () => {
  renderAt("/terms", on);

  await screen.findByRole("heading", { name: "Условия использования" });
  screen.getByText("This document is being prepared.");
  screen.getByRole("link", { name: "‹ Назад ко входу" });
});

test("an invitation in Russian names the organisation and the employee as entered", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({
    [providers]: ["google"],
    "/v1/invitations/{code}": {
      status: "valid",
      organisation: "Northside Coffee",
      employee: "Anna Petrova",
    },
  });
  renderAt("/invite/K7Q2M9XW4H", on);

  await screen.findByRole("heading", {
    name: "Присоединяйтесь к Northside Coffee",
  });
  screen.getByText(
    /^Northside Coffee приглашает вас как сотрудника Anna Petrova\./,
  );
});

test("an expired invitation's failure is in Russian", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({
    "/v1/invitations/{code}": { status: "expired" },
  });
  renderAt("/invite/K7Q2M9XW4H", on);

  await screen.findByRole("heading", { name: "Срок приглашения истёк" });
  screen.getByRole("link", { name: "Перейти ко входу" });
});

test("a registration invitation in Russian", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({
    [providers]: ["google"],
    "/v1/registration-invitations/{code}": { status: "valid" },
  });
  renderAt("/register/R4N8Q2", on);

  await screen.findByRole("heading", { name: "Создайте организацию" });
});

test("with no organisation the page is in Russian", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [] },
  });
  renderAt("/", on);

  await screen.findByRole("heading", { name: "Пока нет организации" });
  screen.getByRole("button", { name: "Войти с другим аккаунтом" });
});

test("choosing an organisation in Russian keeps the organisations' names", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const org = (id: string, name: string) => ({
    id,
    name,
    active: true,
    employee: true,
    roles: ["Owner"],
  });
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [org("o1", "Northside Coffee"), org("o2", "Mira")],
    },
  });
  renderAt("/orgs", on);

  await screen.findByRole("heading", { name: "Выберите организацию" });
  screen.getByText("Northside Coffee");
  screen.getAllByText("Owner");
});
