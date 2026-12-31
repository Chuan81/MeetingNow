import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { ElButton, ElCheckbox, ElDialog, ElForm, ElFormItem, ElIcon, ElInput, ElInputNumber } from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import './style.css'
import App from './App.vue'
import router from './router'

const app = createApp(App)
for (const component of [ElButton, ElCheckbox, ElDialog, ElForm, ElFormItem, ElIcon, ElInput, ElInputNumber]) {
  app.component(component.name!, component)
}
app.use(createPinia())
app.use(router)
app.mount('#app')
