import type { RouteRecordRaw } from "vue-router";
import Login from "../../_vue/features/auth/Login.vue";
import type { FeatureKey } from "../../models/feature_flag_models.ts";

declare module "vue-router" {
  interface RouteMeta {
    requiresAuth?: boolean;
    guestOnly?: boolean;
    emailConfirmed?: boolean;
    permsAny?: string[]; // allow if the user has ANY of these
    permsAll?: string[]; // allow only if the user has ALL of these
    feature?: FeatureKey; // allow only if the flag is on for the user
  }
}

const routes: RouteRecordRaw[] = [
  {
    path: "/",
    name: "dashboard",
    meta: { title: "Dash", requiresAuth: true },
    component: () => import("../../_vue/pages/DashboardPage.vue"),
  },
  {
    path: "/backoffice",
    name: "backoffice",
    meta: {
      title: "Backoffice",
      requiresAuth: true,
      permsAll: ["access_backoffice"],
    },
    component: () => import("../../_vue/pages/BackofficePage.vue"),
  },
  {
    path: "/confirm-email",
    name: "confirm.email",
    meta: {
      title: "Confirm email",
      requiresAuth: true,
      emailConfirmed: false,
      hideNavigation: true,
    },
    component: () => import("../../_vue/features/auth/ConfirmEmail.vue"),
  },
  {
    path: "/setup",
    name: "setup",
    meta: {
      title: "Setup",
      requiresAuth: true,
      hideNavigation: true,
    },
    component: () => import("../../_vue/features/auth/SetupPage.vue"),
  },
  {
    path: "/login",
    name: "login",
    meta: { title: "Login", guestOnly: true, hideNavigation: true },
    component: Login,
  },
  {
    path: "/signup",
    name: "sign.up",
    meta: { title: "Sign up", guestOnly: true, hideNavigation: true },
    component: () => import("../../_vue/features/auth/SignUp.vue"),
  },
  {
    path: "/forgot-password",
    name: "forgot.password",
    meta: { title: "Forgot password", guestOnly: true, hideNavigation: true },
    component: () => import("../../_vue/features/auth/ForgotPassword.vue"),
  },
  {
    path: "/reset-password/:token",
    name: "reset.password",
    meta: { title: "Reset password", guestOnly: true, hideNavigation: true },
    component: () => import("../../_vue/features/auth/ResetPassword.vue"),
  },
  {
    path: "/goals",
    name: "goals",
    meta: { title: "Goals", requiresAuth: true },
    component: () => import("../../_vue/pages/GoalsPage.vue"),
  },
  {
    path: "/transactions",
    name: "transactions",
    meta: { title: "Transactions", requiresAuth: true },
    component: () => import("../../_vue/pages/TransactionsPage.vue"),
  },
  {
    path: "/analytics",
    name: "analytics",
    meta: { title: "Analytics", requiresAuth: true },
    component: () => import("../../_vue/pages/AnalyticsPage.vue"),
  },
  {
    path: "/investments",
    name: "investments",
    meta: { title: "Investments", requiresAuth: true },
    component: () => import("../../_vue/pages/InvestmentsPage.vue"),
  },
  {
    path: "/settings",
    component: () => import("../../_vue/pages/SettingsPage.vue"),
    meta: { title: "Settings", requiresAuth: true },
    children: [
      { path: "", redirect: { name: "settings.profile" } },
      {
        path: "general",
        name: "settings.general",
        component: () =>
          import("../../_vue/pages/Settings/GeneralSettings.vue"),
        meta: { title: "General", permsAny: ["root_access"] },
      },
      {
        path: "profile",
        name: "settings.profile",
        component: () =>
          import("../../_vue/pages/Settings/ProfileSettings.vue"),
        meta: { title: "Profile" },
      },
      {
        path: "accounts",
        name: "settings.accounts",
        component: () =>
          import("../../_vue/pages/Settings/AccountsSettings.vue"),
        meta: { title: "Accounts", permsAny: ["manage_data"] },
      },
      {
        path: "categories",
        name: "settings.categories",
        component: () =>
          import("../../_vue/pages/Settings/CategoriesSettings.vue"),
        meta: { title: "Categories", permsAny: ["manage_data"] },
      },
      {
        path: "rules",
        name: "settings.rules",
        component: () => import("../../_vue/pages/Settings/RulesSettings.vue"),
        meta: { title: "Rules", permsAny: ["manage_data"] },
      },
      {
        path: "receipt-scanning",
        name: "settings.receipt_scanning",
        component: () =>
          import("../../_vue/pages/Settings/ReceiptScanningSettings.vue"),
        meta: {
          title: "Receipt scanning",
          permsAny: ["manage_data"],
          feature: "receipt_scanning",
        },
      },
      {
        path: "vehicle-valuations",
        name: "settings.vehicle_valuations",
        component: () =>
          import("../../_vue/pages/Settings/VehicleValuationSettings.vue"),
        meta: {
          title: "Vehicle valuations",
          permsAny: ["manage_data"],
          feature: "vehicle_valuations",
        },
      },
      {
        path: "roles",
        name: "settings.roles",
        component: () => import("../../_vue/pages/Settings/RolesSettings.vue"),
        meta: { title: "Roles", permsAny: ["manage_roles"] },
      },
      {
        path: "data",
        name: "settings.data",
        component: () => import("../../_vue/pages/Settings/DataSettings.vue"),
        meta: { title: "Data" },
      },
      {
        path: "security",
        name: "settings.security",
        component: () =>
          import("../../_vue/pages/Settings/SecuritySettings.vue"),
        meta: { title: "Security" },
      },
    ],
  },
  {
    path: "/:pathMatch(.*)*",
    name: "NotFound",
    component: () => import("../../_vue/components/base/NotFound.vue"),
    meta: { title: "404" },
  },
];

export default routes;
