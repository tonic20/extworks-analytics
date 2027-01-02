import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { viteSingleFile } from 'vite-plugin-singlefile'
export default defineConfig(({ mode }) => {
  if (mode === 'demo') {
    // Vite normally keeps icon links external. The offline demo travels as one file.
    const logo = readFileSync(new URL('./landing/images/logo.svg', import.meta.url), 'base64')
    return {
      root: 'dashboard',
      plugins: [
        vue(),
        {
          name: 'inline-demo-icon',
          transformIndexHtml: {
            order: 'pre',
            handler: (html) =>
              html.replace('../landing/images/logo.svg', 'data:image/svg+xml;base64,' + logo),
          },
        },
        viteSingleFile(),
      ],
    }
  }
  return {
    plugins: [vue()],
    build: {
      assetsDir: 'assets/build',
      assetsInlineLimit: 0,
      rolldownOptions: {
        output: {
          codeSplitting: {
            groups: [
              { name: 'charts', test: /node_modules\/echarts\//, includeDependenciesRecursively: false },
              {
                name: 'renderer',
                test: /node_modules\/(zrender|tslib)\//,
                includeDependenciesRecursively: false,
              },
              {
                name: 'vue',
                test: /node_modules\/(@vue|vue|vue-router)\//,
                includeDependenciesRecursively: false,
              },
            ],
          },
        },
        input: {
          landing: 'landing/index.html',
          login: 'login/index.html',
          dashboard: 'dashboard/index.html',
          apidocs: 'apidocs/index.html',
          mcpdocs: 'mcpdocs/index.html',
        },
      },
    },
  }
})
