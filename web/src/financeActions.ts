import { tr } from './terms'
export const cashActions = () => [
  ['investment', tr('command.investment'), tr('command.investment_alias')],
  ['profit_payout', tr('command.payout'), tr('command.payout_alias')],
  ['capital_return', tr('command.return'), tr('command.return_alias')],
  ['capital_to_budget', tr('command.capital_to_budget'), tr('command.capital_to_budget_alias')],
  ['profit_to_budget', tr('command.profit_to_budget'), tr('command.profit_to_budget_alias')],
  ['budget_withdrawal', tr('command.withdrawal'), tr('command.withdrawal_alias')],
] as const

export type CashAction = ReturnType<typeof cashActions>[number][0]
