import { createApp } from 'vue'
import { createPinia } from 'pinia'

import App from './App.vue'
import router from './router'
import '@/styles/tokens.scss'
import '@/styles/reset.scss'

const app = createApp(App)

// Pinia 必须先于 router 安装：路由守卫在首次导航时会读取登录态
app.use(createPinia())
app.use(router)

app.mount('#app')
