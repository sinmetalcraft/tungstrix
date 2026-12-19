import { defineConfig, type ProxyOptions } from 'vite';
import react from '@vitejs/plugin-react';

// During `npm run dev`, vite runs on :5173 and proxies the gateway-bound paths
// to the local Go web server (defaulting to :8080) so the dev experience
// matches prod. Override with VITE_PROXY_TARGET in .env.local if needed.
const proxyTarget = 'http://localhost:8080';
const proxied: ProxyOptions = {
  target: proxyTarget,
  changeOrigin: true,
  // SSE responses must stream; disable buffering by asking for identity encoding.
  configure: (proxy) => {
    proxy.on('proxyReq', (proxyReq) => proxyReq.setHeader('accept-encoding', 'identity'));
  },
};

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/config': proxied,
      '/me': proxied,
      '/run': proxied,
      '/run_sse': proxied,
      '/list-apps': proxied,
      '/apps': proxied,
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
});
