import { createRouter, createWebHistory } from 'vue-router'
import DataSources from './views/DataSources.vue'
import NewMigration from './views/NewMigration.vue'
import Tasks from './views/Tasks.vue'
import { runtimeBasePath } from './base'

const router = createRouter({
  history: createWebHistory(runtimeBasePath() || '/'),
  routes: [
    { path: '/', redirect: '/new' },
    { path: '/new', name: 'new', component: NewMigration },
    { path: '/tasks', name: 'tasks', component: Tasks },
    { path: '/datasources', name: 'datasources', component: DataSources },
  ],
})

export default router
