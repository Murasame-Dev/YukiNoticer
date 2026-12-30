import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import path from 'node:path'

export default defineConfig(({ command, mode, isPreview }) => {
  const demo = command === 'serve' && !isPreview && mode === 'demo'
  const env = loadEnv(mode, process.cwd(), '')
  const apiTarget = env.VITE_API_TARGET?.trim() || 'http://127.0.0.1:8080'

  return {
    define: { __YUKI_DEMO__: JSON.stringify(demo) },
    plugins: [react(), tailwindcss()],
    resolve: {
      alias: {
        '@': path.resolve(__dirname, './src'),
      },
    },
    server: {
      port: 5173,
      // Never forward even an unhandled demo action to a running Go instance.
      proxy: demo ? undefined : {
        '/api': {
          target: apiTarget,
          changeOrigin: true,
        },
        '/webhook': {
          target: apiTarget,
          changeOrigin: true,
        },
        '/onebot': {
          target: apiTarget,
          changeOrigin: true,
          ws: true,
        },
        '/healthz': {
          target: apiTarget,
          changeOrigin: true,
        },
      },
    },
    build: {
      outDir: 'dist',
      emptyOutDir: true,
      rollupOptions: {
        output: {
          manualChunks: {
            react: ['react', 'react-dom/client', 'react-router-dom'],
          },
        },
      },
    },
  }
})
