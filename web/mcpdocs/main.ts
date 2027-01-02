import '../landing/javascript/analytics.js'
import { createApp } from 'vue'
import App from './App.vue'
import './styles.css'

const root = document.getElementById('app')!
createApp(App, { mode: root.dataset.mode, endpoint: root.dataset.endpoint }).mount(root)
