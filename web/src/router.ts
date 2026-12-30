import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import CampaignPage from './pages/CampaignPage.vue'
import HomePage from './pages/HomePage.vue'
import MessagePage from './pages/MessagePage.vue'

const routes: RouteRecordRaw[] = [
  { path: '/', component: HomePage },
  { path: '/campaigns/:id', component: CampaignPage, props: true },
  {
    path: '/:rest(.*)',
    component: MessagePage,
    props: { text: { title: 'This page does not exist', detail: 'Choose a campaign, or start a new one.' } },
  },
]

// Sample data for looking at each screen. The condition is a constant in a
// production build, so the page and its fixtures are not part of it.
if (import.meta.env.DEV) {
  routes.unshift({ path: '/dev/:state?', component: () => import('./dev/DevPage.vue'), props: true, meta: { ownShell: true } })
}

export const router = createRouter({ history: createWebHistory(), routes })
