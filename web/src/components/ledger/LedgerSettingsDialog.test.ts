import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import LedgerSettingsDialog from './LedgerSettingsDialog.vue'
import ReauthDialog from './ReauthDialog.vue'

const { exportLedger, importLedger, getDeletion, requestDeletion, cancelDeletion, purgeNow, downloadBlob, getMe, passwordLogin } =
  vi.hoisted(() => ({
    exportLedger: vi.fn(),
    importLedger: vi.fn(),
    getDeletion: vi.fn(),
    requestDeletion: vi.fn(),
    cancelDeletion: vi.fn(),
    purgeNow: vi.fn(),
    downloadBlob: vi.fn(),
    getMe: vi.fn(),
    passwordLogin: vi.fn(),
  }))

vi.mock('../../api/ledger', async () => {
  const actual = await vi.importActual<typeof import('../../api/ledger')>('../../api/ledger')
  return {
    ...actual,
    exportLedger,
    importLedger,
    getDeletion,
    requestDeletion,
    cancelDeletion,
    purgeNow,
  }
})

vi.mock('../../utils/watermark', () => ({
  downloadBlob,
}))

vi.mock('../../api', () => ({ getMe, passwordLogin }))

function mountDialog() {
  return mount(LedgerSettingsDialog, { props: { open: true } })
}

function pickImportFile(wrapper: ReturnType<typeof mountDialog>, file: File) {
  const input = wrapper.find('[data-test="import-file-input"]')
  Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
  return input.trigger('change')
}

beforeEach(() => {
  Object.values({ exportLedger, importLedger, getDeletion, requestDeletion, cancelDeletion, purgeNow, downloadBlob, getMe, passwordLogin }).forEach(
    (fn) => fn.mockReset(),
  )
  getDeletion.mockResolvedValue({ status: 'none', requested_at: null, execute_after: null, days_left: 0 })
  exportLedger.mockResolvedValue({ blob: new Blob(['{}']), filename: '账本.json' })
  importLedger.mockResolvedValue({
    mode: 'replace',
    items: 2,
    members: 1,
    snapshots: 1,
    valuations: 0,
    cash_flows: 0,
    cashflow_items: 1,
    cashflow_entries: 0,
    portfolio_assets: 3,
    trades: 2,
    cash_accounts: 1,
    cash_adjustments: 1,
  })
  requestDeletion.mockResolvedValue({
    status: 'pending',
    requested_at: '2026-10-23T00:00:00Z',
    execute_after: '2026-10-30T00:00:00Z',
    days_left: 7,
  })
  cancelDeletion.mockResolvedValue({ status: 'cancelled', requested_at: null, execute_after: null, days_left: 0 })
  purgeNow.mockResolvedValue(undefined)
  getMe.mockResolvedValue({ id: 1, account: '13800001234', phone: '13800001234', email: null, name: '小明', email_verified: false })
})

