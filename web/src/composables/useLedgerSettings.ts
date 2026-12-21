import type { InjectionKey } from 'vue'

/** 由 App 提供：打开右上角用户菜单中的账本「设置」弹窗。 */
export const LEDGER_SETTINGS_KEY: InjectionKey<() => void> = Symbol('open-ledger-settings')
