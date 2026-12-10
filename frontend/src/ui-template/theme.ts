import type { GlobalThemeOverrides } from 'naive-ui'

/**
 * Naive UI 全局主题覆盖。
 * 只覆盖品牌色、基础圆角和字号，其余保持 Naive 默认值，降低升级成本。
 */
export const uiThemeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: '#1668dc',
    primaryColorHover: '#2f7de1',
    primaryColorPressed: '#0f58c2',
    borderRadius: '4px',
    fontSize: '14px',
  },
  Card: {
    borderRadius: '6px',
  },
}

export default uiThemeOverrides
