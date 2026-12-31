import { useQuery } from "@tanstack/react-query";
import { createContext, type ReactNode, useContext } from "react";
import { Outlet } from "react-router";

import type { components } from "../api/schema";
import { client } from "./client";
import { refused } from "./errors";

// VAT of the organisation (the vat feature, #1319): when it pays, the rate offered for a sum on a date, and the VAT within
// a sum. See docs/operations/economics/point-economics.md#vat.

export type Vat = components["schemas"]["Vat"];

const VatOn = createContext(false);

/** The pages under it enter sums with a rate while the vat feature is on. */
export function VatScope({
  on,
  children,
}: {
  on: boolean;
  children?: ReactNode;
}) {
  return <VatOn.Provider value={on}>{children ?? <Outlet />}</VatOn.Provider>;
}

/** The changes of the organisation's VAT; none while the feature is off or they are not read yet. */
export function useVat(orgId: string): readonly Vat[] {
  const on = useContext(VatOn);
  const vat = useQuery({
    queryKey: ["orgs", orgId, "vat"],
    enabled: on,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/vat",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  return on ? (vat.data ?? []) : [];
}

/**
 * The rate offered on a `YYYY-MM-DD` day or in a `YYYY-MM` month, by the change with the latest month not after it;
 * undefined when the organisation does not pay VAT then.
 */
export function offeredOn(
  changes: readonly Vat[],
  date: string,
): string | undefined {
  const month = date.slice(0, 7);
  if (month === "") {
    return undefined;
  }
  const last = changes
    .filter((c) => c.month <= month)
    .reduce<Vat | undefined>(
      (a, b) => (a === undefined || b.month > a.month ? b : a),
      undefined,
    );
  return last?.pays === true ? last.rate : undefined;
}

/**
 * The organisation's rate a product follows, as soon as VAT is set: the one of the month given, or, when none is paid then,
 * the first one to come. Undefined when VAT is not paid and not going to be.
 */
export function rateToFollow(
  changes: readonly Vat[],
  month: string,
): string | undefined {
  const now = offeredOn(changes, month);
  if (now !== undefined) {
    return now;
  }
  return changes
    .filter((c) => c.pays && c.month > month.slice(0, 7))
    .reduce<Vat | undefined>(
      (a, b) => (a === undefined || b.month < a.month ? b : a),
      undefined,
    )?.rate;
}

/**
 * The rate offered for a sum being corrected to a date. One entered without a rate for a date with VAT was entered before
 * the organisation paid it: it has no rate and gets none.
 */
export function offeredForCorrection(
  changes: readonly Vat[],
  was: { rate: string | undefined; on: string },
  date: string,
): string | undefined {
  return was.rate === undefined && offeredOn(changes, was.on) !== undefined
    ? undefined
    : offeredOn(changes, date);
}

/** A rate as typed (`21`, `9,5`, `21%`), as the API takes it; undefined when it is not from 0 to 100 with two decimals. */
export function rateOf(typed: string): string | undefined {
  const text = typed.trim().replace(/%$/, "").trim().replace(",", ".");
  return /^[0-9]{1,3}(\.[0-9]{1,2})?$/.test(text) && Number(text) <= 100
    ? text
    : undefined;
}

/** The VAT within an amount entered with it, rounded half-up to cents: 960.00 at 21% has 166.61. */
export function vatIn(amount: string, rate: string): string {
  // Whole numbers throughout: ten digits of an amount in cents times a rate in hundredths pass what a number holds.
  const hundredths = (s: string) => {
    const [whole = "0", part = ""] = s.split(".");
    return BigInt(whole + part.padEnd(2, "0"));
  };
  const r = hundredths(rate);
  const whole = BigInt(10000) + r;
  const two = BigInt(2);
  const cents = (two * hundredths(amount) * r + whole) / (two * whole);
  const text = cents.toString().padStart(3, "0");
  return `${text.slice(0, -2)}.${text.slice(-2)}`;
}
