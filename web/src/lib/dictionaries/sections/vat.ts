// The texts of VAT (tasks #1319 and #1321, the vat feature): the setting, the field beside a sum, the rate of a product's
// sales and the line of the profit. English first, Russian typed
// as the English, so a key missing in either fails the type check. {name} marks a value filled in by fill(). A month in
// Russian stands in the nominative, so it follows a colon.

export const vatEn = {
  vat: "VAT",
  // The setting
  notPaid: "Not paid",
  paid: "Paid, {rate} offered",
  change: "Change the VAT",
  organisation: "The organisation",
  pays: "Pays VAT",
  doesNotPay: "Does not pay",
  rateOffered: "Rate offered, %",
  month: "From",
  withRate: "From {month} sums are entered with a rate",
  withoutRate: "From {month} sums are entered without a rate",
  before: "The months before do not change",
  deleteTitle: "Delete the VAT from {month}?",
  deleteHint: "Its month has not begun. The one before it then goes on.",
  // The field beside a sum
  rateFormat: "0 to 100, up to 2 decimals",
  inIt: "VAT in it {amount}",
  sellerNone: "0% when the seller charged none",
  saleNone: "0% when it is sold without VAT",
  intoMonth: "{amount} of VAT in the price goes into the VAT of {month}",
  // Sums and totals
  labelWith: "{label}, with VAT",
  sumWith: "{sum} with VAT",
  // A product's card
  productRate: "VAT of its sales",
  follows: "The rate of the organisation until it is changed",
  followsShort: "The rate of the organisation",
  productNone:
    "0% means no VAT. Left empty, it is the rate of the organisation",
  // The profit of a month
  withVat: "With VAT",
  revenueWith: "Revenue with VAT",
  ofRevenueWithout: "{rate} of the revenue without VAT",
  ofSales: "VAT of sales",
  fromSuppliers: "VAT from suppliers",
};

export const vatRu: typeof vatEn = {
  vat: "НДС",
  notPaid: "Не платит",
  paid: "Платит, предлагается ставка {rate}",
  change: "Изменить НДС",
  organisation: "Организация",
  pays: "Платит НДС",
  doesNotPay: "Не платит",
  rateOffered: "Предлагаемая ставка, %",
  month: "С месяца",
  withRate: "Суммы вводятся со ставкой с месяца: {month}",
  withoutRate: "Суммы вводятся без ставки с месяца: {month}",
  before: "Месяцы до него не меняются",
  deleteTitle: "Удалить НДС? Действует с месяца: {month}",
  deleteHint:
    "Его месяц ещё не начался. Тогда продолжит действовать предыдущая запись.",
  rateFormat: "От 0 до 100, до 2 знаков после запятой",
  inIt: "НДС в сумме: {amount}",
  sellerNone: "0%, если продавец не начислил НДС",
  saleNone: "0%, если продано без НДС",
  intoMonth: "НДС в цене, {amount}, войдёт в НДС за месяц: {month}",
  labelWith: "{label}, с НДС",
  sumWith: "{sum} с НДС",
  productRate: "НДС с продаж",
  follows: "Ставка организации, пока её не изменили",
  followsShort: "Ставка организации",
  productNone:
    "0% — без НДС. Если оставить пустым, действует ставка организации",
  withVat: "С НДС",
  revenueWith: "Выручка с НДС",
  ofRevenueWithout: "{rate} с выручки без НДС",
  ofSales: "НДС с продаж",
  fromSuppliers: "НДС от поставщиков",
};
