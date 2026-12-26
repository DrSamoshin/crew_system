import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { AddCost } from "./CostDialogs";

afterEach(() => cleanup());

const categories = [{ id: "k1", name: "Repairs", hidden: false, costs: 0 }];
const places = [
  { id: "pA", name: "Gedimino 12" },
  { id: "pB", name: "Pilies 4" },
];

function renderAdd(
  items: Parameters<typeof AddCost>[0]["items"],
  item?: string,
) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AddCost
        orgId="o1"
        places={places}
        sharedOffered={false}
        categories={categories}
        filtered=""
        items={items}
        {...(item !== undefined && { item })}
        onClose={() => undefined}
      />
    </QueryClientProvider>,
  );
  return screen.getByRole("dialog", { name: "Add a cost" });
}

test("opened from an item's card, Add cost starts with the item chosen and its point locked", () => {
  const dialog = renderAdd(
    [{ id: "i1", name: "Grinder", pointId: "pB", pointName: "Pilies 4" }],
    "i1",
  );
  expect(
    (within(dialog).getByLabelText("Equipment") as HTMLSelectElement).value,
  ).toBe("i1");
  const place = within(dialog).getByLabelText("For") as HTMLSelectElement;
  expect(place.disabled).toBe(true);
  expect(place.value).toBe("pB");
});

test("only items standing where the reader may enter costs are offered", () => {
  const dialog = renderAdd([
    { id: "i1", name: "Grinder", pointId: "pB", pointName: "Pilies 4" },
    { id: "i2", name: "Oven", pointId: "pX", pointName: "Elsewhere" },
    { id: "i3", name: "Scooter" },
  ]);
  expect(
    within(within(dialog).getByLabelText("Equipment"))
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["No item", "Grinder"]);
});
