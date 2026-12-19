import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { signOut, token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { Home } from "./Home";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
}));

function renderHome() {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <MemoryRouter initialEntries={["/"]}>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/sign-in" element={<p>Sign-in page</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function organisations(platform: boolean) {
  return vi.spyOn(client, "GET").mockResolvedValue({
    data: { platform, organisations: [] },
    error: undefined,
    response: new Response(),
  } as never);
}

test("without a session it sends the person to sign in", async () => {
  vi.mocked(token).mockResolvedValue(null);
  const get = organisations(false);

  renderHome();

  await screen.findByText("Sign-in page");
  expect(get).not.toHaveBeenCalled();
});

test("a user with no organisation and no platform role is told to ask for an invitation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  organisations(false);

  renderHome();

  await screen.findByText(
    "You have access to no organisation yet. Ask your manager for an invitation.",
  );
});

test("a user with a platform role is not told to ask for an invitation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  organisations(true);

  renderHome();

  await screen.findByRole("button", { name: "Sign out" });
  expect(screen.queryByText(/Ask your manager for an invitation/)).toBeNull();
});

test("the user's menu signs out and returns to the sign-in page", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(signOut).mockResolvedValue();
  organisations(false);

  renderHome();
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));

  await screen.findByText("Sign-in page");
  await waitFor(() => expect(signOut).toHaveBeenCalledTimes(1));
});

test("the user's menu stays when the organisations request fails", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.spyOn(client, "GET").mockResolvedValue({
    data: undefined,
    error: { code: "not_found" },
    response: new Response(null, { status: 404 }),
  } as never);

  renderHome();

  await screen.findByText("Something went wrong.");
  screen.getByRole("button", { name: "Sign out" });
});

describe("with orgs on", () => {
  const org = (id: string) => ({
    id,
    name: id,
    active: true,
    employee: true,
    roles: [],
  });
  const access = (rights: string[]) => ({
    employee_id: "e1",
    rights: rights.map((right) => ({ right, via_platform_role: false })),
    points: [],
  });

  test("an employee of one organisation with only Mine lands in Mine", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: false, organisations: [org("o1")] },
      "/v1/orgs/{org_id}/me/access": access([]),
    });

    const router = renderAt("/");

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/orgs/o1/me/calendar"),
    );
  });

  test("an employee of one organisation with more lands in the first section they may see", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: false, organisations: [org("o1")] },
      "/v1/orgs/{org_id}/me/access": access(["org.staff.view"]),
    });

    const router = renderAt("/");

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/orgs/o1/staff"),
    );
  });

  test("an employee of several organisations lands on choosing one", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": {
        platform: false,
        organisations: [org("o1"), org("o2")],
      },
    });

    const router = renderAt("/");

    await waitFor(() => expect(router.state.location.pathname).toBe("/orgs"));
  });

  test("without landing an administrator lands on choosing an organisation", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: true, organisations: [org("o1")] },
    });

    const router = renderAt("/", { landing: false });

    await waitFor(() => expect(router.state.location.pathname).toBe("/orgs"));
  });

  test("with landing an administrator lands in Platform administration, employee or not", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: true, organisations: [org("o1")] },
    });

    const router = renderAt("/", { landing: true });

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/platform"),
    );
  });

  test("with landing an administrator who is nobody's employee lands in Platform administration", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: true, organisations: [] },
    });

    const router = renderAt("/", { landing: true });

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/platform"),
    );
  });

  test("with landing an employee of several organisations still chooses one", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": {
        platform: false,
        organisations: [org("o1"), org("o2")],
      },
    });

    const router = renderAt("/", { landing: true });

    await waitFor(() => expect(router.state.location.pathname).toBe("/orgs"));
  });

  test("with landing an owner entering an organisation lands in Points", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: false, organisations: [org("o1")] },
      "/v1/orgs/{org_id}/me/access": {
        ...access(["org.staff.view", "org.points.edit"]),
        owner: true,
      },
    });

    const router = renderAt("/", { landing: true });

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/orgs/o1/points"),
    );
  });

  test("with landing anybody else enters their first section, or Mine", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: false, organisations: [org("o1")] },
      "/v1/orgs/{org_id}/me/access": { ...access([]), owner: false },
    });

    const router = renderAt("/", { landing: true, design: true });

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/orgs/o1/me/calendar"),
    );
  });

  test("neither is still told to ask for an invitation", async () => {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
      "/v1/me/organisations": { platform: false, organisations: [] },
    });

    const router = renderAt("/");

    await screen.findByText(/Ask your manager for an invitation/);
    expect(router.state.location.pathname).toBe("/");
  });
});
