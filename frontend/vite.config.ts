import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const port = loadEnv(mode, '..', 'ROWCRAFT_API_PORT').ROWCRAFT_API_PORT || '8080'
  if (!/^\d{1,5}$/.test(port) || Number(port) < 1 || Number(port) > 65535) {
    throw new Error('Invalid proxy port')
  }
  return {
    server: {
      host: '127.0.0.1',
      proxy: { '/api': `http://127.0.0.1:${port}` },
    },
  }
})
