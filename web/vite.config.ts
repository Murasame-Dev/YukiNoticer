import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import fs from 'node:fs'
import path from 'node:path'

function preserveGitkeep() {
  return {
    name: 'preserve-dist-gitkeep',
    closeBundle() {
      const distDir = path.resolve(__dirname, 'dist')
      fs.mkdirSync(distDir, { recursive: true })
      const keep = path.join(distDir, '.gitkeep')
      if (!fs.existsSync(keep)) {
        fs.writeFileSync(keep, '')
      }
    },
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiTarget = env.VITE_API_TARGET?.trim() || 'http://127.0.0.1:8080'

  return {
    plugins: [react(), tailwindcss(), preserveGitkeep()],
    resolve: {
      alias: {
        '@': path.resolve(__dirname, './src'),
      },
    },
    server: {
      port: 5173,
      proxy: {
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
