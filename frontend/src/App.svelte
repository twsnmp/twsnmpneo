<script lang="ts">
  import { onMount } from "svelte";
  import MapView from "./lib/views/MapView.svelte";
  import LocationView from "./lib/views/LocationView.svelte";
  import ListView from "./lib/views/ListView.svelte";
  import LogView from "./lib/views/LogView.svelte";
  import OTelView from "./lib/views/OTelView.svelte";
  import MQTTView from "./lib/views/MQTTView.svelte";
  import ReportView from "./lib/views/ReportView.svelte";
  import SystemView from "./lib/views/SystemView.svelte";
  import PKIView from "./lib/views/PKIView.svelte";
  import LoginView from "./lib/views/LoginView.svelte";
  import PublicDashboardView from "./lib/views/PublicDashboardView.svelte";
  import ConfigModal from "./lib/components/ConfigModal.svelte";
  import HelpDialog from "./lib/components/HelpDialog.svelte";
  import GlobalModalHost from "./lib/components/common/GlobalModalHost.svelte";
  import { fetchMapConf, fetchCustomIcons, fetchMe, fetchUpdateCheck, fetchHAStatus, login, logout, setStoredToken, type UserEnt, type HAStatus } from "./lib/api";
  import { setCustomIcons } from "./lib/common";
  import { authStore, getRoleBadgeLabel } from "./lib/stores/authStore.svelte";
  import { _ } from "svelte-i18n";
  import { switchLocale, getSavedLocale, type SupportedLocale } from "./lib/i18n";
  import logoUrl from "./assets/logo.png";
  import {
    Network,
    MapPin,
    Layers,
    Calendar,
    BarChart3,
    Info,
    Settings,
    Moon,
    Sun,
    HelpCircle,
    Activity,
    Radio,
    Languages,
    ShieldCheck,
    LogOut,
    UserCircle,
    Loader2,
    Sparkles,
    ArrowLeftRight,
  } from "@lucide/svelte";

  type PageType = "map" | "location" | "list" | "logs" | "otel" | "mqtt" | "reports" | "system" | "pki";

  let currentPage = $state<PageType>("map");
  let currentLocale = $state<SupportedLocale>(getSavedLocale());
  let isDark = $state(
    typeof window !== "undefined"
      ? localStorage.getItem("twsnmp_theme") !== "light"
      : true
  );
  let showConfig = $state(false);
  let configInitialTab = $state<"map" | "ha">("map");
  let showHelp = $state(false);
  let mapName = $state("My Network");
  let haStatus = $state<HAStatus | null>(null);

  let isPublicDashboard = $state(false);
  let publicDashboardKey = $state("");

  if (typeof window !== "undefined") {
    const path = window.location.pathname;
    if (path.startsWith("/dashboard/")) {
      const parts = path.split("/");
      if (parts.length >= 3 && parts[2]) {
        isPublicDashboard = true;
        publicDashboardKey = decodeURIComponent(parts[2]);
      }
    }
  }

  let isAuthenticated = $state(false);
  let currentUser = $state<UserEnt | null>(null);
  $effect(() => {
    authStore.setUser(currentUser);
  });
  let authLoading = $state(true);
  let hasUpdate = $state(false);

  const checkForUpdates = async () => {
    try {
      const info = await fetchUpdateCheck(false);
      if (info && info.has_update) {
        hasUpdate = true;
      }
    } catch {
      // ignore
    }
  };

  const refreshHAStatus = async () => {
    if (!isAuthenticated) return;
    try {
      haStatus = await fetchHAStatus();
    } catch {
      // ignore
    }
  };

  const refreshConf = async () => {
    try {
      const [conf, icons] = await Promise.all([
        fetchMapConf().catch(() => null),
        fetchCustomIcons().catch(() => []),
      ]);
      if (conf?.MapName) mapName = conf.MapName;
      if (icons) setCustomIcons(icons);
      void checkForUpdates();
      void refreshHAStatus();
    } catch {
      // default
    }
    if (typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent("twsnmp:reload-map"));
    }
  };

  const cleanAuthParams = () => {
    try {
      if (typeof window === "undefined" || !window.history) return;
      const url = new URL(window.location.href);
      let changed = false;
      for (const key of ["UserID", "Password", "user", "password", "token"]) {
        if (url.searchParams.has(key)) {
          url.searchParams.delete(key);
          changed = true;
        }
      }
      if (changed) {
        window.history.replaceState({}, document.title, url.pathname + (url.searchParams.toString() ? "?" + url.searchParams.toString() : "") + url.hash);
      }
    } catch (e) {
      console.error("Failed to clean auth params:", e);
    }
  };

  const checkAuth = async () => {
    if (isPublicDashboard) {
      authLoading = false;
      return;
    }
    try {
      if (typeof window !== "undefined") {
        const params = new URLSearchParams(window.location.search);
        const token = params.get("token");
        const userParam = params.get("user") || params.get("UserID");
        const passParam = params.get("password") || params.get("Password");
        const viewParam = params.get("view");
        if (viewParam && ["map", "location", "list", "logs", "otel", "mqtt", "reports", "system", "pki"].includes(viewParam)) {
          currentPage = viewParam as PageType;
        }

        if (token) {
          setStoredToken(token);
          const user = await fetchMe();
          if (user) {
            isAuthenticated = true;
            currentUser = user;
            cleanAuthParams();
            await refreshConf();
            return;
          }
          setStoredToken(null);
        }

        if (userParam && passParam) {
          try {
            const res = await login(userParam, passParam);
            if (res?.user) {
              isAuthenticated = true;
              currentUser = res.user;
              cleanAuthParams();
              await refreshConf();
              return;
            }
          } catch (e) {
            console.error("Auto login failed:", e);
          }
        }

        cleanAuthParams();
      }

      const user = await fetchMe();
      if (user) {
        isAuthenticated = true;
        currentUser = user;
        await refreshConf();
      } else {
        isAuthenticated = false;
        currentUser = null;
      }
    } catch {
      isAuthenticated = false;
      currentUser = null;
    } finally {
      authLoading = false;
    }
  };

  const handleLoginSuccess = async (user: UserEnt) => {
    isAuthenticated = true;
    currentUser = user;
    await refreshConf();
  };

  const handleLogout = async () => {
    await logout();
    isAuthenticated = false;
    currentUser = null;
  };

  onMount(() => {
    const savedTheme = localStorage.getItem("twsnmp_theme");
    if (savedTheme === "light") {
      isDark = false;
      document.documentElement.classList.remove("dark");
    } else {
      isDark = true;
      document.documentElement.classList.add("dark");
    }

    void checkAuth();

    // Listen for unauthorized events to smoothly redirect to login
    const onUnauthorized = () => {
      isAuthenticated = false;
      currentUser = null;
    };
    window.addEventListener("twsnmp:unauthorized", onUnauthorized);

    // Listen for cross-view navigation events (e.g. from ReportView to MQTT/OTel)
    const onPageChange = (e: Event) => {
      const customEvent = e as CustomEvent<PageType>;
      if (customEvent.detail) {
        currentPage = customEvent.detail;
      }
    };
    window.addEventListener("twsnmp:change-page", onPageChange);

    const onOpenConfigTab = (e: Event) => {
      const customEvent = e as CustomEvent<"map" | "ha">;
      configInitialTab = customEvent.detail || "map";
      showConfig = true;
    };
    const onHAUpdated = () => {
      void refreshHAStatus();
    };
    window.addEventListener("twsnmp:open-config", onOpenConfigTab);
    window.addEventListener("twsnmp:ha-updated", onHAUpdated);

    const haInterval = setInterval(() => {
      if (isAuthenticated) {
        void refreshHAStatus();
      }
    }, 10000);

    return () => {
      clearInterval(haInterval);
      window.removeEventListener("twsnmp:unauthorized", onUnauthorized);
      window.removeEventListener("twsnmp:change-page", onPageChange);
      window.removeEventListener("twsnmp:open-config", onOpenConfigTab);
      window.removeEventListener("twsnmp:ha-updated", onHAUpdated);
    };
  });

  const toggleTheme = () => {
    isDark = !isDark;
    if (isDark) {
      document.documentElement.classList.add("dark");
      localStorage.setItem("twsnmp_theme", "dark");
    } else {
      document.documentElement.classList.remove("dark");
      localStorage.setItem("twsnmp_theme", "light");
    }
  };

  const toggleLocale = () => {
    const next: SupportedLocale = currentLocale === "ja" ? "en" : "ja";
    currentLocale = next;
    switchLocale(next);
  };

  const navItems = [
    { id: "map", icon: Network },
    { id: "location", icon: MapPin, label: "nav.location" },
    { id: "list", icon: Layers },
    { id: "reports", icon: BarChart3 },
    { id: "pki", icon: ShieldCheck, label: "pki.title" },
    { id: "logs", icon: Calendar },
    { id: "otel", icon: Activity, mdi: "mdi-telescope" },
    { id: "mqtt", icon: Radio, mdi: "mdi-access-point-network" },
    { id: "system", icon: Info },
  ];
