import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { VitePWA } from 'vite-plugin-pwa';

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      // manifest 是 public/brand/site.webmanifest 静态文件（head 里显式挂 link），
      // 这里只生成 Service Worker 与注册脚本。
      manifest: false,
      registerType: 'autoUpdate',
      workbox: {
        globPatterns: ['**/*.{js,css,html,ico,png,svg,webmanifest,woff,woff2}'],
        navigateFallback: '/index.html',
        navigateFallbackDenylist: [/^\/api\//, /^\/healthz$/],
        cleanupOutdatedCaches: true,
        clientsClaim: true,
        skipWaiting: true,
        runtimeCaching: [
          {
            // 管理端 GET 数据：离线回退到上次缓存的响应（5 秒拿不到网络就退回）
            urlPattern: ({ url, request }) =>
              url.pathname.startsWith('/api/') &&
              request.method === 'GET' &&
              url.pathname !== '/api/events' &&
              url.pathname !== '/api/proxy' &&
              !url.pathname.startsWith('/api/resources/') &&
              !url.pathname.endsWith('/cover'),
            handler: 'NetworkFirst',
            options: {
              cacheName: 'fengyue-api',
              networkTimeoutSeconds: 5,
              expiration: { maxEntries: 200, maxAgeSeconds: 60 * 60 * 24 * 7 },
              cacheableResponse: { statuses: [200] },
            },
          },
          {
            // 封面与图片资源按 hash / URL 缓存，断网还能看到看过的图
            urlPattern: ({ url, request }) =>
              request.method === 'GET' &&
              (url.pathname.startsWith('/api/resources/') ||
                url.pathname === '/api/proxy' ||
                url.pathname.endsWith('/cover')),
            handler: 'CacheFirst',
            options: {
              cacheName: 'fengyue-media',
              expiration: { maxEntries: 200, maxAgeSeconds: 60 * 60 * 24 * 30 },
              cacheableResponse: { statuses: [200] },
            },
          },
        ],
      },
      devOptions: { enabled: false },
    }),
  ],
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8787',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
});
