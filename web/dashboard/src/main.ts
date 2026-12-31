import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import App from './Workspace.vue'
import './styles.css'
const router = createRouter({
  history: createWebHashHistory(),
  routes: [{ path: '/:page?', component: App }],
})
router.isReady().then(() => (document.documentElement.dataset.ready = 'true'))
createApp(App).use(router).mount('#app')
