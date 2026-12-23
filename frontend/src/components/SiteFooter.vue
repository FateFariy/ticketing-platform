<script setup lang="ts">
import { RouterLink } from 'vue-router'

const COLUMNS = [
  {
    title: '发现',
    links: [
      { label: '首页推荐', to: '/' },
      { label: '演出检索', to: '/search' },
      { label: 'AI 助手', to: '/assistant' },
    ],
  },
  {
    title: '我的',
    links: [
      { label: '我的订单', to: '/orders' },
      { label: '我的收藏', to: '/favorites' },
      { label: '我的信息', to: '/profile' },
    ],
  },
] as const
</script>

<template>
  <footer class="site-foot" aria-label="页脚">
    <div class="site-foot__inner">
      <div class="site-foot__brand">
        <RouterLink class="site-foot__logo" to="/" aria-label="聚票首页">
          <span class="site-foot__mark" aria-hidden="true">
            <svg viewBox="0 0 24 24">
              <path
                d="M2 9a3 3 0 0 1 0 6v2a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-2a3 3 0 0 1 0-6V7a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2Z"
              />
              <path d="M13 5v2" />
              <path d="M13 17v2" />
              <path d="M13 11v2" />
            </svg>
          </span>
          <span class="site-foot__wordmark">
            <b>聚票</b>
            <span>Performing Arts</span>
          </span>
        </RouterLink>
        <p class="site-foot__desc">
          聚票 ·
          演出票务平台。汇集演唱会、话剧、音乐剧、舞剧与音乐会，选场、选票档、下单支付一站完成。
        </p>
      </div>

      <nav
        v-for="column in COLUMNS"
        :key="column.title"
        class="site-foot__col"
        :aria-label="column.title"
      >
        <h2>{{ column.title }}</h2>
        <ul>
          <li v-for="link in column.links" :key="link.label">
            <RouterLink :to="link.to">{{ link.label }}</RouterLink>
          </li>
        </ul>
      </nav>

      <nav class="site-foot__col" aria-label="帮助">
        <h2>帮助</h2>
        <ul>
          <li><a href="#">购票须知</a></li>
          <li><a href="#">退换政策</a></li>
          <li><a href="tel:4000000000">客服热线 400-000-0000</a></li>
        </ul>
      </nav>
    </div>
  </footer>
</template>

<style scoped lang="scss">
.site-foot {
  margin-top: auto;
  background: var(--tk-color-surface);
  border-top: 1px solid var(--tk-color-border);
}

.site-foot__inner {
  display: grid;
  grid-template-columns: 1.5fr 1fr 1fr 1fr;
  gap: var(--tk-space-10);
  align-items: start;
  max-width: var(--tk-content-max-width);
  margin: 0 auto;
  padding: var(--tk-space-8) 40px 44px;
}

.site-foot__brand {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--tk-space-3);
}

.site-foot__logo {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}

.site-foot__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 38px;
  height: 38px;
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);

  svg {
    width: 20px;
    height: 20px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
}

.site-foot__wordmark {
  display: flex;
  flex-direction: column;
  gap: 3px;

  b {
    font-family: var(--tk-font-serif);
    font-size: 22px;
    font-weight: 900;
    line-height: 24px;
    color: var(--tk-color-text);
    letter-spacing: 3px;
  }

  span {
    font-family: var(--tk-font-num);
    font-size: 9px;
    line-height: 12px;
    color: var(--tk-color-text-muted);
    text-transform: uppercase;
    letter-spacing: 2px;
  }
}

.site-foot__desc {
  max-width: 340px;
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  line-height: 21px;
}

.site-foot__col {
  h2 {
    margin: var(--tk-space-1) 0 var(--tk-space-3);
    color: var(--tk-color-text);
    font-size: var(--tk-font-chip);
    font-weight: 600;
    letter-spacing: 0.5px;
  }

  ul {
    display: flex;
    flex-direction: column;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  a {
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-xs);
    line-height: 18px;

    &:hover {
      color: var(--tk-color-primary);
    }
  }
}

@media (max-width: 900px) {
  .site-foot__inner {
    grid-template-columns: 1fr 1fr;
    gap: var(--tk-space-6);
    padding: var(--tk-space-7) var(--tk-space-4) var(--tk-space-8);
  }

  .site-foot__brand {
    grid-column: 1 / -1;
  }
}
</style>
