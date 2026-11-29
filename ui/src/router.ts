// Client-side routes. The Go server answers every unknown path with index.html, so these survive a reload.
import { createRouter, createWebHistory } from 'vue-router'
import { session } from './lib/state'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: () => import('./pages/Login.vue'), meta: { public: true } },
    { path: '/', component: () => import('./pages/Overview.vue') },
    { path: '/topology', component: () => import('./pages/Topology.vue') },
    { path: '/inventory', component: () => import('./pages/Inventory.vue') },
    { path: '/events', component: () => import('./pages/Events.vue') },
    { path: '/collectors', component: () => import('./pages/Collectors.vue') },
    { path: '/privacy', component: () => import('./pages/Privacy.vue') },
    { path: '/preview', component: () => import('./pages/Preview.vue') },
    { path: '/logs', component: () => import('./pages/Logs.vue') },
    { path: '/connection', component: () => import('./pages/Connection.vue') },
    { path: '/maintenance', component: () => import('./pages/Maintenance.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

router.beforeEach((to) => {
  if (!to.meta.public && !session.authenticated) return { path: '/login', query: to.path === '/' ? {} : { redirect: to.fullPath } }
  if (to.path === '/login' && session.authenticated) return '/'
})
