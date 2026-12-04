// Vitest 全局准备（jsdom 环境加载后、测试执行前运行）。
//
// Node >= 24 自带全局 localStorage（未指定 --localstorage-file 时为 undefined），
// vitest 只把 window 上「global 里尚不存在」的属性拷贝到全局，因此 jsdom 的
// localStorage 会被 Node 的同名全局遮蔽，测试里读到 undefined。
// 这里直接取 jsdom 真实 window 的存储实现挂回全局，保证各 Node 版本下行为一致。
const jsdomWindow = (globalThis as typeof globalThis & { jsdom?: { window: Window } }).jsdom?.window

if (jsdomWindow) {
  for (const key of ['localStorage', 'sessionStorage'] as const) {
    Object.defineProperty(globalThis, key, {
      configurable: true,
      writable: true,
      value: jsdomWindow[key],
    })
  }
}
