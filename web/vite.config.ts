/// <reference types="vitest/config" />
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';

// Vite leert den Zielordner vor dem Bauen. Damit das eingebettete Go-Paket auch
// ohne Build kompiliert, legen wir .gitkeep nach jedem Bau wieder an.
function gitkeep(): Plugin {
  return {
    name: 'gitkeep',
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: '.gitkeep', source: '' });
    },
  };
}

export default defineConfig({
  plugins: [react(), gitkeep()],
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
  },
  server: {
    // Im Entwicklungsmodus geht die API an den lokalen Go-Server.
    proxy: { '/api': 'http://localhost:8080', '/health': 'http://localhost:8080' },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['src/test/setup.ts'],
    css: false,
  },
});
