import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiTarget = env.VITE_API_TARGET || 'http://127.0.0.1:8070'
  // 支持部署到子路径：构建时设置 VITE_BASE=/admin/ 即可
  let base = (env.VITE_BASE || '/').trim()
  if (!base.startsWith('/')) base = `/${base}`
  if (!base.endsWith('/')) base = `${base}/`
  // MCP 协议端点不经过前端代理，外部 Agent 直连后端；开发环境默认指向后端直连地址。
  const mcpFallback =
    env.VITE_MCP_ENDPOINT || (mode === 'development' ? `${apiTarget.replace(/\/$/, '')}/mcp` : '')

  const proxy: Record<string, any> = {
    '/api': {
      target: apiTarget,
      changeOrigin: true,
    },
    '/openapi.json': {
      target: apiTarget,
      changeOrigin: true,
    },
    '/docs': {
      target: apiTarget,
      changeOrigin: true,
    },
  }
  // 子路径部署（如 VITE_BASE=/admin/）时，前端请求会带 /admin 前缀，开发代理需同步剥离前缀。
  if (base !== '/') {
    const prefix = base.replace(/\/$/, '')
    proxy[`${prefix}/api`] = {
      target: apiTarget,
      changeOrigin: true,
      rewrite: (p: string) => p.slice(prefix.length),
    }
  }

  return {
    base,
    define: {
      __BA_MCP_FALLBACK__: JSON.stringify(mcpFallback),
    },
    plugins: [vue(), tailwindcss()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    server: {
      host: '0.0.0.0',
      port: 5173,
      proxy,
    },
  }
})
