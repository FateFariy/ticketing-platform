import assert from 'node:assert/strict'
import test from 'node:test'

import {canConfirmOrder, type ConfirmSelection} from '../orderConfirmValidation.ts'

function selection(overrides: Partial<ConfirmSelection> = {}): ConfirmSelection {
  return {
    quantity: 1,
    ticketUserIds: ['1'],
    limitPerUser: 4,
    remain: 10,
    ready: true,
    ...overrides,
  }
}

test('一张票对应一位购票人时允许提交', () => {
  assert.equal(canConfirmOrder(selection()), true)
})

test('未选购票人或选购人数超过票数时不允许提交', () => {
  assert.equal(canConfirmOrder(selection({ticketUserIds: []})), false)
  assert.equal(canConfirmOrder(selection({ticketUserIds: ['1', '2']})), false)
})

test('购票人重复时不允许提交', () => {
  assert.equal(canConfirmOrder(selection({ticketUserIds: ['1', '1']})), false)
})

test('购买数量非固定一张时不允许提交', () => {
  assert.equal(canConfirmOrder(selection({quantity: 2, ticketUserIds: ['1', '2']})), false)
})

test('超出限购或余票不足时不允许提交', () => {
  assert.equal(canConfirmOrder(selection({limitPerUser: 0})), true)
  assert.equal(canConfirmOrder(selection({limitPerUser: 1, ticketUserIds: ['1', '2']})), false)
  assert.equal(canConfirmOrder(selection({remain: 0})), false)
})

test('余量未获取成功时不以余票拦截', () => {
  assert.equal(canConfirmOrder(selection({remain: null})), true)
})

test('页面数据未就绪时不允许提交', () => {
  assert.equal(canConfirmOrder(selection({ready: false})), false)
})
