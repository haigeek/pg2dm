// 后端在返回 index.html 时注入部署前缀；Vite 开发环境回退到构建 base。
function normalizeBase(value: string | undefined): string {
  if (!value || value === '/' || value === '.' || value === './') {
    return ''
  }
  const withoutTrailingSlash = value.replace(/\/+$/, '')
  if (withoutTrailingSlash === '' || withoutTrailingSlash === '.') {
    return ''
  }
  const withoutRelativePrefix = withoutTrailingSlash.replace(/^\.\//, '')
  return withoutRelativePrefix.startsWith('/')
    ? withoutRelativePrefix
    : `/${withoutRelativePrefix}`
}

export function runtimeBasePath(): string {
  if (typeof window !== 'undefined') {
    const injected = window.__PG2DM_CONFIG__?.basePath
    if (typeof injected === 'string') {
      return normalizeBase(injected)
    }
  }
  return normalizeBase(import.meta.env.BASE_URL)
}

export function withRuntimeBase(path: string): string {
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  return `${runtimeBasePath()}${normalizedPath}`
}
