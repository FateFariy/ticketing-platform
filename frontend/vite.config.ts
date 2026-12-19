import { fileURLToPath, URL } from 'node:url'

import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // 读取当前 mode 下的环境变量，代理目标地址全部来自环境变量
  const env = loadEnv(mode, process.cwd())

  return {
    plugins: [
      vue(),
      vueDevTools(),
      // Element Plus API 按需自动引入；样式同样走 sass 源文件，确保函数式组件继承主题覆盖
      AutoImport({
        resolvers: [ElementPlusResolver({ importStyle: 'sass' })],
        dts: 'src/auto-imports.d.ts',
      }),
      // Element Plus 组件按需注册，样式使用 sass 源文件以便主题覆盖
      Components({
        resolvers: [ElementPlusResolver({ importStyle: 'sass' })],
        dts: 'src/components.d.ts',
      }),
    ],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    css: {
      preprocessorOptions: {
        scss: {
          // 注入 Element Plus 主题变量与自定义样式
          additionalData: '@use "@/styles/element/index.scss" as *;',
        },
      },
    },
    server: {
      // 单入口代理：前端只请求 /api/v1，按业务路径前缀转发到各服务
      proxy: {
        '/api/v1/users': {
          target: env.VITE_USER_API,
          changeOrigin: true,
        },
        '/api/v1/ticket-users': {
          target: env.VITE_USER_API,
          changeOrigin: true,
        },
        '/api/v1/wishlists': {
          target: env.VITE_USER_API,
          changeOrigin: true,
        },
        '/api/v1/program-types': {
          target: env.VITE_PROGRAM_API,
          changeOrigin: true,
        },
        '/api/v1/programs': {
          target: env.VITE_PROGRAM_API,
          changeOrigin: true,
        },
        // 节目海报由 program 服务静态提供，开发与业务接口同源代理
        '/static': {
          target: env.VITE_PROGRAM_API,
          changeOrigin: true,
        },
        '/api/v1/orders': {
          target: env.VITE_ORDER_API,
          changeOrigin: true,
        },
        '/api/v1/runs': {
          target: env.VITE_ASSISTANT_API,
          changeOrigin: true,
        },
        '/api/v1/conversations': {
          target: env.VITE_ASSISTANT_API,
          changeOrigin: true,
        },
        '/api/v1/preferences': {
          target: env.VITE_ASSISTANT_API,
          changeOrigin: true,
        },
      },
    },
  }
})
