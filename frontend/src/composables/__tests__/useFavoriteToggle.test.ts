import assert from 'node:assert/strict'
import test from 'node:test'
import {ref} from 'vue'

import {useFavoriteToggle} from '../useFavoriteToggle.ts'

const PROGRAM_ID = '1001'
const ERROR_DURATION = 20

interface ToggleEvent {
  type: 'optimistic' | 'change'
  favorited: boolean
  programId: string
}

function createDeferred(): {
  promise: Promise<void>
  resolve: () => void
  reject: (reason?: unknown) => void
} {
  let resolve!: () => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<void>((res, rej) => {
    resolve = res
    reject = rej
  })
  return {promise, resolve, reject}
}

function createHarness(
  options: {
    initialFavorite?: boolean
    addFavorite?: (programId: string) => Promise<void>
    deleteFavorite?: (programId: string) => Promise<void>
  } = {},
) {
  const loggedIn = ref(true)
  const initialFavorite = ref(options.initialFavorite ?? false)
  const events: ToggleEvent[] = []
  const addCalls: string[] = []
  const deleteCalls: string[] = []
  let loginModalCalls = 0

  const toggle = useFavoriteToggle({
    programId: PROGRAM_ID,
    initialFavorite: () => initialFavorite.value,
    errorDuration: ERROR_DURATION,
    deps: {
      isLoggedIn: () => loggedIn.value,
      openLoginModal: () => {
        loginModalCalls += 1
      },
      addFavorite: (programId) => {
        addCalls.push(programId)
        return options.addFavorite?.(programId) ?? Promise.resolve()
      },
      deleteFavorite: (programId) => {
        deleteCalls.push(programId)
        return options.deleteFavorite?.(programId) ?? Promise.resolve()
      },
    },
    onOptimistic: (favorited, programId) => {
      events.push({type: 'optimistic', favorited, programId})
    },
    onSettled: (favorited, programId) => {
      events.push({type: 'change', favorited, programId})
    },
  })

  return {
    ...toggle,
    loggedIn,
    initialFavorite,
    events,
    addCalls,
    deleteCalls,
    get loginModalCalls() {
      return loginModalCalls
    },
  }
}

test('未登录点击唤起登录弹窗，不调用增删接口也不触发事件', async () => {
  const h = createHarness()
  h.loggedIn.value = false

  await h.toggle()

  assert.equal(h.loginModalCalls, 1)
  assert.deepEqual(h.addCalls, [])
  assert.deepEqual(h.deleteCalls, [])
  assert.deepEqual(h.events, [])
  assert.equal(h.favorited.value, false)
  h.dispose()
})

test('新增收藏乐观切换，成功后发出 optimistic 与最终态 change', async () => {
  const h = createHarness()

  await h.toggle()

  assert.equal(h.favorited.value, true)
  assert.deepEqual(h.addCalls, [PROGRAM_ID])
  assert.deepEqual(h.events, [
    {type: 'optimistic', favorited: true, programId: PROGRAM_ID},
    {type: 'change', favorited: true, programId: PROGRAM_ID},
  ])
  h.dispose()
})

test('取消收藏乐观切换，成功后发出 optimistic 与最终态 change', async () => {
  const h = createHarness({initialFavorite: true})

  await h.toggle()

  assert.equal(h.favorited.value, false)
  assert.deepEqual(h.deleteCalls, [PROGRAM_ID])
  assert.deepEqual(h.events, [
    {type: 'optimistic', favorited: false, programId: PROGRAM_ID},
    {type: 'change', favorited: false, programId: PROGRAM_ID},
  ])
  h.dispose()
})

test('请求进行中重复点击不重复发起请求', async () => {
  const pending = createDeferred()
  const h = createHarness({addFavorite: () => pending.promise})

  const first = h.toggle()
  await h.toggle()
  assert.equal(h.addCalls.length, 1)

  pending.resolve()
  await first
  h.dispose()
})

test('新增失败回滚收藏态、显示错误并在指定时长后自动消失', async () => {
  const h = createHarness({addFavorite: () => Promise.reject(new Error('fail'))})

  await h.toggle()

  assert.equal(h.favorited.value, false)
  assert.equal(h.error.value, true)
  assert.deepEqual(h.events, [
    {type: 'optimistic', favorited: true, programId: PROGRAM_ID},
    {type: 'change', favorited: false, programId: PROGRAM_ID},
  ])
  await new Promise((resolve) => setTimeout(resolve, ERROR_DURATION + 10))
  assert.equal(h.error.value, false)
  h.dispose()
})

test('取消失败回滚收藏态并发出回滚后的最终态', async () => {
  const h = createHarness({
    initialFavorite: true,
    deleteFavorite: () => Promise.reject(new Error('fail')),
  })

  await h.toggle()

  assert.equal(h.favorited.value, true)
  assert.equal(h.error.value, true)
  assert.deepEqual(h.events, [
    {type: 'optimistic', favorited: false, programId: PROGRAM_ID},
    {type: 'change', favorited: true, programId: PROGRAM_ID},
  ])
  h.dispose()
})

test('登出立即重置收藏态，在途请求失败不再回滚', async () => {
  const pending = createDeferred()
  const h = createHarness({
    initialFavorite: true,
    deleteFavorite: () => pending.promise,
  })

  const inFlight = h.toggle()
  assert.equal(h.favorited.value, false)
  h.loggedIn.value = false
  assert.equal(h.favorited.value, false)

  pending.reject(new Error('unauthorized'))
  await inFlight

  assert.equal(h.favorited.value, false)
  assert.equal(h.error.value, false)
  assert.deepEqual(h.events, [
    {type: 'optimistic', favorited: false, programId: PROGRAM_ID},
    {type: 'change', favorited: false, programId: PROGRAM_ID},
  ])
  h.dispose()
})

test('initialFavorite 变化在空闲时同步内部收藏态', () => {
  const h = createHarness()

  h.initialFavorite.value = true
  assert.equal(h.favorited.value, true)

  h.initialFavorite.value = false
  assert.equal(h.favorited.value, false)
  h.dispose()
})
