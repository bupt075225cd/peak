import { nextTick, onBeforeUnmount, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[contenteditable="true"]',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

// 多个弹层叠放时共用同一把滚动锁，全部关闭后再恢复页面原有 overflow。
let scrollLockCount = 0
let previousBodyOverflow = ''

function lockBodyScroll() {
  if (scrollLockCount === 0) {
    previousBodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
  }
  scrollLockCount += 1
}

function unlockBodyScroll() {
  if (scrollLockCount === 0) return
  scrollLockCount -= 1
  if (scrollLockCount === 0) document.body.style.overflow = previousBodyOverflow
}

export interface ModalBehaviorOptions {
  /** 弹层是否打开；常驻挂载的弹层可传 true。 */
  open: MaybeRefOrGetter<boolean>
  /** 弹层面板容器，用于聚焦与焦点陷阱。 */
  panel: Ref<HTMLElement | null>
  /** 按 Esc 时触发，通常透传 close 事件。 */
  onClose: () => void
  /** 是否允许 Esc 关闭（例如必须同意的告知弹层）。 */
  closeOnEsc?: MaybeRefOrGetter<boolean>
}

/**
 * 账本 Dialog / Sheet 共用的弹层行为：
 * Esc 关闭、打开后焦点移入面板、Tab 焦点陷阱、关闭后恢复触发元素焦点、锁定背景滚动。
 */
export function useModalBehavior({ open, panel, onClose, closeOnEsc = true }: ModalBehaviorOptions) {
  let active = false
  let previouslyFocused: HTMLElement | null = null

  function focusableElements(): HTMLElement[] {
    const root = panel.value
    if (!root) return []
    return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter((element) => {
      if (element.getAttribute('aria-hidden') === 'true') return false
      if (element.closest('[hidden]')) return false
      return true
    })
  }

  function onKeydown(event: KeyboardEvent) {
    if (!active) return
    if (event.key === 'Escape') {
      if (!toValue(closeOnEsc)) return
      event.preventDefault()
      onClose()
      return
    }
    if (event.key !== 'Tab') return

    const root = panel.value
    if (!root) return
    const items = focusableElements()
    if (items.length === 0) {
      event.preventDefault()
      root.focus({ preventScroll: true })
      return
    }

    const first = items[0]
    const last = items[items.length - 1]
    const current = document.activeElement as HTMLElement | null
    const inside = !!current && root.contains(current)

    if (event.shiftKey) {
      if (!inside || current === first || current === root) {
        event.preventDefault()
        last.focus({ preventScroll: true })
      }
    } else if (!inside || current === last) {
      event.preventDefault()
      first.focus({ preventScroll: true })
    }
  }

  function activate() {
    if (active) return
    active = true
    previouslyFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null
    lockBodyScroll()
    document.addEventListener('keydown', onKeydown)
    void nextTick(() => {
      if (!active || !panel.value) return
      const target = panel.value
      if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1')
      target.focus({ preventScroll: true })
    })
  }

  function deactivate(restoreFocus = true) {
    if (!active) return
    active = false
    document.removeEventListener('keydown', onKeydown)
    unlockBodyScroll()
    const target = previouslyFocused
    previouslyFocused = null
    if (restoreFocus && target?.isConnected) {
      void nextTick(() => target.focus({ preventScroll: true }))
    }
  }

  watch(
    () => toValue(open),
    (value) => {
      if (value) activate()
      else deactivate()
    },
    { immediate: true, flush: 'post' },
  )

  onBeforeUnmount(() => deactivate(false))

  return { focusableElements }
}
