import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

/**
 * 图表全屏展示状态：隐藏页面滚动，支持 Esc 退出。
 * 页面内多个图表可各自持有状态，同一时间仅当前进入全屏的图表可响应 Esc。
 */
export function useChartFullscreen() {
  const fullscreen = ref(false)
  let previousOverflow = ''
  let locked = false

  watch(
    fullscreen,
    (active) => {
      if (typeof document === 'undefined') return
      if (active && !locked) {
        previousOverflow = document.body.style.overflow
        document.body.style.overflow = 'hidden'
        locked = true
      } else if (!active && locked) {
        document.body.style.overflow = previousOverflow
        locked = false
      }
    },
    { flush: 'sync' },
  )

  function toggleFullscreen() {
    fullscreen.value = !fullscreen.value
  }

  function closeFullscreen() {
    fullscreen.value = false
  }

  function onKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape' && fullscreen.value) closeFullscreen()
  }

  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown)
    if (locked && typeof document !== 'undefined') {
      document.body.style.overflow = previousOverflow
      locked = false
    }
  })

  return { fullscreen, toggleFullscreen, closeFullscreen }
}
