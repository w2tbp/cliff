import { createRouter, createWebHistory } from "vue-router";
import { useAuthStore } from "../stores/auth";
import AuthView from "../modules/auth/AuthView.vue";
import InspirationView from "../modules/inspiration/InspirationView.vue";
import LibraryView from "../modules/library/LibraryView.vue";
import SettingsView from "../modules/settings/SettingsView.vue";
import TrinovelView from "../modules/trinovel/TrinovelView.vue";
import WorkspaceView from "../modules/workspace/WorkspaceView.vue";

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: "/login",
      name: "login",
      component: AuthView,
      meta: { public: true },
    },
    { path: "/", name: "library", component: LibraryView },
    {
      path: "/inspirations",
      name: "inspirations",
      component: InspirationView,
    },
    {
      path: "/trinovel",
      name: "trinovel",
      component: TrinovelView,
    },
    {
      path: "/settings",
      name: "settings",
      component: SettingsView,
    },
    {
      path: "/books/:bookId",
      name: "workspace",
      component: WorkspaceView,
      props: true,
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});

router.beforeEach(async (target) => {
  const auth = useAuthStore();
  if (!auth.ready) await auth.initialize();
  const isPublic = target.meta.public === true;
  if (!auth.authenticated && !isPublic) return { name: "login" };
  if (auth.authenticated && isPublic) return { name: "library" };
  return true;
});

router.afterEach((_to, _from, failure) => {
  if (!failure) window.scrollTo(0, 0);
});
