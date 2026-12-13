import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

const apiTarget = 'http://127.0.0.1:8080'

// `/mcp` 既是 MCP 协议端点（POST /mcp），又是前端路由前缀（/mcp/tokens）。
// 浏览器直接访问或刷新 /mcp/tokens 属于 HTML 导航请求，必须交给 Vite 的 SPA fallback，
// 否则会被代理到后端，由 gin 返回纯文本 "404 page not found"。
// 注意：Vite 的 bypass 返回 false 是直接吐 404，只有返回 string 才会 next() 给 SPA fallback。
const isHtmlNavigation = (accept?: string) => !!accept && accept.includes('text/html')

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    host: "0.0.0.0",
    port: 5173,
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: true,
      },
      '/mcp': {
        target: apiTarget,
        changeOrigin: true,
        // MCP 客户端的 Accept 是 application/json / text/event-stream，不受影响
        bypass: (req) => (isHtmlNavigation(req.headers.accept) ? req.url : undefined),
      },
      '/openapi.json': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
      '/docs': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
})
