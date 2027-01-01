import type { ListWords, Sentences } from "../errors";

// The English sentence for every code the server answers with (api/openapi.yaml, ErrorCode). The
// type keeps the list whole: a code of the contract with no sentence here fails the type check.
// See docs/web/languages.md#errors-from-the-server.

const sentences: Sentences = {
  invalid_request:
    "The request could not be read. Reload the page and try again.",
  sign_in_again: "Your session has ended. Sign in again.",
  not_found: "It was not found. It may have been removed.",
  something_went_wrong: "Something went wrong. Try again.",

  sign_in_expired:
    "That sign-in expired. It took longer than 10 minutes. Try again.",
  sign_in_not_confirmed:
    "Google or Apple did not confirm the sign-in. Try again.",
  return_to_not_allowed:
    "That sign-in cannot come back to this page. Open the link you were sent again.",

  role_name: "A role needs a name of 1 to 100 characters.",
  role_level: "A role is either an organisation role or a point role.",
  role_right: "A right is not in the list or sits above the role's level.",
  pay_amount: "An amount has up to 8 digits and 2 decimals.",
  pay_both_ways:
    "A role is paid one way: a salary, an hourly rate or a rate per shift, at most one.",
  role_rights_not_held: "A role can hold only rights you hold yourself.",
  role_name_taken: "A role of that level already has this name.",
  owner_rights: "Owner's rights do not change.",
  owner_not_archived: "Owner is never archived.",
  role_already_archived: "The role is already archived.",

  own_employee: "Nobody gives a role to themselves.",
  give_rights_not_held:
    "You can give a role only when you may edit employees and hold every right of the role there.",
  employee_already_linked: "The employee is already linked to an account.",
  invitation_not_revocable:
    "This invitation is no longer valid, so there is nothing to withdraw.",
  employee_not_linked: "The employee has no account.",
  last_owner:
    "The organisation would be left with nobody holding Owner with an account. Give Owner to another linked employee first.",
  last_owner_user:
    "The organisation would be left with nobody holding Owner with an account. Give Owner to another linked employee first.",
  employee_name: "An employee needs a name of 1 to 100 characters.",
  employee_held_role:
    "This employee has held a role, so they are dismissed, not deleted.",
  role_points:
    "A point role is held at one or more points, an organisation role at none.",
  change_date:
    "A change starts after the role's first day and within its period.",
  end_date: "A role ends on or after its first day.",
  nothing_changed: "Nothing changed. Give new points or pay.",
  pay_right:
    "Pay different from the role's default needs the right to edit payroll.",
  role_archived: "An archived role is not given.",
  role_overlap:
    "The employee already holds this role in an overlapping period.",
  shifts_after_end: (p, say) =>
    `Shifts of the role lie after the end date: ${say.listed(say.shifts(p))}. Remove or move them first.`,
  shifts_after_change: (p, say) =>
    `Later shifts would not fit the change: ${say.listed(say.shifts(p))}. Remove or move them first.`,
  absences_after_end: (p, say) =>
    `Absences lie after the employee's last role: ${say.absences(p)}. Remove or move them first.`,

  vacation_days: "A vacation lasts one day or more.",
  absence_kind: "Choose paid vacation, unpaid vacation or sick leave.",
  absence_dates:
    "Give the first and the last day, the last not before the first.",
  absence_amount: "An amount has up to 8 digits and 2 decimals.",
  absence_no_role:
    "The employee needs a role in the organisation on every day of the absence.",
  absence_overlap: (p, say) => {
    const absences = say.absences(p);
    return absences === ""
      ? "The employee already has an absence on these days."
      : `The employee already has an absence on these days: ${absences}.`;
  },
  shifts_in_the_way: (p, say) =>
    `Shifts lie on these days: ${say.listed(say.shifts(p))}. Remove them, or mark them missed once their day has come.`,
  unpaid_amount: "An unpaid vacation's amount is always zero.",

  week_monday: "A week starts on a Monday.",
  shift_time:
    "Give a start and an end as HH:MM; the point has no hours that day to take them from.",
  shift_role:
    "The employee holds no role at this point that day, or several and none is chosen.",
  shift_record:
    "That record does not fit: a shift they did not come to has no times; late needs a later start, left early an earlier end, and the end comes after the start.",
  point_closed_that_day: "The point is closed that day.",
  shift_overlap: (p, say) => {
    const s = (p.shift ?? {}) as Record<string, unknown>;
    return `They already work then: ${say.text(s.point)}, ${say.date(s.date)}, ${say.text(s.from)}–${say.text(s.to)}.`;
  },
  shift_started: "Only a shift that has not started can be removed.",
  shift_not_yet: "What happened is recorded on the day of the shift or later.",
  shift_start_past: "The new start has already passed. Choose a later time.",
  employee_absent: "The employee is absent that day.",

  point_name: "A point needs a name of 1 to 100 characters.",
  timezone: "Choose a timezone from the list, for example Europe/Vilnius.",
  point_hours: "Give the hours of each weekday, from and to.",
  day_in_past: "Choose today or a later day.",
  hours_before_opening: "Hours start on the opening date or later.",
  closes_before_opening: "A point closes after it opens.",
  point_name_taken: "Another point of the organisation has this name.",
  point_opened:
    "The timezone and the opening date change only before the point opens.",
  hours_exist: "Hours from today already exist.",
  point_already_closed: "The point is already closed. It does not reopen.",
  shifts_after_closing: (p, say) =>
    `Shifts lie on or after the closing date: ${say.listed(say.shifts(p))}. Remove them first.`,
  opening_date_missing: "A point needs its opening date.",
  hours_start_missing: "The hours need the day they start on.",
  closing_date_missing: "Choose the day the point closes from.",

  event_name: "An event needs a name of 1 to 200 characters.",
  event_times: "An event ends after it starts.",
  participant_no_role:
    "A participant holds no role in the organisation on the day the event starts.",

  month_format: "That month cannot be read.",

  organisation_name: "The organisation needs a name of 1 to 100 characters.",
  norm_days: "The days per year are 0 to 32767.",
  norm_in_past: "A new norm starts today or later.",
  norm_exists: "A norm from today is already in force.",

  tax_base: "Choose what the tax is taken of: the revenue or the profit.",
  tax_rate: "A rate is from 0% to 100%, with up to 2 decimals.",
  vat_month:
    "VAT starts, stops and changes its rate only from a month to come. To stop it, choose a month to come.",
  vat_rate_missing:
    "The organisation pays VAT on this date: enter the rate, 0% for no VAT. If there is no field for it, reload the page.",
  vat_not_taken:
    "This sum takes no VAT rate: the organisation does not pay VAT on its date, or the sum was entered before it did.",

  pay_tax_list_empty:
    "A list of taxes holds at least one tax. To remove taxes entered by mistake, delete the list.",
  pay_tax_name: "A tax needs a name of 1 to 100 characters.",
  pay_tax_kind: "Choose who pays the tax: withheld from pay or paid on top.",
  pay_tax_percent: "A rate is above 0% and up to 100%, with up to 2 decimals.",
  pay_tax_withheld_total:
    "The rates withheld from pay add up to 100% or more: nothing would be left to take home.",
  pay_tax_name_twice:
    "Two taxes withheld from pay, or two paid on top, have the same name.",

  already_administrator: "They are already an administrator.",
  remove_self: "You cannot remove yourself.",
  last_administrator: "The last administrator cannot be removed.",
  organisation_already_so: "The organisation already is so.",
  audit_limit: (p, say) => `Ask for 1 to ${say.text(p.max)} records.`,

  invitation_used: "This invitation has been used.",
  invitation_expired: "This invitation has expired. Ask for a new invitation.",
  invitation_revoked:
    "This invitation has been withdrawn. Ask for a new invitation.",
  invitation_deactivated: "This organisation is not available.",
  invitation_linked: "This employee is already linked to an account.",
  invitation_other_employee:
    "This account is already another employee of the organisation. Sign in with another account or ask the manager.",

  cost_category_name: "A category needs a name of 1 to 100 characters.",
  cost_category_name_taken:
    "The organisation already has a category with this name.",
  cost_category_has_costs:
    "A cost has this category, so it cannot be deleted. Hide it instead.",
  cost_name: "A cost needs a name of 1 to 100 characters.",
  cost_amount: "An amount has up to 10 digits and 2 decimals.",
  cost_kind:
    "A cost is either one-off, with no repeat and no end, or recurring.",
  cost_period: "A recurring cost repeats every 1, 3, 6 or 12 months.",
  cost_dates: "A cost cannot end before it starts.",
  cost_category_unknown:
    "That category is not one of the organisation's. Reload the page and try again.",
  cost_category_hidden:
    "That category is hidden. Choose another one or show it again.",
  cost_not_recurring:
    "Only a recurring cost is changed from a date or ended. Correct a one-off cost instead.",
  cost_change_date:
    "A change starts after the cost's first day and not after its last day.",
  cost_end_date: "A cost cannot end before its first day.",
  cost_must_end_by: (p, say) =>
    `The point is closed: a recurring cost of it must end by its last day, ${say.date(p.last_day)}.`,
  cost_before_bought: (p, say) =>
    `A cost of an item starts on or after the day it was bought, ${say.date(p.date)}.`,
  equipment_name: "An item needs a name of 1 to 100 characters.",
  equipment_price: "A price has up to 10 digits and 2 decimals.",
  equipment_useful_life:
    "A useful life is a whole number of months, at least 1.",
  equipment_move_date: (p, say) =>
    `The item's dates go in order: bought, then the moves, then out of use. This move meets ${say.date(p.date)}. Choose another date.`,
  equipment_same_place: "The item already stands there.",
  equipment_out_of_use: "The item is already out of use.",
  equipment_out_of_use_date: (p, say) =>
    `The item stands where it is since ${say.date(p.date)}: it goes out of use on that day or later.`,
  equipment_has_costs:
    "Costs name this item, so it cannot be deleted. Take it out of use instead.",
  equipment_dates: (p, say) =>
    `The item's dates go in order: bought, then the moves, then out of use, and its costs not before it was bought. This date meets ${say.date(p.date)}. Choose another date.`,
  costs_after_closing: (p, say) =>
    `Recurring costs of the point run past its last day: ${say.listed(
      (Array.isArray(p.costs) ? p.costs : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. End them before the closing date first.`,
  equipment_after_closing: (p, say) =>
    `Equipment stands at the point past its last day: ${say.listed(
      (Array.isArray(p.equipment) ? p.equipment : [])
        .map((i) => say.text((i as Record<string, unknown>).name))
        .join("; "),
    )}. Move it to another point or to shared, or take it out of use, first.`,
  order_type_open_order: (p, say) => {
    const o = (p.order ?? {}) as Record<string, unknown>;
    const kind =
      {
        on_site: "On site",
        takeaway: "Takeaway",
        shipment: "Shipment",
        to_stock: "To stock",
      }[String(o.type)] ?? say.text(o.type);
    return `${kind} has an open order at the point: number ${say.text(o.number)} of ${say.date(o.date)}. Finish or cancel it before turning the type off.`;
  },
  supply_not_ingredient: "Only an ingredient is received into stock.",
  supply_quantity: "A quantity is above zero, with up to four decimals.",
  supply_unit:
    "Enter the quantity in the card's unit, or in kilograms or litres.",
  supply_price_one:
    "Enter a price per kilogram, litre or piece, or a total — one of the two.",
  supply_price: "A price or a total is zero or more, with up to two decimals.",
  supply_future: "A supply is dated today or earlier.",
  supply_cancelled: "This supply is already cancelled.",
  supply_counted:
    "The product was counted since this supply: the count has set the quantity. A wrong price is changed on its batch.",
  stock_before_count: (p, say) =>
    `The product was counted on ${say.date(p.date)}: nothing is dated before that day. Choose a later date.`,
  conversion_quantity: "A quantity is above zero, with up to four decimals.",
  conversion_unit:
    "A quantity is in the card's unit, or in kilograms or litres for grams or millilitres.",
  conversion_future: "A conversion is dated today or earlier.",
  conversion_same: "Choose another product for what it becomes.",
  conversion_not_ingredient:
    "Both products are ingredients shown in the catalogue.",
  conversion_available: (p, say) =>
    `Not that much is available: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => {
          const r = c as Record<string, unknown>;
          return `${say.text(r.name)} (${say.text(r.available)})`;
        })
        .join("; "),
    )}. Convert less, or enter the supply or count it first.`,
  conversion_cancelled: "This conversion is already cancelled.",
  conversion_counted: (p, say) =>
    `Counted since the conversion: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. The count has set the quantity: convert back, or correct it by a count.`,
  conversion_gone: (p, say) =>
    `What came in is not all there any more: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => {
          const r = c as Record<string, unknown>;
          return `${say.text(r.name)} (${say.text(r.available)})`;
        })
        .join("; "),
    )}. Convert back what is left, or correct it by a count.`,
  batch_price: "A batch's price is zero or more, with up to two decimals.",
  stock_limits_both:
    "Fill in both the minimum and up to, or empty both to remove the limits.",
  stock_limits_minimum: "The minimum is above zero, with up to four decimals.",
  stock_limits_up_to: "Up to is above the minimum, with up to four decimals.",
  stock_limits_not_ingredient: "Limits are set for an ingredient.",
  restock_not_waiting:
    "The line no longer waits: it has been decided or withdrawn.",
  restock_no_lines: "Choose at least one line.",
  supply_restock_line:
    "This supply receives an ordered line of this point and product only.",
  request_from_restock:
    "This request was made from restocking: it is not changed, only cancelled.",
  restock_reason: "A reason has up to 300 characters.",
  restock_not_ordered: "Only an ordered line is taken back.",
  restock_came:
    "Something already came by this order: it cannot be taken back.",
  count_future: "A count is for today or an earlier day.",
  count_open: "The point has an open count. Finish or delete it first.",
  count_applied:
    "This count is applied and is not changed. A mistake is corrected by another count.",
  count_quantity: "What was found is zero or more, with up to four decimals.",
  count_out_of_scope: "This product is not among the ingredients of the count.",
  count_price_not_asked:
    "This product has a price at the point; no price is typed for it.",
  count_price_missing: (p, say) =>
    `Products with no price at the point have more than should be there: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. Type their prices per kilogram, litre or piece first.`,
  stock_after_closing: (p, say) =>
    `The point holds goods: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. Ship them to another point or count them to zero first.`,
  order_not_to_stock:
    "This point does not work to stock. Turn the type on in its settings first.",
  order_not_shipment:
    "This point does not ship. Turn the order type Shipment on in its settings first.",
  order_customer:
    "An order to ship is for another open point of the organisation, or for a guest with a name (up to 100 characters), a telephone (up to 30) and an address (up to 300).",
  order_from_stock: (p, say) =>
    `Not that much is available: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => {
          const r = c as Record<string, unknown>;
          return `${say.text(r.name)} (${say.text(r.available)})`;
        })
        .join("; "),
    )}. Take less from stock and make the rest.`,
  to_make_point:
    "Only a point that ships or works to stock has a plan of what to make.",
  order_not_shipped_again:
    "Only a completed order whose shipment was cancelled or not accepted is shipped again.",
  order_refunded_whole: "The order is refunded whole: nothing is left to ship.",
  order_not_completed: "Only a completed order is refunded.",
  order_shipment_open:
    "The order's shipment is ready or on the way: it is received, cancelled or not accepted first.",
  order_received:
    "What another point received is not refunded: it comes back by an order the other way.",
  order_refund:
    "Give back lines of the order, each once and never more than is left, or a guest's delivery price once.",
  order_missing: (p, say) =>
    `A product without a recipe is missing: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => {
          const r = c as Record<string, unknown>;
          return `${say.text(r.name)} (${say.text(r.missing)})`;
        })
        .join("; "),
    )}. Buy it and take it from stock, or order less.`,
  order_not_on_hand: (p, say) =>
    `What the order takes from stock is not all here: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => {
          const r = c as Record<string, unknown>;
          return `${say.text(r.name)} (${say.text(r.from_stock)}, ${say.text(r.on_hand)} here)`;
        })
        .join("; "),
    )}. Take less from stock and make the rest, or wait for the goods.`,
  order_product:
    "Only a product kept in stock and with a recipe is made to stock.",
  order_quantity: "A quantity is above zero, with up to four decimals.",
  order_no_lines: "An order makes at least one product.",
  order_future: "An order is dated today or earlier.",
  request_no_lines: "A request asks for at least one product.",
  request_quantity: "A quantity is above zero, with up to four decimals.",
  request_comment: "A comment has up to 500 characters.",
  request_point:
    "Goods are asked of another point of the organisation that is not closed.",
  request_product: "Only a shown product kept in stock is asked for.",
  request_product_twice:
    "A product is on one line of a request: change its quantity instead.",
  request_not_new:
    "This request is no longer new: it was accepted, declined or cancelled.",
  request_not_declinable:
    "This request can no longer be declined: it is done, declined or cancelled, or a shipment of it is ready or on the way.",
  request_decline_reason: "A reason has up to 300 characters.",
  request_guest:
    "A guest's request has a name (up to 100 characters), a telephone (up to 30) and an address (up to 300).",
  request_delivery_price:
    "A delivery price is zero or more, with up to two decimals.",
  request_no_price:
    "A product with no external price at this point is not offered to a guest.",
  request_payment_method: "A guest pays in cash, by card or by transfer.",
  request_paid:
    "A paid request is not changed, declined or cancelled: it is accepted.",
  request_ordered:
    "Only an accepted request whose order was cancelled gets a new order.",
  shipment_not_on_the_way:
    "Only a delivery on the way can be marked not accepted.",
  shipment_not_ready: "This shipment is no longer ready: it has left.",
  shipment_not_open:
    "This shipment is already received, cancelled or not accepted.",
  shipment_accepted:
    "Every line is confirmed once, with zero or more and never more than was sent.",
  shipment_nothing_accepted:
    "Nothing is accepted: when nothing arrived, the sender cancels the shipment.",
  order_not_open: "This order is no longer open.",
  order_product_twice:
    "A product is on one line of an order: change its quantity instead.",
  order_counted: (p, say) =>
    `Counted since the order: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. The count has set the balance; a wrong quantity is corrected by a count.`,
  order_made_gone: (p, say) =>
    `What the order made is not all here any more: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. Cancel an open shipment first, or correct the quantity by a count.`,
  orders_after_closing: (p, say) =>
    `The point has open orders: ${say.listed(
      (Array.isArray(p.orders) ? p.orders : [])
        .map((o) => {
          const r = o as Record<string, unknown>;
          return `number ${say.text(r.number)} of ${say.date(r.date)}`;
        })
        .join("; "),
    )}. Complete or cancel them before closing it.`,
  transfers_after_closing: (p, say) =>
    `The point has open requests or shipments: ${say.listed(
      [
        ...(Array.isArray(p.requests) ? p.requests : []).map((o) => {
          const r = o as Record<string, unknown>;
          return `a request with ${say.text(r.other)} for ${say.date(r.needed_on)}`;
        }),
        ...(Array.isArray(p.shipments) ? p.shipments : []).map((o) => {
          const r = o as Record<string, unknown>;
          return `a shipment with ${say.text(r.other)}`;
        }),
      ].join("; "),
    )}. Settle, decline or cancel them before closing it.`,
  equipment_point_closing: (p, say) =>
    `The point's closing date is ${say.date(p.closes_on)}: equipment is not left standing there after its last day. Choose another point or shared.`,

  claude_unknown_application:
    "This application is not known to Crew System, so it cannot connect.",
  claude_unknown_return_address:
    "This application asked to return to an address it has not declared, so it cannot connect.",
  claude_authorisation_request:
    "The connection request is not complete. Start connecting again in Claude.",
  claude_nothing_to_allow:
    "You do not hold the Claude right in any organisation. Ask the owner for it.",

  product_category_name: "A category needs a name of 1 to 100 characters.",
  product_category_name_taken:
    "The catalogue already has a category with this name.",
  product_category_has_products:
    "A card has this category, so it cannot be deleted. Hide it instead.",
  product_field_name: "A field needs a name of 1 to 100 characters.",
  product_field_name_taken:
    "The organisation already has a field with this name.",
  product_field_kind: "A field has one value, several values or a number.",
  product_field_unit:
    "A unit is up to 20 characters, and only a number has it.",
  product_field_has_values:
    "A product has a value of this field, so it cannot be deleted. It can be taken off the category.",
  product_field_number: "A number has no list of values.",
  product_field_option_name: "A value needs 1 to 100 characters.",
  product_field_option_exists: (p, say) =>
    `The field already has the value “${say.text(p.name)}”.`,
  product_field_option_used:
    "A product has this value, so it cannot be deleted.",
  category_fields_order:
    "The fields of the category have changed. Look at them and put them in order again.",
  product_field_value:
    "What is entered does not fit the field: one value, or a number from 0 with up to 4 decimals.",
  product_fields_changed:
    "The fields of the category or their values have changed. Close the form and open it again.",
  discount_name: "A discount needs a name of 1 to 100 characters.",
  discount_name_taken:
    "The organisation already has a discount with this name.",
  discount_value:
    "A discount is a percentage above 0 up to 100, or a sum above 0, with up to two decimals.",
  discount_used:
    "An order has already taken this discount, so it cannot be deleted. Hide it instead.",
  tag_name: "A tag needs a name of 1 to 50 characters.",
  tag_name_taken: "The organisation already has a tag with this name.",
  tag_used:
    "An order already carries this tag, so it cannot be deleted. Hide it instead.",
  consumables_order_type:
    "A consumable goes with an order on site, takeaway, by delivery or to stock.",
  consumables_quantity:
    "A consumable's quantity is above zero, with up to four decimals.",
  consumables_twice:
    "A consumable is on two lines of one type of order. Keep one.",
  consumables_not_product: "Only a card marked as a product has consumables.",
  consumables_not_consumable:
    "A line is not a consumable of the catalogue. Reload the page and try again.",
  sale_order_type:
    "This point does not take orders of this type. Choose another type.",
  sale_payment: "Choose how the guest pays: cash, card or transfer.",
  sale_tag:
    "That tag is not in the list any more. Reload the page and choose another.",
  sale_comment: "A comment has up to 500 characters.",
  refund_reason: "A refund's reason has up to 300 characters.",
  refund_method:
    "Choose how the money was given back: cash, card or transfer. Reload the page if it does not ask.",
  sale_delivery_complete:
    "A delivery is completed when its shipment is made. Take payment instead.",
  order_guest_in_sales:
    "A delivery to a guest is written in Sales. Here an order ships to another point.",
  sale_order_not_open:
    "This order is completed already. Reload the page to see it.",
  sale_discount:
    "That discount is not in the list any more. Reload the page and choose another.",
  sale_product:
    "A product is not sold here today: it has no price at this point. Reload the page and try again.",
  product_name: "A card needs a name of 1 to 100 characters.",
  product_name_taken: "The catalogue already has a card with this name.",
  product_unit: "A card's unit is grams, millilitres or pieces.",
  product_marks: "Mark the card as an ingredient, a product or both.",
  product_consumable_alone:
    "A consumable is neither an ingredient nor a product. Choose Consumable alone.",
  product_category_unknown:
    "That category is not one of the organisation's. Reload the page and try again.",
  product_category_hidden:
    "That category is hidden. Choose another one or show it again.",
  product_unit_fixed:
    "This card has already been used, so its unit cannot change.",
  product_contents:
    "What is inside one is a quantity above zero, up to four decimals, in grams or millilitres, and only for a card in pieces.",
  product_ingredient_in_stock:
    "A point still has this card in stock, so it stays an ingredient.",
  product_ingredient_shipped:
    "An open shipment carries this card, so it stays an ingredient.",
  product_consumable_recipe:
    "A consumable has no recipe. Remove the recipe first.",
  product_consumable_in_stock:
    "A point still has this card in stock, so it stays a consumable or becomes an ingredient.",
  product_consumable_shipped:
    "An open shipment carries this card, so it stays a consumable or becomes an ingredient.",
  product_consumable_in_recipes: (p, say) =>
    `This card stands in recipes: ${say.listed(
      (Array.isArray(p.recipes) ? p.recipes : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. Take it out of them first.`,
  product_consumable_goes_with: (p, say) =>
    `This consumable goes with products: ${say.listed(
      (Array.isArray(p.products) ? p.products : [])
        .map((c) => say.text((c as Record<string, unknown>).name))
        .join("; "),
    )}. Take it off them first.`,
  product_used:
    "This card has already been used, so it cannot be deleted. Hide it instead.",
  recipe_yield:
    "Say how much the recipe makes: more than zero, with up to four decimals.",
  recipe_minutes: "Minutes are zero or more, with up to two decimals.",
  recipe_quantity:
    "Each ingredient needs a quantity above zero, with up to four decimals.",
  recipe_unit:
    "An ingredient is entered in its own unit, or in kilograms or litres. Grams and millilitres do not convert into each other.",
  recipe_input_twice: "An ingredient is listed twice. Keep it on one line.",
  recipe_self: "A recipe cannot take its own card.",
  recipe_input_unknown:
    "An ingredient is not one of the organisation's cards. Reload the page and try again.",
  recipe_input_not_ingredient:
    "Only a card marked Ingredient can go into a recipe.",
  recipe_cycle: "This recipe would contain its own card through other recipes.",
  price_amount: "A price is zero or more, with up to two decimals.",
  price_needs_product:
    "Only a card marked Product has an external price. Mark it first.",
  price_needs_recipe:
    "An internal price is for an ingredient made by its recipe. Mark the card Ingredient and add a recipe first.",
};

const words: ListWords = {
  more: (n) => `and ${n} more`,
  somethingWentWrong: "Something went wrong",
  locale: "en-GB",
};

export const errorsEn = { sentences, words };
