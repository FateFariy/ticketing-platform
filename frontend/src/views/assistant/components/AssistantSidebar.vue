<script lang="ts" setup>
import {ref} from 'vue'

defineProps<{
  preferenceCount: number
}>()

const emit = defineEmits<{
  (e: 'open-preferences'): void
}>()

/** 窄屏下记住范围与小贴士默认收起，桌面端由样式强制展开 */
const detailsOpen = ref(false)
</script>

<template>
  <aside aria-label="AI 助手侧栏" class="assistant-sidebar">
    <div class="assistant-sidebar__head">
      <span aria-hidden="true" class="assistant-sidebar__mark">AI</span>
      <div class="assistant-sidebar__brand">
        <span class="assistant-sidebar__title">AI 演出助手</span>
        <span class="assistant-sidebar__sub">Performing Arts</span>
      </div>
    </div>

    <button class="pref-entry" type="button" @click="emit('open-preferences')">
      <svg
        aria-hidden="true"
        class="pref-entry__icon"
        fill="none"
        height="18"
        stroke="currentColor"
        stroke-linecap="round"
        stroke-linejoin="round"
        stroke-width="1.8"
        viewBox="0 0 24 24"
        width="18"
      >
        <path d="M4 7h16M4 12h16M4 17h16"/>
        <circle class="pref-entry__knob" cx="9" cy="7" r="2"/>
        <circle class="pref-entry__knob" cx="15" cy="12" r="2"/>
        <circle class="pref-entry__knob" cx="8" cy="17" r="2"/>
      </svg>
      <span class="pref-entry__label">我的偏好</span>
      <span class="pref-entry__meta">
        <span>{{ preferenceCount > 0 ? `${preferenceCount} 项` : '暂无' }}</span>
        <svg
          aria-hidden="true"
          fill="none"
          height="13"
          stroke="currentColor"
          stroke-linecap="round"
          stroke-linejoin="round"
          stroke-width="2"
          viewBox="0 0 24 24"
          width="13"
        >
          <path d="M9 6l6 6-6 6"/>
        </svg>
      </span>
    </button>

    <button
      :aria-expanded="detailsOpen"
      aria-controls="assistant-sidebar-details"
      aria-label="记住范围与小贴士"
      class="assistant-sidebar__toggle"
      type="button"
      @click="detailsOpen = !detailsOpen"
    >
      <span>说明</span>
      <svg
        aria-hidden="true"
        class="assistant-sidebar__toggle-chevron"
        fill="none"
        height="13"
        stroke="currentColor"
        stroke-linecap="round"
        stroke-linejoin="round"
        stroke-width="2"
        viewBox="0 0 24 24"
        width="13"
      >
        <path d="M6 9l6 6 6-6"/>
      </svg>
    </button>

    <div
      id="assistant-sidebar-details"
      :class="{ 'is-open': detailsOpen }"
      class="assistant-sidebar__details"
    >
      <dl aria-label="记住范围说明" class="assistant-sidebar__rules">
        <div class="assistant-sidebar__rule">
          <dt>长期记住</dt>
          <dd>类型 · 场馆 · 艺人的喜欢与不喜欢</dd>
        </div>
        <div class="assistant-sidebar__rule">
          <dt>仅本次对话</dt>
          <dd>城市 · 时间 · 预算 · 本轮排除</dd>
        </div>
        <div class="assistant-sidebar__rule">
          <dt>交易</dt>
          <dd>只推荐，下单请跳转演出详情</dd>
        </div>
      </dl>

      <div class="assistant-sidebar__tip">
        <b class="assistant-sidebar__tip-label">
          <span aria-hidden="true" class="assistant-sidebar__tip-dot"></span>
          小贴士
        </b>
        <p>
          说清城市、时间与预算，我会更快找到合适的演出；说一句「别推荐儿童剧」，我会记成长期偏好。
        </p>
      </div>
    </div>
  </aside>
</template>

<style lang="scss" scoped>
.assistant-sidebar {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 20px 18px 18px;
  background: var(--tk-assistant-surface);
  border-radius: var(--tk-radius-card);
}

.assistant-sidebar__head {
  display: flex;
  gap: 10px;
  align-items: center;
  padding: 0 2px 16px;
  border-bottom: 1px solid var(--tk-assistant-hairline);
}

.assistant-sidebar__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 34px;
  height: 34px;
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  font-weight: 700;
  color: var(--tk-color-acid);
  letter-spacing: 1px;
  background: var(--tk-assistant-ink);
  border-radius: var(--tk-radius-sm);
}

.assistant-sidebar__brand {
  min-width: 0;
}

.assistant-sidebar__title {
  display: block;
  font-family: var(--tk-font-serif);
  font-size: 16px;
  font-weight: 900;
  line-height: 22px;
  color: var(--tk-assistant-ink);
  letter-spacing: 0.6px;
}

.assistant-sidebar__sub {
  display: block;
  margin-top: 2px;
  font-family: var(--tk-font-num);
  font-size: 10px;
  line-height: 13px;
  color: var(--tk-assistant-muted);
  text-transform: uppercase;
  letter-spacing: 1.6px;
}

