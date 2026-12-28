import assert from 'node:assert/strict'
import test from 'node:test'

import type {FavoriteItem, ListFavoriteResp} from '../../../../api/types/user'
import {useFavorites} from '../useFavorites.ts'

function makeItem(programId: string): FavoriteItem {
  return {
    programId,
    shelfStatus: 2,
    title: `节目 ${programId}`,
    imageUrl: '',
    city: '上海',
    venue: '大剧院',
    showTime: '2026-01-01 19:30:00',
    minPrice: '280',
    genres: ['话剧'],
  }
}

function createHarness(initial: { items: FavoriteItem[]; total: number; page?: number }) {
  const calls: Array<{ page: number; pageSize: number }> = []
  let response: ListFavoriteResp = {items: initial.items, total: initial.total}
  const favorites = useFavorites({
    listFavorite: async (params) => {
      calls.push({page: params.page ?? 1, pageSize: params.pageSize ?? 20})
      return response
    },
  })
  if (initial.page && initial.page > 1) {
    favorites.page.value = initial.page
  }
  return {
    ...favorites,
    calls,
    setResponse(next: ListFavoriteResp) {
      response = next
    },
  }
}

test('点击取消收藏立即移除卡片并递减总数', async () => {
  const h = createHarness({items: [makeItem('1'), makeItem('2')], total: 21})
  await h.retry()

  h.optimisticRemove('2')

  assert.deepEqual(
    h.items.value.map((item) => item.programId),
    ['1'],
  )
  assert.equal(h.total.value, 20)
})

test('取消失败将卡片按原位置恢复且不重新请求列表', async () => {
  const h = createHarness({items: [makeItem('1'), makeItem('2'), makeItem('3')], total: 21})
  await h.retry()
  const callsBefore = h.calls.length

  h.optimisticRemove('2')
  await h.settleRemove(true, '2')

  assert.deepEqual(
    h.items.value.map((item) => item.programId),
    ['1', '2', '3'],
  )
  assert.equal(h.total.value, 21)
  assert.equal(h.calls.length, callsBefore)
})

test('取消成功静默刷新当前页', async () => {
  const h = createHarness({items: [makeItem('1'), makeItem('2')], total: 21})
  await h.retry()
  h.setResponse({items: [makeItem('1'), makeItem('3')], total: 20})

  h.optimisticRemove('2')
  await h.settleRemove(false, '2')

  assert.equal(h.calls.length, 2)
  assert.deepEqual(
    h.items.value.map((item) => item.programId),
    ['1', '3'],
  )
  assert.equal(h.total.value, 20)
  assert.equal(h.page.value, 1)
})

test('移除当前页最后一条且存在更早分页时自动回退上一页', async () => {
  const h = createHarness({items: [makeItem('21')], total: 21, page: 2})
  await h.retry()
  h.setResponse({items: [makeItem('20')], total: 20})

  h.optimisticRemove('21')
  await h.settleRemove(false, '21')

  assert.equal(h.page.value, 1)
  assert.equal(h.calls.at(-1)?.page, 1)
  assert.deepEqual(
    h.items.value.map((item) => item.programId),
    ['20'],
  )
})