</script>

{#if isPublicDashboard}
  <PublicDashboardView key={publicDashboardKey} />
{:else if authLoading}
  <!-- Splash Loading -->
  <div class="flex h-screen w-screen items-center justify-center bg-slate-100 dark:bg-[#070d1e]">
    <div class="flex flex-col items-center gap-3">
      <div class="relative flex h-14 w-14 items-center justify-center rounded-2xl overflow-hidden shadow-xl border border-slate-200 dark:border-cyan-500/30 bg-slate-900 animate-pulse">
        <img src={logoUrl} alt="TWSNMP NEO" class="h-full w-full object-contain p-2" />
      </div>
      <div class="flex items-center gap-2 text-xs font-semibold text-slate-600 dark:text-slate-400">
        <Loader2 class="h-4 w-4 animate-spin text-cyan-600" />
        <span>Loading TWSNMP NEO...</span>
      </div>
    </div>
  </div>
{:else if !isAuthenticated}
  <!-- Login Screen with Cat Welcome Animation -->
  <LoginView onLoginSuccess={handleLoginSuccess} {isDark} onToggleTheme={toggleTheme} />
{:else}
  <!-- Main Application Workspace -->
  <div class="flex h-screen w-screen flex-col overflow-hidden bg-slate-100 text-slate-800 dark:bg-[#0b1329] dark:text-[#f1f5f9] font-sans">
    <!-- Top Navigation Bar matching twsnmpfk Image 1 + twnoaa palette -->
    <header class="flex h-17 shrink-0 items-center justify-between border-b border-slate-200 bg-white/95 dark:border-slate-800 dark:bg-slate-950 px-4 py-2 shadow-sm dark:shadow-xl z-30 transition-colors">
      <!-- Brand -->
      <div class="flex items-center gap-3">
        <div class="relative flex h-10 w-10 shrink-0 items-center justify-center rounded-xl overflow-hidden shadow-md shadow-cyan-500/20 border border-slate-200/60 dark:border-cyan-500/30 bg-slate-900">
          <img src={logoUrl} alt="TWSNMP NEO" class="h-full w-full object-cover" />
        </div>
        <div>
          <h1 class="text-sm font-bold tracking-tight text-slate-900 dark:text-slate-100 flex items-center gap-2">
            {$_('app.title')}
            <span class="text-xs font-normal text-slate-500 dark:text-slate-400">- {mapName}</span>
          </h1>
          <p class="text-[10px] text-slate-500 dark:text-slate-400 font-medium">{$_('app.subtitle')}</p>
        </div>
      </div>

      <!-- Center Navigation Tabs with Stacked Icon + Label -->
      <nav class="flex items-center gap-1 bg-slate-100 dark:bg-slate-900/90 p-1 rounded-xl border border-slate-200 dark:border-slate-800">
        {#each navItems as item}
          <button
            data-testid={`nav-${item.id}`}
            onclick={() => (currentPage = item.id as PageType)}
            class="relative flex flex-col items-center justify-center min-w-[58px] py-1 px-2.5 rounded-lg text-[11px] font-medium transition-all {currentPage === item.id ? 'bg-cyan-600 text-white shadow-md shadow-cyan-600/30 font-semibold' : 'text-slate-600 hover:text-slate-900 hover:bg-slate-200 dark:text-slate-400 dark:hover:text-slate-200 dark:hover:bg-slate-800/60'}"
          >
            {#if item.id === 'system' && hasUpdate}
              <span class="absolute top-1 right-1.5 flex h-2 w-2">
                <span class="animate-ping absolute inline-flex h-full w-full rounded-full bg-cyan-400 opacity-75"></span>
                <span class="relative inline-flex rounded-full h-2 w-2 bg-cyan-500"></span>
              </span>
            {/if}
            {#if item.mdi}
              <span class="mdi {item.mdi} text-base leading-none mb-0.5 {currentPage === item.id ? 'text-white' : 'text-slate-500 dark:text-slate-400'}"></span>
            {:else}
              <item.icon class="h-4 w-4 mb-0.5 {currentPage === item.id ? 'text-white' : 'text-slate-500 dark:text-slate-400'}" />
            {/if}
            <span>{$_(item.label ?? 'nav.' + item.id)}</span>
          </button>
        {/each}
      </nav>

      <!-- Right Controls -->
      <div class="flex items-center gap-2">
        <!-- HA Active / Standby Status Indicator -->
        {#if haStatus?.enable}
          {#if haStatus.role === "standby"}
            <button
              type="button"
              data-testid="ha-header-badge"
              onclick={() => {
                if (currentUser?.role === "admin") {
                  configInitialTab = "ha";
                  showConfig = true;
                } else {
                  currentPage = "system";
                }
              }}
              title={$_('ha.standbyBannerHint')}
              class="flex h-8 items-center gap-1.5 px-2.5 rounded-xl border border-amber-300 bg-amber-50 text-amber-800 hover:bg-amber-100 dark:border-amber-800/60 dark:bg-amber-950/40 dark:text-amber-300 dark:hover:bg-amber-900/40 transition-colors text-xs font-bold cursor-pointer"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-amber-500 animate-pulse shrink-0"></span>
              <span>STANDBY</span>
              <span class="hidden xl:inline text-[10px] font-normal opacity-80">
                ({$_('ha.standbyBanner')}{haStatus.last_sync_time ? ` · ${haStatus.sync_lag_sec}s` : ''})
              </span>
            </button>
          {:else if haStatus.role === "active"}
            <button
              type="button"
              data-testid="ha-header-badge"
              onclick={() => {
                if (currentUser?.role === "admin") {
                  configInitialTab = "ha";
                  showConfig = true;
                } else {
                  currentPage = "system";
                }
              }}
              title={haStatus.peer_reachable ? `${$_('ha.title')} (ACTIVE)` : $_('ha.peerUnreachable')}
              class="flex h-8 items-center gap-1.5 px-2.5 rounded-xl border transition-colors text-xs font-bold cursor-pointer {haStatus.peer_reachable ? 'border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100 dark:border-emerald-800/60 dark:bg-emerald-950/40 dark:text-emerald-300' : 'border-amber-300 bg-amber-50 text-amber-800 hover:bg-amber-100 dark:border-amber-800/60 dark:bg-amber-950/40 dark:text-amber-300'}"
            >
              <span class="h-1.5 w-1.5 rounded-full shrink-0 {haStatus.peer_reachable ? 'bg-emerald-500' : 'bg-amber-500'}"></span>
              <span>HA ACTIVE</span>
            </button>
          {/if}
        {/if}

        <!-- Current User Profile Badge -->
        {#if currentUser}
          <div
            data-testid="user-badge"
            title={`Logged in as ${currentUser.name || currentUser.user} (${getRoleBadgeLabel(currentUser.role)})`}
            class="flex h-8 items-center gap-1.5 px-2.5 rounded-xl border border-slate-200 bg-slate-50 text-slate-700 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200 text-xs font-semibold"
          >
            <UserCircle class="h-4 w-4 text-cyan-600 dark:text-cyan-400" />
            <span class="max-w-[100px] truncate">{currentUser.name || currentUser.user}</span>
            <span class="text-[9px] px-1 py-0.2 rounded font-bold uppercase bg-slate-200 dark:bg-slate-800 text-slate-600 dark:text-slate-400">
              {getRoleBadgeLabel(currentUser.role)}
            </span>
          </div>
        {/if}

        <!-- Language Switcher -->
        <button
          data-testid="btn-locale"
          onclick={toggleLocale}
          title={$_('nav.language')}
          class="flex h-8 items-center gap-1 px-2.5 rounded-xl border border-slate-200 bg-slate-50 text-slate-700 hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200 dark:hover:border-slate-700 dark:hover:text-white transition-colors text-xs font-semibold"
        >
          <Languages class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
          <span>{currentLocale.toUpperCase()}</span>
        </button>

        {#if !authStore.isReadonly}
          <!-- Settings Button -->
          <button
            data-testid="btn-config"
            onclick={() => { configInitialTab = "map"; showConfig = true; }}
            title={$_('nav.settings')}
            class="flex h-8 w-8 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-600 hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300 dark:hover:border-slate-700 dark:hover:text-white transition-colors"
          >
            <Settings class="h-4 w-4 text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200" />
          </button>
        {/if}

        <!-- Theme Toggle -->
        <button
          data-testid="btn-theme"
          onclick={toggleTheme}
          title={$_('nav.theme')}
          class="flex h-8 w-8 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-600 hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300 dark:hover:border-slate-700 dark:hover:text-white transition-colors"
        >
          {#if isDark}
            <Sun class="h-4 w-4 text-amber-400" />
          {:else}
            <Moon class="h-4 w-4 text-cyan-600" />
          {/if}
        </button>

        <!-- Help Button -->
        <button
          data-testid="btn-help"
          onclick={() => (showHelp = true)}
          title={$_('nav.help')}
          class="flex h-8 w-8 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-600 hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300 dark:hover:border-slate-700 dark:hover:text-white transition-colors"
        >
          <HelpCircle class="h-4 w-4 text-slate-500 dark:text-slate-400" />
        </button>

        <!-- Logout Button -->
        <button
          data-testid="btn-logout"
          onclick={handleLogout}
          title={$_('auth.logout') || 'ログアウト'}
          class="flex h-8 w-8 items-center justify-center rounded-xl border border-rose-200 bg-rose-50 text-rose-600 hover:bg-rose-100 hover:border-rose-300 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-400 dark:hover:bg-rose-900/60 transition-colors"
        >
          <LogOut class="h-4 w-4" />
        </button>
      </div>
    </header>

    <!-- Main View Area -->
    <main class="flex-1 overflow-hidden relative">
      {#if currentPage === "map"}
        <MapView />
      {:else if currentPage === "location"}
        <LocationView />
      {:else if currentPage === "list"}
        <ListView />
      {:else if currentPage === "logs"}
        <LogView />
      {:else if currentPage === "otel"}
        <OTelView />
      {:else if currentPage === "mqtt"}
        <MQTTView />
      {:else if currentPage === "reports"}
        <ReportView />
      {:else if currentPage === "system"}
        <SystemView />
      {:else if currentPage === "pki"}
        <PKIView />
      {/if}
    </main>

    <!-- Global Modals & Drawers -->
    <ConfigModal bind:show={showConfig} initialTab={configInitialTab} onSaved={refreshConf} currentUser={currentUser} />
    <HelpDialog bind:show={showHelp} currentPage={currentPage} />

    <!-- Preload Material Design Icons font so browser immediately fetches woff2 -->
    <span class="mdi mdi-monitor pointer-events-none fixed -top-[9999px] -left-[9999px] opacity-0" aria-hidden="true"></span>
  </div>
{/if}

<!-- Global Modal Host for Confirms, Loadings, and Alerts with Animated Cat -->
<GlobalModalHost />


