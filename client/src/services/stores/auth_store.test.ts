import { describe, it, expect, vi, beforeEach } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "../api/api_models.ts";

const get = vi.fn();
vi.mock("../api/api_client.ts", () => ({ default: { get } }));
vi.mock("../router/main.ts", () => ({ default: { push: vi.fn() } }));
vi.mock("./settings_store.ts", () => ({ useSettingsStore: vi.fn() }));
vi.mock("./theme_store.ts", () => ({ useThemeStore: vi.fn() }));
vi.mock("./ws_store.ts", () => ({ useWsStore: vi.fn() }));

const storage = new Map<string, string>();
vi.stubGlobal("localStorage", {
  getItem: (key: string) => storage.get(key) ?? null,
  setItem: (key: string, value: string) => storage.set(key, value),
});

const { useAuthStore } = await import("./auth_store.ts");

describe("auth store init", () => {
  beforeEach(() => {
    storage.clear();
    storage.set("authenticated", "true");
    setActivePinia(createPinia());
  });

  it.each([
    { name: "a 401 ends the login", status: 401, stored: "false" },
    { name: "a server error keeps the login", status: 500, stored: "true" },
    { name: "a network error keeps the login", status: 0, stored: "true" },
  ])("$name", async ({ status, stored }) => {
    get.mockRejectedValue(new ApiError("failed", status, null));
    const store = useAuthStore();

    await store.init();

    expect(store.isAuthenticated).toBe(false);
    expect(store.isInitialized).toBe(false);
    expect(storage.get("authenticated")).toBe(stored);
  });
});
