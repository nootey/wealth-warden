import type { RouteRecordRaw } from "vue-router";
import SetupPage from "../../_vue/features/auth/SetupPage.vue";
import DashboardPage from "../../_vue/pages/DashboardPage.vue";
import Login from "../../_vue/features/auth/Login.vue";
import SignUp from "../../_vue/features/auth/SignUp.vue";
import ConfirmEmail from "../../_vue/features/auth/ConfirmEmail.vue";
import ForgotPassword from "../../_vue/features/auth/ForgotPassword.vue";
import TransactionsPage from "../../_vue/pages/TransactionsPage.vue";
import GoalsPage from "../../_vue/pages/GoalsPage.vue";
import SettingsPage from "../../_vue/pages/SettingsPage.vue";
import ResetPassword from "../../_vue/features/auth/ResetPassword.vue";
import NotFound from "../../_vue/components/base/NotFound.vue";
import GeneralSettings from "../../_vue/pages/Settings/GeneralSettings.vue";
import ProfileSettings from "../../_vue/pages/Settings/ProfileSettings.vue";
import AccountsSettings from "../../_vue/pages/Settings/AccountsSettings.vue";
import CategoriesSettings from "../../_vue/pages/Settings/CategoriesSettings.vue";
import RulesSettings from "../../_vue/pages/Settings/RulesSettings.vue";
import RolesSettings from "../../_vue/pages/Settings/RolesSettings.vue";
import DataSettings from "../../_vue/pages/Settings/DataSettings.vue";
import ReceiptScanningSettings from "../../_vue/pages/Settings/ReceiptScanningSettings.vue";
import SecuritySettings from "../../_vue/pages/Settings/SecuritySettings.vue";
import InvestmentsPage from "../../_vue/pages/InvestmentsPage.vue";
import AnalyticsPage from "../../_vue/pages/AnalyticsPage.vue";
import BackofficePage from "../../_vue/pages/BackofficePage.vue";

declare module "vue-router" {
  interface RouteMeta {
    requiresAuth?: boolean;
    guestOnly?: boolean;
    emailConfirmed?: boolean;
    permsAny?: string[]; // allow if the user has ANY of these
    permsAll?: string[]; // allow only if the user has ALL of these
  }
}

const routes: RouteRecordRaw[] = [
  {
    path: "/",
    name: "dashboard",
    meta: { title: "Dash", requiresAuth: true },
    component: DashboardPage,
  },
  {
    path: "/backoffice",
    name: "backoffice",
    meta: {
      title: "Backoffice",
      requiresAuth: true,
      permsAll: ["access_backoffice"],
    },
    component: BackofficePage,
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
    component: ConfirmEmail,
  },
  {
    path: "/setup",
    name: "setup",
    meta: {
      title: "Setup",
      requiresAuth: true,
      hideNavigation: true,
    },
    component: SetupPage,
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
    component: SignUp,
  },
  {
    path: "/forgot-password",
    name: "forgot.password",
    meta: { title: "Forgot password", guestOnly: true, hideNavigation: true },
    component: ForgotPassword,
  },
  {
    path: "/reset-password/:token",
    name: "reset.password",
    meta: { title: "Reset password", guestOnly: true, hideNavigation: true },
    component: ResetPassword,
  },
  {
    path: "/goals",
    name: "goals",
    meta: { title: "Goals", requiresAuth: true },
    component: GoalsPage,
  },
  {
    path: "/transactions",
    name: "transactions",
    meta: { title: "Transactions", requiresAuth: true },
    component: TransactionsPage,
  },
  {
    path: "/analytics",
    name: "analytics",
    meta: { title: "Analytics", requiresAuth: true },
    component: AnalyticsPage,
  },
  {
    path: "/investments",
    name: "investments",
    meta: { title: "Investments", requiresAuth: true },
    component: InvestmentsPage,
  },
  {
    path: "/settings",
    component: SettingsPage,
    meta: { title: "Settings", requiresAuth: true },
    children: [
      { path: "", redirect: { name: "settings.profile" } },
      {
        path: "general",
        name: "settings.general",
        component: GeneralSettings,
        meta: { title: "General", permsAny: ["root_access"] },
      },
      {
        path: "profile",
        name: "settings.profile",
        component: ProfileSettings,
        meta: { title: "Profile" },
      },
      {
        path: "accounts",
        name: "settings.accounts",
        component: AccountsSettings,
        meta: { title: "Accounts", permsAny: ["manage_data"] },
      },
      {
        path: "categories",
        name: "settings.categories",
        component: CategoriesSettings,
        meta: { title: "Categories", permsAny: ["manage_data"] },
      },
      {
        path: "rules",
        name: "settings.rules",
        component: RulesSettings,
        meta: { title: "Rules", permsAny: ["manage_data"] },
      },
      {
        path: "receipt-scanning",
        name: "settings.receipt_scanning",
        component: ReceiptScanningSettings,
        meta: { title: "Receipt scanning", permsAny: ["manage_data"] },
      },
      {
        path: "roles",
        name: "settings.roles",
        component: RolesSettings,
        meta: { title: "Roles", permsAny: ["manage_roles"] },
      },
      {
        path: "data",
        name: "settings.data",
        component: DataSettings,
        meta: { title: "Data" },
      },
      {
        path: "security",
        name: "settings.security",
        component: SecuritySettings,
        meta: { title: "Security" },
      },
    ],
  },
  {
    path: "/:pathMatch(.*)*",
    name: "NotFound",
    component: NotFound,
    meta: { title: "404" },
  },
];

export default routes;
