import { readFileSync } from 'node:fs'
import { fileURLToPath, pathToFileURL, URL } from 'node:url'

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

  // Element Plus 主题入口同时作为注入模块与组件库裸名 common/var 的统一落点
  const elementThemePath = fileURLToPath(new URL('./src/styles/element/index.scss', import.meta.url))
  const elementThemeUrl = pathToFileURL(elementThemePath)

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
          // 注入 Element Plus 主题变量与自定义样式；
          // 主题入口与 var.scss 自身经主题入口转发，跳过注入以免形成自引用循环
          additionalData: (source: string, filename: string) =>
            /(?:theme-chalk[\\/]src[\\/]common[\\/]var|styles[\\/]element[\\/]index)\.scss$/.test(
              filename,
            )
              ? source
              : `@use "@/styles/element/index.scss" as *;\n${source}`,
          importers: [
            {
              canonicalize(url: string) {
                // Element Plus 组件样式以裸名引用 common/var；统一指向主题入口，
                // 避免与注入的 @use 形成两个全局模块导致变量名歧义
                if (
                  url === '@/styles/element/index.scss' ||
                  url === 'common/var' ||
                  url === 'common/var.scss' ||
                  url === '../common/var' ||
                  url === '../common/var.scss'
                ) {
                  return elementThemeUrl
                }
                return null
              },
              load(canonicalUrl: URL) {
                if (canonicalUrl.href === elementThemeUrl.href) {
                  return { contents: readFileSync(elementThemePath, 'utf8'), syntax: 'scss' }
                }
                return null
              },
            },
          ],
        },
      },
    },
    server: {
      // 允许通过预览/隧道域名访问 dev server（Vite 默认会拦截未知 Host）
      allowedHosts: ['99eeb56145874ac095bab0dae3d96d67.hn.takin.cc'],
      // 单入口代理：前端只请求 /api/v1，按服务级业务前缀转发到各服务；
      // 尾斜杠键避免命中相邻服务名，服务路由均带具名子路径，不存在服务根端点
      proxy: {
        '/api/v1/user/': {
          target: env.VITE_USER_API,
          changeOrigin: true,
        },
        '/api/v1/program/': {
          target: env.VITE_PROGRAM_API,
          changeOrigin: true,
        },
        // 节目海报由 program 服务静态提供，开发与业务接口同源代理
        '/static': {
          target: env.VITE_PROGRAM_API,
          changeOrigin: true,
        },
        '/api/v1/order/': {
          target: env.VITE_ORDER_API,
          changeOrigin: true,
        },
        '/api/v1/pay/': {
          target: env.VITE_PAY_API,
          changeOrigin: true,
        },
        '/api/v1/assistant/': {
          target: env.VITE_ASSISTANT_API,
          changeOrigin: true,
        },
      },
    },
  }
})
