import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import tailwindcss from '@tailwindcss/vite';

// API_TARGET — адрес бэкенда для режима разработки. По умолчанию сервер
// api-server (Go) на :8080.
// /map — карта (стиль, PMTiles, шрифты), её тоже отдаёт сервер Geoxer.
const target = process.env.API_TARGET || 'http://localhost:8080';

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  server: {
    port: Number(process.env.PORT || 5173),
    proxy: {
      '/api': { target, changeOrigin: true },
      '/map': { target, changeOrigin: true }
    }
  },
  preview: {
    proxy: {
      '/api': { target, changeOrigin: true },
      '/map': { target, changeOrigin: true }
    }
  },
  build: {
    chunkSizeWarningLimit: 1200
  }
});
