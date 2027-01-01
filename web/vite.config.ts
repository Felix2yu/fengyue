import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { VitePWA } from 'vite-plugin-pwa';
import { defineConfig } from 'vite';

// SvelteKit adapter-static 在 vite 构建收尾阶段才写出 index.html，
// VitePWA 生成 precache 清单时 .svelte-kit/output/client 里还没有它；
// 若不显式补进清单，SW 顶层的 createHandlerBoundToURL('index.html') 会抛
// non-precached-url，导致整个 SW 安装失败、离线完全不可用。
const BUILD_REVISION = Date.now().toString();

export default defineConfig({
  plugins: [
    tailwindcss(),
    // SvelteKit 3 起配置统一切入 sveltekit() 插件（svelte.config.js 已移除）
    sveltekit({
      preprocess: vitePreprocess(),
      compilerOptions: {
        // 全局强制 Svelte 5 runes 模式，锁定迁移成果，防止误写遗留语法而不报错
        runes: true,
      },
      // 纯 SPA：构建为静态产物，由 Go `//go:embed all:dist` 内嵌后同源托管。
      // dist 是 embed.go 的契约目录名，不要改。
      adapter: adapter({
        pages: 'dist',
        assets: 'dist',
        fallback: 'index.html',
        precompress: false,
        strict: false,
      }),
    }),
    ...VitePWA({
      // manifest 是 static/brand/site.webmanifest 静态文件（head 里显式挂 link），
      // 这里只生成 Service Worker 与注册脚本。
      manifest: false,
      registerType: 'autoUpdate',
      // sw.js 必须落进 kit 的 client 产物目录，才能被 adapter-static 一并复制进 dist/
      outDir: '.svelte-kit/output/client',
      workbox: {
        // kit 3 下 @vite-pwa/sveltekit 不再生成 sw（其 closeBundle 挂在已消失的 SSR 构建阶段），
        // 改由 vite-plugin-pwa 直连：globDirectory 直接指向 client 产物目录
        globDirectory: '.svelte-kit/output/client',
        globPatterns: ['**/*.{js,css,html,ico,png,svg,webmanifest,woff,woff2}'],
        // adapter-static 产出的根入口 HTML 不在 client 目录中，必须显式补入预缓存，
        // 否则离线导航（与 SW 初始化）都会失败。
        additionalManifestEntries: [{ url: '/index.html', revision: BUILD_REVISION }],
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
});
