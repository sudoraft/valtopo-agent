// Vite build of the local UI. The output goes to ../internal/localui/dist, which the Go binary embeds.
// During development, "bun run dev" proxies /api to a running agent (VALTOPO_AGENT_URL, default 127.0.0.1:7878).
import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import Icons from 'unplugin-icons/vite'
import { defineConfig } from 'vite'

const agentURL = process.env.VALTOPO_AGENT_URL ?? 'http://127.0.0.1:7878'

export default defineConfig({
  plugins: [vue(), tailwindcss(), Icons({ compiler: 'vue3', scale: 1 })],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  build: {
    outDir: '../internal/localui/dist',
    emptyOutDir: true,
    // Fonts and icons are bundled as files: the agent's Content-Security-Policy allows only its own origin.
    assetsInlineLimit: 0,
    chunkSizeWarningLimit: 900,
  },
  server: {
    port: 5178,
    proxy: {
      // The agent rejects a state-changing request whose Origin differs from its Host, so the proxy sends its own.
      '/api': { target: agentURL, changeOrigin: true, headers: { origin: new URL(agentURL).origin } },
    },
  },
})
