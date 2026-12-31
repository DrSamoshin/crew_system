import { vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "./render";

// What the tests of Profit share: November of the mock-ups, and the page that shows it. The test mocks lib/session.

export const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

// The mock-up's November without the tax and the card fee: a coffee shop and a kitchen.
export const shop = {
  full_price: "25620.40",
  discounts: "560.00",
  refunds: "240.00",
  revenue: "24820.40",
  internal_income: "0.00",
  ingredients: "4905.20",
  goods_from_own_points: "2140.00",
  consumables: "0.00",
  costs: "1921.80",
  write_off: "250.00",
};
const kitchen = {
  full_price: "0.00",
  discounts: "0.00",
  refunds: "0.00",
  revenue: "0.00",
  internal_income: "3620.00",
  ingredients: "1754.60",
  goods_from_own_points: "0.00",
  consumables: "0.00",
  costs: "950.00",
  write_off: "160.00",
};
const all = {
  full_price: "25620.40",
  discounts: "560.00",
  refunds: "240.00",
  revenue: "24820.40",
  ingredients: "5400.00",
  consumables: "0.00",
  costs: "2871.80",
  write_off: "410.00",
};
const categories = [
  {
    category_id: "k1",
    category_name: "Rent",
    equipment: false,
    points: ["1921.80", "950.00"],
    shared: "750.00",
    total: "3621.80",
  },
  {
    equipment: true,
    points: ["250.00", "160.00"],
    shared: "0.00",
    total: "410.00",
  },
];
export const november = {
  month: "2026-11",
  with_labour: true,
  organisation: {
    ...all,
    labour: "15000.00",
    before_common: "1138.60",
    common: "750.00",
    net: "388.60",
    expenses: "24431.80",
  },
  points: [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      lines: {
        ...shop,
        labour: "8016.53",
        before_common: "7586.87",
        common: "2306.45",
        net: "5280.42",
      },
    },
    {
      point_id: "pB",
      point_name: "Kitchen",
      lines: {
        ...kitchen,
        labour: "4285.29",
        before_common: "-3529.89",
        common: "1105.92",
        net: "-4635.81",
      },
    },
  ],
  categories,
};
// The mock-up's tax and card fee over the same month.
export const withTax = {
  ...november,
  tax: { base: "revenue", rate: "5.00" },
  organisation: {
    ...november.organisation,
    card_fee: "248.20",
    tax: "1241.02",
    net: "-852.42",
  },
  points: november.points.map((p, i) => ({
    ...p,
    lines: {
      ...p.lines,
      card_fee: i === 0 ? "248.20" : "0.00",
      tax: i === 0 ? "1241.02" : "0.00",
    },
  })),
  categories: [
    categories[0],
    {
      card_fee: true,
      equipment: false,
      points: ["248.20", "0.00"],
      shared: "0.00",
      total: "248.20",
    },
    categories[1],
  ],
};
// The same in a month when the organisation pays VAT: the kitchen's adds to its profit.
export const withVat = {
  ...withTax,
  with_vat: true,
  organisation: {
    ...withTax.organisation,
    vat: "3400.00",
    vat_of_sales: "4300.00",
    vat_from_suppliers: "900.00",
  },
  points: withTax.points.map((p, i) => ({
    ...p,
    lines: {
      ...p.lines,
      ...(i === 0
        ? {
            vat: "3700.00",
            vat_of_sales: "4300.00",
            vat_from_suppliers: "600.00",
          }
        : {
            vat: "-362.00",
            vat_of_sales: "0.00",
            vat_from_suppliers: "362.00",
          }),
    },
  })),
};
// Without payroll.view: no labour and no figure it is in.
export const withoutPay = {
  month: "2026-11",
  with_labour: false,
  organisation: all,
  points: [
    { point_id: "pA", point_name: "Gedimino 12", lines: shop },
    { point_id: "pB", point_name: "Kitchen", lines: kitchen },
  ],
  categories,
};

/** Renders Profit of November with an answer of the server, `search` added to its address. */
export function showProfit(
  profit: unknown,
  search = "",
  answers: Record<string, unknown> = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [
        { right: "org.costs.view", via_platform_role: false },
        { right: "org.payroll.view", via_platform_role: false },
      ],
      points: [],
    },
    "/v1/orgs/{org_id}/month-profit": profit,
    ...answers,
  });
  const router = renderAt(`/orgs/o1/costs/report?month=2026-11${search}`, {
    costs: true,
    equipment: true,
    monthReport: true,
    monthEconomics: true,
  });
  return { router, get };
}
