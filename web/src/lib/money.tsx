import { createContext, type ReactNode, useContext } from "react";
import { Outlet } from "react-router";

import { formatMoney } from "./format";
import { useLocale } from "./language";
import { useMyOrganisations, useSession } from "./queries";

/**
 * Formats an amount (the API's Money, a bare decimal string) for display; an amount the answer
 * leaves out shows as nothing.
 */
export type Money = (amount: string | undefined) => string;

/** Shows an amount as the API gave it: what the web did before the currency feature. */
export const bare: Money = (amount) => amount ?? "";

const CurrencyOn = createContext(false);

/**
 * The pages under it format amounts with the deployment's currency while the currency feature is
 * on. See docs/operations/organisation/organisations.md#currency-is-an-environment-setting.
 */
export function MoneyScope({
  on,
  children,
}: {
  on: boolean;
  children?: ReactNode;
}) {
  return (
    <CurrencyOn.Provider value={on}>
      {children ?? <Outlet />}
    </CurrencyOn.Provider>
  );
}

/**
 * The money formatter of the page: with the currency feature, every amount in the deployment's
 * currency from /v1/me/organisations — no code is fixed in the web — in the language of the
 * interface (docs/web/languages.md#formats); before that answer arrives, and while the feature is
 * off, amounts stay as the API gives them.
 */
export function useMoney(): Money {
  const on = useContext(CurrencyOn);
  const locale = useLocale();
  const session = useSession();
  const mine = useMyOrganisations(on && session.data === true);
  const currency = on ? mine.data?.currency : undefined;
  if (currency === undefined) {
    return bare;
  }
  return (amount) =>
    amount === undefined ? "" : formatMoney(amount, currency, locale);
}
