import { createRouter, createWebHistory } from 'vue-router'
import { TOKEN_KEY } from '../composables/useAuth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      redirect: '/home',
    },
    {
      path: '/home',
      name: 'home',
      component: () => import('../views/Home.vue'),
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('../views/Login.vue'),
    },
    {
      path: '/register',
      name: 'register',
      component: () => import('../views/Register.vue'),
    },
    {
      path: '/forgot-password',
      name: 'forgot-password',
      component: () => import('../views/ForgotPassword.vue'),
    },
    {
      path: '/entry',
      name: 'entry',
      component: () => import('../views/MistakeEntry.vue'),
    },
    {
      path: '/list',
      name: 'list',
      component: () => import('../views/MistakeList.vue'),
    },
    {
      path: '/poetry',
      name: 'poetry-dashboard',
      component: () => import('../views/PoetryDashboard.vue'),
    },
    {
      path: '/poetry/list',
      name: 'poetry-list',
      component: () => import('../views/PoetryList.vue'),
    },
    {
      path: '/poetry/detail/:id',
      name: 'poetry-detail',
      component: () => import('../views/PoetryDetail.vue'),
    },
    // 家庭资产账本：全部为私有数据，未登录统一引导登录。
    {
      path: '/ledger',
      name: 'ledger-dashboard',
      component: () => import('../views/LedgerDashboard.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/ledger/returns',
      name: 'ledger-returns',
      component: () => import('../views/LedgerReturns.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/ledger/items',
      name: 'ledger-items',
      component: () => import('../views/LedgerItems.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/ledger/cashflow',
      name: 'ledger-cashflow',
      component: () => import('../views/LedgerCashflow.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/ledger/cashflow/setup',
      name: 'ledger-cashflow-setup',
      component: () => import('../views/LedgerCashflowSetup.vue'),
      // 设置页与追踪页共用同一个导航高亮（nav 覆盖 active）。
      meta: { requiresAuth: true, nav: 'ledger-cashflow' },
    },
    {
      // 旧链接兼容：年度收支已重构为年度现金流。
      path: '/ledger/income',
      redirect: '/ledger/cashflow',
    },
    {
      path: '/ledger/composition',
      redirect: '/ledger/items',
    },
    {
      path: '/ledger/update',
      name: 'ledger-update',
      component: () => import('../views/LedgerUpdate.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/ledger/money-config',
      name: 'ledger-money-config',
      component: () => import('../views/LedgerMoneyConfig.vue'),
      // 从总览四笔钱配置进入，导航仍高亮总览。
      meta: { requiresAuth: true, nav: 'ledger-dashboard' },
    },
  ],
})

// 仅拦 requiresAuth 路由，不改动错题本/古诗文现有导航行为。
router.beforeEach((to) => {
  if (to.meta.requiresAuth && !localStorage.getItem(TOKEN_KEY)) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
