import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

// 本地调测可选 HTTPS：由 scripts/run-web.sh 在 WEB_HTTPS=true 时生成/提供自签证书。
const env = (globalThis as unknown as { process: { env: Record<string, string | undefined> } }).process.env
const httpsEnabled = env.WEB_HTTPS === '1' || env.WEB_HTTPS === 'true'

export default defineConfig({
  plugins: [vue()],
  server: {
    host: '0.0.0.0',
    allowedHosts: true,
    port: 5173,
    // 仅开发服务器启用 TLS；Vite 支持 cert/key 直接传文件路径。
    https: httpsEnabled
      ? {
          cert: env.WEB_HTTPS_CERT || 'certs/localhost.pem',
          key: env.WEB_HTTPS_KEY || 'certs/localhost-key.pem',
        }
      : undefined,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['test/setup.ts'],
    globals: true,
    // vitest 默认按 CPU 核数拉起 worker，在核数多或容器有线程/进程配额时
    // 容易因并发过高报 "Worker exited unexpectedly"，这里固定一个较小的上界。
    maxWorkers: 4,
    minWorkers: 1,
    include: ['src/**/*.{test,spec}.{ts,tsx}'],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'json', 'json-summary', 'html'],
      reportsDirectory: './coverage',
      include: ['src/**/*.{ts,vue}'],
      exclude: [
        'src/main.ts',
        'src/vite-env.d.ts',
        'src/**/*.d.ts',
        'src/**/*.{test,spec}.{ts,tsx}',
      ],
    },
  },
})