describe('LedgerSettingsDialog.vue 设置', () => {
  it('打开时展示隐私面板与导入/导出/注销入口，并可关闭', async () => {
    const wrapper = mountDialog()
    await flushPromises()
    expect(wrapper.find('[data-test="privacy-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="import-data"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="export-data"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="open-deletion"]').exists()).toBe(true)

    await wrapper.find('[data-test="settings-close"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('未打开时不渲染内容', async () => {
    const wrapper = mount(LedgerSettingsDialog, { props: { open: false } })
    expect(wrapper.find('[data-test="privacy-panel"]').exists()).toBe(false)
    expect(getDeletion).not.toHaveBeenCalled()
  })

  it('导出需先设置口令，确认后带口令导出；遇到 428 时弹出重认证并自动重试', async () => {
    exportLedger.mockRejectedValueOnce({ response: { status: 428 } })
    const wrapper = mountDialog()
    await flushPromises()

    await wrapper.find('[data-test="export-data"]').trigger('click')
    await flushPromises()
    expect(exportLedger).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="passphrase-dialog"]').exists()).toBe(true)

    const inputs = wrapper.findAll('input[type="password"]')
    await inputs[0].setValue('export-pass-123')
    await inputs[1].setValue('export-pass-123')
    await wrapper.find('[data-test="passphrase-confirm"]').trigger('click')
    await flushPromises()
    expect(exportLedger).toHaveBeenCalledTimes(1)
    expect(exportLedger).toHaveBeenCalledWith('export-pass-123')
    expect(wrapper.text()).toContain('重新验证身份')

    await wrapper.findComponent(ReauthDialog).vm.$emit('success')
    await flushPromises()

    expect(exportLedger).toHaveBeenCalledTimes(2)
    expect(downloadBlob).toHaveBeenCalledWith(expect.any(Blob), '账本.json')
  })

  it('导出口令过短或两次不一致时禁止提交', async () => {
    const wrapper = mountDialog()
    await flushPromises()

    await wrapper.find('[data-test="export-data"]').trigger('click')
    await flushPromises()
    const inputs = wrapper.findAll('input[type="password"]')
    await inputs[0].setValue('short')
    await inputs[1].setValue('short')
    expect(wrapper.find('[data-test="passphrase-confirm"]').attributes('disabled')).toBeDefined()

    await inputs[0].setValue('export-pass-123')
    await inputs[1].setValue('other-pass-999')
    expect(wrapper.find('[data-test="passphrase-confirm"]').attributes('disabled')).toBeDefined()

    await inputs[1].setValue('export-pass-123')
    expect(wrapper.find('[data-test="passphrase-confirm"]').attributes('disabled')).toBeUndefined()
  })

  it('导出失败时展示错误信息', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    exportLedger.mockRejectedValueOnce({ response: { data: { message: '导出服务暂不可用' } } })
    const wrapper = mountDialog()
    await flushPromises()

    await wrapper.find('[data-test="export-data"]').trigger('click')
    await flushPromises()
    const inputs = wrapper.findAll('input[type="password"]')
    await inputs[0].setValue('export-pass-123')
    await inputs[1].setValue('export-pass-123')
    await wrapper.find('[data-test="passphrase-confirm"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="settings-error"]').text()).toContain('导出服务暂不可用')
    errorSpy.mockRestore()
  })

  it('导入恢复需二次确认，成功后通知外层刷新并展示提示', async () => {
    const wrapper = mountDialog()
    await flushPromises()
    const raw = '{"exported_at":"2026-03-15T00:00:00Z","items":[]}'
    const file = { name: '家庭资产账本-导出-20260315.json', text: async () => raw } as unknown as File
    await pickImportFile(wrapper, file)
    await flushPromises()

    expect(wrapper.text()).toContain('导入并恢复账本？')
    expect(wrapper.text()).toContain('覆盖当前账本')
    expect(wrapper.text()).toContain('投资组合资产')
    expect(wrapper.text()).toContain('全部历史快照')

    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(importLedger).toHaveBeenCalledWith(raw, '', 'replace')
    expect(wrapper.emitted('imported')).toHaveLength(1)
    expect(wrapper.find('[data-test="import-notice"]').text()).toContain('已恢复 2 条资产记录')
    expect(wrapper.find('[data-test="import-notice"]').text()).toContain('3 只投资资产')
    expect(wrapper.find('[data-test="import-notice"]').text()).toContain('2 笔交易')
    expect(wrapper.text()).not.toContain('导入并恢复账本？')
  })

  it('导入加密信封文件时先要求口令，确认后带口令导入', async () => {
    const wrapper = mountDialog()
    await flushPromises()
    const encrypted =
      '{"format":"peak-ledger-export-encrypted","v":1,"kdf":"argon2id","salt":"AA==","time":3,"memory_kib":65536,"threads":2,"ciphertext":"AAAAAAAAAAAAAAAA"}'
    const file = { name: '家庭资产账本-导出-20260315.json', text: async () => encrypted } as unknown as File
    await pickImportFile(wrapper, file)
    await flushPromises()

    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()
    expect(importLedger).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('输入导出口令')

    await wrapper.find('[data-test="import-passphrase-input"]').setValue('export-pass-123')
    await wrapper.find('[data-test="passphrase-confirm"]').trigger('click')
    await flushPromises()

    expect(importLedger).toHaveBeenCalledWith(encrypted, 'export-pass-123', 'replace')
    expect(wrapper.emitted('imported')).toHaveLength(1)
  })

  it('导入遇到 428 时弹出重认证，验证成功后自动重试并通知刷新', async () => {
    importLedger.mockRejectedValueOnce({ response: { status: 428 } })
    const wrapper = mountDialog()
    await flushPromises()
    const file = { name: '备份.json', text: async () => '{"exported_at":"2026-03-15T00:00:00Z"}' } as unknown as File
    await pickImportFile(wrapper, file)
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('重新验证身份')
    await wrapper.findComponent(ReauthDialog).vm.$emit('success')
    await flushPromises()

    expect(importLedger).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('imported')).toHaveLength(1)
    expect(wrapper.find('[data-test="import-notice"]').exists()).toBe(true)
  })

  it('导入失败展示服务端错误信息', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    importLedger.mockRejectedValueOnce({
      response: { status: 400, data: { message: '导入文件不是有效的账本导出 JSON' } },
    })
    const wrapper = mountDialog()
    await flushPromises()
    const file = { name: '损坏.json', text: async () => '{}' } as unknown as File
    await pickImportFile(wrapper, file)
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="settings-error"]').text()).toContain('导入文件不是有效的账本导出 JSON')
    errorSpy.mockRestore()
  })

  it('读取导入文件失败时展示错误', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountDialog()
    await flushPromises()
    const file = { name: '坏文件.json', text: async () => Promise.reject(new Error('read failed')) } as unknown as File
    await pickImportFile(wrapper, file)
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="settings-error"]').text()).toContain('读取导入文件失败')
    errorSpy.mockRestore()
  })

  it('申请注销后展示冷静期提示', async () => {
    const wrapper = mountDialog()
    await flushPromises()
    await wrapper.find('[data-test="open-deletion"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="request-deletion"]').trigger('click')
    await flushPromises()

    expect(requestDeletion).toHaveBeenCalled()
    expect(wrapper.find('[data-test="deletion-hint"]').text()).toContain('7 天')
  })

  it('可强制立即注销，成功后关闭设置并通知外层刷新', async () => {
    const wrapper = mountDialog()
    await flushPromises()
    await wrapper.find('[data-test="open-deletion"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('7 天冷静期')
    expect(wrapper.find('[data-test="purge-deletion"]').exists()).toBe(true)

    await wrapper.find('[data-test="purge-deletion"]').trigger('click')
    await flushPromises()

    expect(purgeNow).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(wrapper.emitted('purged')).toHaveLength(1)
  })

  it('强制立即注销遇到 428 时弹出重认证，验证成功后自动重试', async () => {
    purgeNow.mockRejectedValueOnce({ response: { status: 428 } })
    const wrapper = mountDialog()
    await flushPromises()
    await wrapper.find('[data-test="open-deletion"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="purge-deletion"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('重新验证身份')
    await wrapper.findComponent(ReauthDialog).vm.$emit('success')
    await flushPromises()

    expect(purgeNow).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('purged')).toHaveLength(1)
  })

  it('强制立即注销失败时在弹窗中展示错误信息', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    purgeNow.mockRejectedValueOnce({ response: { data: { message: '注销服务暂不可用' } } })
    const wrapper = mountDialog()
    await flushPromises()
    await wrapper.find('[data-test="open-deletion"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="purge-deletion"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('注销服务暂不可用')
    expect(wrapper.emitted('purged')).toBeUndefined()
    errorSpy.mockRestore()
  })

  it('冷静期提示条可直接撤销注销', async () => {
    getDeletion.mockResolvedValue({
      status: 'pending',
      requested_at: '2026-10-23T00:00:00Z',
      execute_after: '2026-10-30T00:00:00Z',
      days_left: 7,
    })
    const wrapper = mountDialog()
    await flushPromises()

    const cancel = wrapper.find('[data-test="cancel-deletion"]')
    expect(cancel.exists()).toBe(true)
    await cancel.trigger('click')
    await flushPromises()

    expect(cancelDeletion).toHaveBeenCalled()
    expect(wrapper.find('[data-test="deletion-hint"]').exists()).toBe(false)
  })
})