.pref-entry {
  display: flex;
  gap: 10px;
  align-items: center;
  width: 100%;
  height: 44px;
  padding: 0 12px;
  margin-top: 14px;
  font: inherit;
  color: var(--tk-assistant-ink);
  text-align: left;
  cursor: pointer;
  background: var(--tk-assistant-raised);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-sm);
  box-shadow: 0 1px 2px rgb(20 19 19 / 4%);
  transition: border-color var(--tk-assistant-motion-fast),
  box-shadow var(--tk-assistant-motion-fast),
  transform var(--tk-assistant-motion-fast);

  &:hover {
    border-color: var(--tk-assistant-hairline-strong);
    box-shadow: var(--tk-assistant-shadow-float);
  }

  &:hover .pref-entry__meta svg {
    color: var(--tk-assistant-accent);
    transform: translateX(2px);
  }

  &:active {
    transform: translateY(1px);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-assistant-accent);
    outline-offset: 2px;
  }
}

.pref-entry__icon {
  flex: none;
  color: var(--tk-assistant-accent);
}

.pref-entry__knob {
  fill: var(--tk-assistant-raised);
}

.pref-entry__label {
  flex: 1;
  font-size: var(--tk-font-chip);
  font-weight: 500;
}

.pref-entry__meta {
  display: inline-flex;
  gap: 4px;
  align-items: center;
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-muted);

  svg {
    display: block;
    color: var(--tk-assistant-muted);
    transition: transform var(--tk-assistant-motion-fast),
    color var(--tk-assistant-motion-fast);
  }
}

.assistant-sidebar__toggle {
  display: none;
}

.assistant-sidebar__details {
  display: contents;
}

.assistant-sidebar__rules {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 16px;
  margin: 20px 2px 20px;
  border-top: 1px solid var(--tk-assistant-hairline);
}

.assistant-sidebar__rule {
  dt {
    font-size: var(--tk-font-badge);
    line-height: 16px;
    color: var(--tk-assistant-muted);
    letter-spacing: 0.3px;
  }

  dd {
    margin: 2px 0 0;
    font-size: var(--tk-font-xs);
    line-height: 18px;
    color: var(--tk-assistant-ink-2);
  }
}

.assistant-sidebar__tip {
  padding-top: 14px;
  margin-top: auto;
  border-top: 1px solid var(--tk-assistant-hairline);

  p {
    margin: 6px 0 0;
    font-size: var(--tk-font-xs);
    line-height: 19px;
    color: var(--tk-assistant-ink-2);
  }
}

.assistant-sidebar__tip-label {
  display: flex;
  gap: 6px;
  align-items: center;
  font-size: var(--tk-font-badge);
  font-weight: 700;
  line-height: 16px;
  color: var(--tk-assistant-ink);
  letter-spacing: 0.5px;
}

.assistant-sidebar__tip-dot {
  flex: none;
  width: 6px;
  height: 6px;
  background: var(--tk-color-acid);
  border-radius: 50%;
}

@media (max-width: 900px) {
  .assistant-sidebar {
    flex-direction: row;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    padding: 10px 12px;
  }

  .assistant-sidebar__head {
    flex: 1 1 auto;
    min-width: 0;
    padding: 0;
    border-bottom: 0;
  }

  .assistant-sidebar__mark {
    width: 28px;
    height: 28px;
    font-size: 10px;
  }

  .assistant-sidebar__title {
    font-size: 15px;
    line-height: 20px;
  }

  .assistant-sidebar__sub {
    display: none;
  }

  .pref-entry {
    flex: none;
    gap: 6px;
    width: auto;
    height: 34px;
    padding: 0 10px;
    margin-top: 0;
  }

  .pref-entry__icon {
    display: none;
  }

  .assistant-sidebar__toggle {
    display: inline-flex;
    flex: none;
    gap: 2px;
    align-items: center;
    height: 34px;
    padding: 0 9px;
    font: inherit;
    font-size: var(--tk-font-badge);
    color: var(--tk-assistant-ink-2);
    cursor: pointer;
    background: transparent;
    border: 1px solid var(--tk-assistant-hairline);
    border-radius: var(--tk-radius-sm);
  }

  .assistant-sidebar__toggle-chevron {
    transition: transform var(--tk-assistant-motion-fast);
  }

  .assistant-sidebar__toggle[aria-expanded='true'] .assistant-sidebar__toggle-chevron {
    transform: rotate(180deg);
  }

  .assistant-sidebar__details {
    display: none;
    flex: 1 1 100%;
    flex-direction: column;
    min-width: 0;
    padding: 2px 2px 4px;
  }

  .assistant-sidebar__details.is-open {
    display: flex;
  }

  .assistant-sidebar__rules {
    gap: 10px;
    padding-top: 12px;
    margin: 8px 0 0;
  }

  .assistant-sidebar__tip {
    padding-top: 12px;
    margin-top: 12px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .pref-entry,
  .pref-entry__meta svg,
  .assistant-sidebar__toggle-chevron {
    transition: none;
  }

  .pref-entry:active {
    transform: none;
  }
}
</style>
