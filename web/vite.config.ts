import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
      '/healthz': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
    },
  },
  build: {
    target: ['chrome123', 'safari17.5', 'firefox120'],
    rollupOptions: {
      output: {
        // Strict lazy chunk boundaries keeping core shell well below 180 KiB gzip.
        manualChunks: (id) => {
          if (
            id.includes('vite/preload-helper') ||
            id.includes('node_modules/react/') ||
            id.includes('node_modules/react-dom/') ||
            id.includes('node_modules/scheduler/') ||
            id.includes('node_modules/use-sync-external-store')
          ) {
            return 'vendor-react';
          }
          if (
            id.includes('node_modules/@floating-ui/') ||
            id.includes('node_modules/@base-ui/utils/') ||
            id.includes('node_modules/@base-ui/react/floating-ui-react/') ||
            id.includes('node_modules/@base-ui/react/internals/') ||
            id.includes('node_modules/@base-ui/react/utils/') ||
            id.includes('node_modules/@base-ui/react/menu/') ||
            id.includes('node_modules/@base-ui/react/tooltip/') ||
            id.includes('node_modules/@base-ui/react/switch/')
          ) {
            return 'vendor-base-ui';
          }
          if (
            id.includes('node_modules/@tiptap') ||
            id.includes('node_modules/prosemirror') ||
            id.includes('node_modules/marked') ||
            id.includes('node_modules/dompurify')
          ) {
            return 'chunk-tiptap';
          }
          if (
            id.includes('node_modules/@codemirror') ||
            id.includes('node_modules/codemirror') ||
            id.includes('node_modules/@lezer')
          ) {
            return 'chunk-codemirror';
          }
          if (
            id.includes('node_modules/mermaid') ||
            id.includes('node_modules/@mermaid-js/') ||
            id.includes('node_modules/katex') ||
            id.includes('node_modules/d3') ||
            id.includes('node_modules/dagre') ||
            id.includes('node_modules/cytoscape') ||
            id.includes('node_modules/chevrotain') ||
            id.includes('node_modules/khroma') ||
            id.includes('node_modules/langium') ||
            id.includes('node_modules/cose-bilkent') ||
            id.includes('node_modules/layout-base') ||
            id.includes('node_modules/lodash-es') ||
            id.includes('node_modules/stylis') ||
            id.includes('node_modules/elkjs') ||
            id.includes('node_modules/dayjs')
          ) {
            return 'chunk-heavy-mermaid';
          }
          return undefined;
        },
      },
    },
  },
});
