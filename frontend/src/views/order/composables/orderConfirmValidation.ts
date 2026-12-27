/** 固定购买数量：随机购票仅支持一张，对应一位购票人 */
export const CONFIRM_QUANTITY = 1

/** 确认订单的票数与购票人校验入参 */
export interface ConfirmSelection {
  /** 购票数量 */
  quantity: number
  /** 已选购票人 ID，一人一票，人数须等于数量 */
  ticketUserIds: string[]
  /** 节目限购，小于等于 0 表示不限购 */
  limitPerUser: number
  /** 余票数，null 表示未获取成功、不拦截提交 */
  remain: number | null
  /** 节目、票档与购票页是否就绪 */
  ready: boolean
}

/** 校验一人一票、限购与余票约束 */
export function canConfirmOrder(selection: ConfirmSelection): boolean {
  const {quantity, ticketUserIds, limitPerUser, remain, ready} = selection
  if (!ready || quantity !== CONFIRM_QUANTITY) return false
  if (ticketUserIds.length !== quantity || new Set(ticketUserIds).size !== quantity) return false
  if (limitPerUser > 0 && quantity > limitPerUser) return false
  if (remain !== null && quantity > remain) return false
  return true
}
