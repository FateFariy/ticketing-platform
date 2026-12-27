/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<object, object, unknown>
  export default component
}

// 环境变量类型声明，键名与 .env.development / .env.production 保持一致
interface ImportMetaEnv {
  // 业务接口统一前缀
  readonly VITE_API_BASE: string
  // 用户服务地址
  readonly VITE_USER_API: string
  // 演出项目服务地址
  readonly VITE_PROGRAM_API: string
  // 订单服务地址
  readonly VITE_ORDER_API: string
  // 支付服务地址
  readonly VITE_PAY_API: string
  // 智能助手服务地址
  readonly VITE_ASSISTANT_API: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
