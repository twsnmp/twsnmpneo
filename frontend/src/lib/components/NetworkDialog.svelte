<script lang="ts">
  import { untrack } from "svelte";
  import {
    saveNetwork,
    refreshNetworkPorts,
    fetchCredentials,
    fetchDeviceCatalog,
    detectNetworkDeviceModel,
    type NetworkEnt,
    type CredentialEnt,
    type DeviceCatalogEnt,
  } from "../api";
  import { checkNetworkPos, refreshDeviceCatalog } from "../map/map";
  import { _ } from "svelte-i18n";
  import {
    X,
    Save,
    Server,
    Network,
    RotateCw,
    AlertTriangle,
    Shield,
    Terminal,
    HardDrive,
    Sparkles,
    Plus,
    Pencil,
  } from "@lucide/svelte";
  import WebUrlListEditor from "./shared/WebUrlListEditor.svelte";
  import SnmpConfigFields from "./shared/SnmpConfigFields.svelte";
  import SshConfigFields from "./shared/SshConfigFields.svelte";
  import GnmiConfigFields from "./shared/GnmiConfigFields.svelte";
  import DeviceCalibrationModal from "./DeviceCalibrationModal.svelte";

  let {
    show = $bindable(false),
    network = $bindable<any>(null),
    onSave = () => {},
  } = $props<{
    show: boolean;
    network: any;
    onSave?: (saved: NetworkEnt) => void;
  }>();

  // Basic Info
  let name = $state("");
  let ip = $state("");
  let descr = $state("");
  let urlList = $state<string[]>([""]);
  let totalPorts = $state(8);
  let hPorts = $state(8);
  let unmanaged = $state(false);
  let arpWatch = $state(false);
  let lldp = $state(false);
  let errorMsg = $state("");
  let ports = $state<any[]>([]);

  // SNMP
  let enableSnmp = $state(true);
  let snmpMode = $state("v2c");
  let community = $state("public");
  let snmpUser = $state("");
  let snmpPassword = $state("");
  let snmpPort = $state(161);

  // SSH
  let enableSsh = $state(false);
  let sshAuthMode = $state<"custom" | "profile">("custom");
  let sshUser = $state("");
  let sshPassword = $state("");
  let publicKey = $state("");
  let credentialId = $state("");
  let credentialsList = $state<CredentialEnt[]>([]);

  // gNMI
  let enableGnmi = $state(false);
  let gnmiPort = $state("57400");
  let gnmiEncoding = $state("json_ietf");
  let gnmiUser = $state("");
  let gnmiPassword = $state("");

  // Display Mode & Device Panel
  let displayMode = $state<"grid" | "device">("grid");
  let deviceModelId = $state("");
  let imageWidth = $state(480);
  let deviceCatalog = $state<DeviceCatalogEnt[]>([]);
  let detectingModel = $state(false);
  let detectMsg = $state("");
  let showCalibration = $state(false);
  let editingCustomModel = $state<DeviceCatalogEnt | undefined>(undefined);

  let saveError = $state("");
  let isSubmitting = $state(false);
  let refreshingPorts = $state(false);

  const selectedModel = $derived(
    deviceCatalog.find((m) => m.id === deviceModelId) || null
  );

  const loadCatalog = async () => {
    try {
      deviceCatalog = (await fetchDeviceCatalog()) || [];
    } catch {
      deviceCatalog = [];
    }
  };

  $effect(() => {
    if (show) {
      untrack(() => {
        saveError = "";
        detectMsg = "";
        isSubmitting = false;
        loadCatalog();
        fetchCredentials()
          .then((list) => {
            credentialsList = list;
          })
          .catch(() => {});

        if (network && (network.id || network.ID)) {
          name = network.name || network.Name || "";
          ip = network.ip || network.IP || "";
          descr = network.descr || network.Descr || "";

          const rawUrl = network.url || network.URL || "";
          const parsed = rawUrl
            ? rawUrl
                .split(/[,;\n]/)
                .map((u: string) => u.trim())
                .filter((u: string) => u.length > 0)
            : [];
          urlList = parsed.length > 0 ? parsed : [""];

          const rawPorts = network.ports || network.Ports;
          totalPorts = Array.isArray(rawPorts) ? rawPorts.length : 8;
          hPorts = network.h_ports || network.HPorts || 8;
          unmanaged = network.unmanaged ?? network.Unmanaged ?? false;
          arpWatch = network.arp_watch ?? network.ArpWatch ?? false;
          lldp = network.lldp ?? network.LLDP ?? false;
          errorMsg = network.error || network.Error || "";
          ports = Array.isArray(rawPorts) ? JSON.parse(JSON.stringify(rawPorts)) : [];
          if (ports.length === 0 && unmanaged) generateDefaultPorts();
          displayMode = (network.display_mode || network.DisplayMode) === "device" ? "device" : "grid";
          deviceModelId = network.device_model_id || network.DeviceModelID || "";
          imageWidth = Number(network.image_width || network.ImageWidth) || 480;

          // SNMP (fallback to legacy user/password for unmigrated SNMPv3)
          const rawSnmpMode = network.snmp_mode || network.SnmpMode || "";
          const rawCommunity = network.community || network.Community || "";
          const rawSnmpUser = network.snmp_user || network.SnmpUser || "";
          const rawSnmpPassword = network.snmp_password || network.SnmpPassword || "";
          const legacyUser = network.user || network.User || "";
          const legacyPassword = network.password || network.Password || "";
          if (rawSnmpMode === "none") {
            enableSnmp = false;
            snmpMode = "v2c";
          } else if (rawSnmpMode && rawSnmpMode !== "") {
            enableSnmp = true;
            snmpMode = rawSnmpMode;
          } else if (rawCommunity || rawSnmpUser) {
            enableSnmp = true;
            snmpMode = "v2c";
          } else {
            enableSnmp = false;
            snmpMode = "v2c";
          }
          const isV3 = snmpMode.toLowerCase().startsWith("v3");
          community = rawCommunity || "public";
          snmpUser = rawSnmpUser || (isV3 ? legacyUser : "");
          snmpPassword = rawSnmpPassword || (isV3 && !rawSnmpUser ? legacyPassword : "");
          snmpPort = Number(network.snmp_port || network.SnmpPort || 161);

          // SSH
          sshUser = network.ssh_user || network.SSHUser || "";
          sshPassword = network.ssh_password || network.SSHPassword || "";
          publicKey = network.public_key || network.PublicKey || "";
          credentialId = network.credential_id || network.CredentialID || "";
          const rawSshAuthMode = (network.ssh_auth_mode || network.SSHAuthMode || "").toLowerCase();
          if (rawSshAuthMode === "profile" || rawSshAuthMode === "custom") {
            sshAuthMode = rawSshAuthMode;
          } else if (credentialId) {
            sshAuthMode = "profile";
          } else {
            sshAuthMode = "custom";
          }
          enableSsh = !!(sshUser || sshPassword || publicKey || credentialId || rawSshAuthMode);

          // gNMI
          gnmiPort = network.gnmi_port || network.GNMIPort || "57400";
          gnmiEncoding = network.gnmi_encoding || network.GNMIEncoding || "json_ietf";
          gnmiUser = network.gnmi_user || network.GNMIUser || "";
          gnmiPassword = network.gnmi_password || network.GNMIPassword || "";
          enableGnmi = !!(
            gnmiUser ||
            gnmiPassword ||
            ((network.gnmi_port || network.GNMIPort) &&
              (network.gnmi_port || network.GNMIPort) !== "57400")
          );
        } else {
          name = network?.name || "";
          ip = network?.ip || "";
          descr = network?.descr || "";
          const rawUrl = network?.url || "";
          const parsed = rawUrl
            ? rawUrl
                .split(/[,;\n]/)
                .map((u: string) => u.trim())
                .filter((u: string) => u.length > 0)
            : [];
          urlList = parsed.length > 0 ? parsed : [""];

          totalPorts = network?.ports?.length || 8;
          hPorts = network?.h_ports || 8;
          unmanaged = network?.unmanaged ?? false;
          enableSnmp = network?.snmp_mode !== "none";
          snmpMode = (network?.snmp_mode && network?.snmp_mode !== "none") ? network.snmp_mode : "v2c";
          community = network?.community || "public";
          snmpUser = network?.snmp_user || network?.user || "";
          snmpPassword = network?.snmp_password || network?.password || "";
          snmpPort = Number(network?.snmp_port || 161);
          arpWatch = network?.arp_watch ?? false;
          lldp = network?.lldp ?? false;
          errorMsg = "";
          ports = Array.isArray(network?.ports) ? JSON.parse(JSON.stringify(network.ports)) : [];
          if (ports.length === 0 && unmanaged) generateDefaultPorts();
          displayMode = (network?.display_mode || network?.DisplayMode) === "device" ? "device" : "grid";
          deviceModelId = network?.device_model_id || network?.DeviceModelID || "";
          imageWidth = Number(network?.image_width || network?.ImageWidth) || 480;

          enableSsh = false;
          sshAuthMode = "custom";
          sshUser = "";
          sshPassword = "";
          publicKey = "";
          credentialId = "";

          enableGnmi = false;
          gnmiPort = "57400";
          gnmiEncoding = "json_ietf";
          gnmiUser = "";
          gnmiPassword = "";
        }
      });
    }
  });

  const generateDefaultPorts = () => {
    ports = [];
    let x = 0;
    let y = 0;
    for (let i = 0; i < totalPorts; i++) {
      ports.push({
        id: `port-${i + 1}`,
        name: `#${i + 1}`,
        state: "unknown",
        x: x,
        y: y,
      });
      x++;
      if (x >= hPorts) {
        x = 0;
        y++;
      }
    }
  };

  const buildPayload = (base: any) => {
    const finalUrl = urlList
      .map((u) => u.trim())
      .filter((u) => u.length > 0)
      .join(",");
    const isSnmpV3 = snmpMode.toLowerCase().startsWith("v3");
    return {
      ...base,
      name,
      ip,
      descr,
      url: finalUrl,
      unmanaged,
      snmp_mode: enableSnmp ? snmpMode : "none",
      community: enableSnmp && !isSnmpV3 ? community : "",
      snmp_user: enableSnmp && isSnmpV3 ? snmpUser : "",
      snmp_password: enableSnmp && isSnmpV3 ? snmpPassword : "",
      snmp_port: enableSnmp ? Number(snmpPort) || 161 : 0,
      ssh_auth_mode: enableSsh ? sshAuthMode : "",
      ssh_user: enableSsh && sshAuthMode === "custom" ? sshUser : "",
      ssh_password: enableSsh && sshAuthMode === "custom" ? sshPassword : "",
      credential_id: enableSsh && sshAuthMode === "profile" ? credentialId : "",
      public_key: enableSsh ? publicKey : "",
      gnmi_port: enableGnmi ? gnmiPort : "",
      gnmi_encoding: enableGnmi ? gnmiEncoding : "",
      gnmi_user: enableGnmi ? gnmiUser : "",
      gnmi_password: enableGnmi ? gnmiPassword : "",
      arp_watch: arpWatch,
      lldp,
      h_ports: Number(hPorts) || 8,
      display_mode: displayMode,
      device_model_id: deviceModelId,
      image_width: Math.max(240, Math.min(1200, Number(imageWidth) || 480)),
    };
  };

  const handleDetectDeviceModel = async () => {
    const netId = network?.id || network?.ID;
    if (!netId || detectingModel) return;
    detectingModel = true;
    detectMsg = "";
    try {
      const res = await detectNetworkDeviceModel(netId);
      if (res.Error) {
        detectMsg = res.Error;
      } else if (res.ModelID) {
        deviceModelId = res.ModelID;
        detectMsg = $_("network.detectSuccess", {
          values: {
            vendor: res.Vendor || "",
            model: res.ModelName || res.ModelID,
            by: res.MatchedBy || "local",
          },
        });
      } else {
        detectMsg = $_("network.detectNotFound");
      }
    } catch (e: any) {
      detectMsg = String(e?.message || e);
    } finally {
      detectingModel = false;
    }
  };

  const onCreateCustomModel = () => {
    editingCustomModel = undefined;
    showCalibration = true;
  };

  const onEditCustomModel = () => {
    if (!selectedModel || selectedModel.source !== "user") return;
    editingCustomModel = selectedModel;
    showCalibration = true;
  };

  const onCalibrationSaved = async (savedId: string) => {
    await refreshDeviceCatalog(savedId || undefined);
    await loadCatalog();
    if (savedId) {
      deviceModelId = savedId;
    }
  };

  const handleSave = async () => {
    if (isSubmitting) return;
    if (!name && (unmanaged || !ip)) {
      saveError = $_("network.requiredName");
      return;
    }
    if (unmanaged && ports.length !== totalPorts) {
      generateDefaultPorts();
    }

    const net = {
      ...buildPayload(network || { id: "", x: 240, y: 120 }),
      ports,
      x: typeof network?.x === "number" && network.x > 0 ? network.x : 240,
      y: typeof network?.y === "number" && network.y > 0 ? network.y : 120,
      w: Math.max(hPorts * 45 + 30, 200),
      h: Math.ceil(ports.length / hPorts) * 60 + 50,
    };
    checkNetworkPos(net);

    isSubmitting = true;
    saveError = "";
    try {
      const saved = await saveNetwork(net);
      onSave(saved);
      show = false;
    } catch (e: any) {
      saveError = $_("network.saveError") + ": " + (e.message || e);
    } finally {
      isSubmitting = false;
    }
  };

  const handleRefreshPorts = async () => {
    const netId = network?.id || network?.ID;
    if (!netId) return;
    refreshingPorts = true;
    saveError = "";
    try {
      const netToSave = buildPayload(network || { id: netId });
      await saveNetwork(netToSave);

      const updated = await refreshNetworkPorts(netId);
      if (!name && updated.name) name = updated.name;
      if (!descr && updated.descr) descr = updated.descr;
      if (updated.ports && updated.ports.length > 0) {
        ports = JSON.parse(JSON.stringify(updated.ports));
        totalPorts = ports.length;
      }
      lldp = updated.lldp ?? updated.LLDP ?? false;
      errorMsg = updated.error || updated.Error || "";
      onSave(updated);
    } catch (e: any) {
      saveError = $_("network.refreshError") + ": " + (e.message || e);
    } finally {
      refreshingPorts = false;
    }
  };
</script>

{#if show}
  <div
    data-testid="network-dialog"
    class="fixed inset-0 z-[60] flex items-center justify-center bg-black/75 p-4 backdrop-blur-md"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    onkeydown={(e) => {
      if (e.key === "Escape" && !isSubmitting) show = false;
    }}
  >
    <div class="flex h-auto max-h-[92vh] w-full max-w-6xl flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-[#0b1329] shadow-2xl overflow-hidden text-slate-800 dark:text-slate-200">
      <!-- Modal Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-4 shrink-0">
        <div class="flex items-center gap-3">
          <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-cyan-500/20 to-blue-500/10 border border-cyan-500/30 text-cyan-400">
            <Network class="h-5 w-5" />
          </div>
          <div>
            <h2 class="text-base font-bold text-slate-900 dark:text-slate-100">
              {network?.id || network?.ID ? $_("network.editTitle") : $_("network.createTitle")}
            </h2>
            <p class="text-[11px] text-slate-400">{$_("network.subtitle")}</p>
          </div>
        </div>
        <button
          type="button"
          aria-label={$_("common.close")}
          disabled={isSubmitting}
          onclick={() => (show = false)}
          class="rounded-xl p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-800 dark:hover:text-slate-100 disabled:opacity-50 disabled:cursor-not-allowed transition-colors cursor-pointer"
        >
          <X class="h-5 w-5" />
        </button>
      </div>

      <!-- Modal Body (2-Column Grid matching NodeDialog) -->
      <div class="flex-1 overflow-y-auto p-6 bg-slate-50/60 dark:bg-slate-900/40 text-xs">
        {#if saveError}
          <div class="flex items-center gap-2 rounded-xl border border-rose-800/40 bg-rose-950/40 p-3.5 text-xs font-medium text-rose-300 shadow-sm mb-5">
            <X class="h-4 w-4 text-rose-400 shrink-0" />
            <span>{saveError}</span>
          </div>
        {/if}

        {#if errorMsg}
          <div class="flex items-center gap-2 rounded-xl border border-amber-800/40 bg-amber-950/40 p-3.5 text-xs font-medium text-amber-300 shadow-sm mb-5">
            <AlertTriangle class="h-4 w-4 text-amber-400 shrink-0" />
            <span>{$_("network.snmpStatus", { values: { error: errorMsg } }) || `SNMP状態: ${errorMsg}`}</span>
          </div>
        {/if}

        <div class="grid grid-cols-1 lg:grid-cols-2 gap-6 items-start">
          <!-- LEFT COLUMN: Basic Info, Web URLs, Port List Preview -->
          <div class="space-y-5">
            <!-- Section 1: Basic Info -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
              <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2 border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <Network class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                {$_("network.paramsTitle")}
              </h3>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label for="hub-name" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("network.name")} {#if unmanaged || !ip}<span class="text-rose-500">*</span>{/if}
                  </label>
                  <input
                    id="hub-name"
                    data-testid="network-input-name"
                    type="text"
                    bind:value={name}
                    placeholder={$_("network.defaultName")}
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div>
                  <label for="hub-ip" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("network.ip")}
                  </label>
                  <input
                    id="hub-ip"
                    data-testid="network-input-ip"
                    type="text"
                    bind:value={ip}
                    placeholder={$_("network.ipPlaceholder")}
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div class="sm:col-span-2">
                  <label for="hub-descr" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("network.descr")}
                  </label>
                  <input
                    id="hub-descr"
                    type="text"
                    bind:value={descr}
                    placeholder=""
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                {#if unmanaged}
                  <div>
                    <label for="hub-total-ports" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                      {$_("network.totalPorts")}
                    </label>
                    <select
                      id="hub-total-ports"
                      bind:value={totalPorts}
                      onchange={generateDefaultPorts}
                      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                    >
                      <option value={4}>4 {$_("network.portsUnit")}</option>
                      <option value={8}>8 {$_("network.portsUnit")}</option>
                      <option value={16}>16 {$_("network.portsUnit")}</option>
                      <option value={24}>24 {$_("network.portsUnit")}</option>
                      <option value={48}>48 {$_("network.portsUnit")}</option>
                    </select>
                  </div>

                  <div>
                    <label for="hub-h-ports-unmanaged" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                      {$_("network.hPorts")}
                    </label>
                    <input
                      id="hub-h-ports-unmanaged"
                      type="number"
                      min={2}
                      max={48}
                      bind:value={hPorts}
                      onchange={generateDefaultPorts}
                      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
                    />
                  </div>
                {:else}
                  <div>
                    <label for="hub-h-ports-managed" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                      {$_("network.hPorts")}
                    </label>
                    <input
                      id="hub-h-ports-managed"
                      type="number"
                      min={2}
                      max={48}
                      bind:value={hPorts}
                      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
                    />
                  </div>

                  <div class="flex items-center pt-5">
                    <label class="flex items-center gap-2.5 cursor-pointer">
                      <input
                        type="checkbox"
                        bind:checked={arpWatch}
                        class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-cyan-500 focus:ring-cyan-500/20"
                      />
                      <span class="text-xs text-slate-700 dark:text-slate-300 font-medium">{$_("network.arpWatch")}</span>
                    </label>
                  </div>
                {/if}

                <div class="sm:col-span-2 pt-2 border-t border-slate-100 dark:border-slate-800/60">
                  <label class="flex items-center gap-2.5 cursor-pointer">
                    <input
                      type="checkbox"
                      bind:checked={unmanaged}
                      onchange={() => {
                        if (unmanaged && ports.length === 0) {
                          generateDefaultPorts();
                        } else if (!unmanaged && !(network?.id || network?.ID)) {
                          ports = [];
                        }
                      }}
                      class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-cyan-500 focus:ring-cyan-500/20"
                    />
                    <span class="text-xs text-slate-700 dark:text-slate-300 font-medium">{$_("network.unmanaged")}</span>
                  </label>
                </div>
              </div>
            </div>

            <!-- Section 1.5: Display Mode (Grid / Real Device Panel) -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-3.5">
              <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <HardDrive class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                  {$_("network.displayMode")}
                </h3>
                <div class="inline-flex rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-100 dark:bg-slate-950 p-0.5 text-[11px] font-semibold">
                  <button
                    type="button"
                    onclick={() => (displayMode = "grid")}
                    class="px-3 py-1 rounded-lg transition-colors cursor-pointer {displayMode === 'grid' ? 'bg-cyan-600 text-white shadow-sm' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'}"
                  >
                    {$_("network.displayModeGrid")}
                  </button>
                  <button
                    type="button"
                    onclick={() => (displayMode = "device")}
                    class="px-3 py-1 rounded-lg transition-colors cursor-pointer {displayMode === 'device' ? 'bg-cyan-600 text-white shadow-sm' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'}"
                  >
                    {$_("network.displayModeDevice")}
                  </button>
                </div>
              </div>

              {#if displayMode === "device"}
                <div class="grid grid-cols-1 sm:grid-cols-12 gap-3 items-end">
                  <div class="sm:col-span-8">
                    <label for="net-device-model" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                      {$_("network.deviceModel")}
                    </label>
                    <select
                      id="net-device-model"
                      bind:value={deviceModelId}
                      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
                    >
                      <option value="">{$_("network.deviceModelAuto")}</option>
                      {#each deviceCatalog as m (m.id)}
                        <option value={m.id}>
                          {m.source === "user" ? `[${$_("network.customTag")}] ` : ""}{m.vendor ? `${m.vendor} ` : ""}{m.model}
                        </option>
                      {/each}
                    </select>
                  </div>
                  <div class="sm:col-span-4">
                    <label for="net-image-width" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                      {$_("network.panelWidth")} (px)
                    </label>
                    <input
                      id="net-image-width"
                      type="number"
                      min={240}
                      max={1200}
                      step={20}
                      bind:value={imageWidth}
                      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
                    />
                  </div>
                </div>

                <div class="flex flex-wrap items-center gap-2 pt-1">
                  {#if network?.id || network?.ID}
                    <button
                      type="button"
                      onclick={handleDetectDeviceModel}
                      disabled={detectingModel}
                      class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-cyan-50 dark:bg-cyan-950/60 hover:bg-cyan-100 dark:hover:bg-cyan-900/60 border border-cyan-300 dark:border-cyan-800/50 text-cyan-700 dark:text-cyan-300 text-[11px] font-semibold transition-colors cursor-pointer disabled:opacity-50"
                    >
                      <Sparkles class="w-3.5 h-3.5 {detectingModel ? 'animate-spin' : ''}" />
                      {detectingModel ? $_("network.detecting") : $_("network.detectModel")}
                    </button>
                  {/if}
                  <button
                    type="button"
                    onclick={onCreateCustomModel}
                    class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px] font-semibold transition-colors cursor-pointer"
                  >
                    <Plus class="w-3.5 h-3.5" />
                    {$_("network.customModelNew")}
                  </button>
                  {#if selectedModel && selectedModel.source === "user"}
                    <button
                      type="button"
                      onclick={onEditCustomModel}
                      class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-indigo-300 dark:border-indigo-700 bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-300 hover:bg-indigo-100 dark:hover:bg-indigo-900/50 text-[11px] font-semibold transition-colors cursor-pointer"
                    >
                      <Pencil class="w-3.5 h-3.5" />
                      {$_("network.customModelEdit")}
                    </button>
                  {/if}
                </div>

                {#if detectMsg}
                  <div class="text-[11px] text-cyan-700 dark:text-cyan-300 bg-cyan-500/10 border border-cyan-500/20 rounded-lg px-3 py-1.5">
                    {detectMsg}
                  </div>
                {/if}
              {/if}
            </div>

            <!-- Section 2: Web URLs (Shared with NodeDialog) -->
            <WebUrlListEditor bind:urlList idPrefix="network" />

            <!-- Section 3: Port Preview -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-3">
              <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <Server class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                  {$_("network.portsTitle")} ({ports.length} {$_("network.portsUnit")})
                </h3>
                {#if (network?.id || network?.ID) && !unmanaged && enableSnmp}
                  <button
                    type="button"
                    onclick={handleRefreshPorts}
                    disabled={refreshingPorts}
                    class="flex items-center gap-1.5 px-2.5 py-1 bg-cyan-50 dark:bg-cyan-950/60 hover:bg-cyan-100 dark:hover:bg-cyan-900/60 border border-cyan-300 dark:border-cyan-800/50 text-cyan-700 dark:text-cyan-300 rounded-lg text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-50"
                  >
                    <RotateCw class="w-3.5 h-3.5 {refreshingPorts ? 'animate-spin' : ''}" />
                    <span>{refreshingPorts ? $_("network.refreshing") : $_("network.refreshPorts")}</span>
                  </button>
                {/if}
              </div>

              <div class="max-h-52 overflow-y-auto rounded-xl border border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-950/60 p-3">
                {#if ports.length === 0}
                  <div class="py-6 text-center text-xs text-slate-400">
                    {#if network?.id || network?.ID}
                      ポートが未登録です。「{$_("network.refreshPorts")}」を実行してください。
                    {:else}
                      {$_("network.autoFetchHint")}
                    {/if}
                  </div>
                {:else}
                  <div class="grid grid-cols-3 sm:grid-cols-4 md:grid-cols-6 gap-2">
                    {#each ports as p}
                      <div class="flex flex-col items-center rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/90 p-2 text-center shadow-xs">
                        <div
                          class="h-2 w-2 rounded-full mb-1 {p.state === 'up'
                            ? 'bg-emerald-500 shadow-sm shadow-emerald-500/50'
                            : p.state === 'down'
                              ? 'bg-rose-500 shadow-sm shadow-rose-500/50'
                              : 'bg-slate-400 dark:bg-slate-600'}"
                          title="State: {p.state || 'unknown'}"
                        ></div>
                        <span class="text-[10px] font-mono text-cyan-700 dark:text-cyan-300 font-bold truncate max-w-full" title={p.name}>
                          {p.name}
                        </span>
                      </div>
                    {/each}
                  </div>
                {/if}
              </div>
            </div>
          </div>

          <!-- RIGHT COLUMN: Protocols (SNMP, SSH, gNMI) -->
          <div class="space-y-5">
            {#if !unmanaged}
              <!-- SNMP Card -->
              <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
                <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
                  <div class="flex items-center gap-2">
                    <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                      <Shield class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                      {$_("network.snmpTitle")}
                    </h3>
                    {#if enableSnmp}
                      {#if lldp}
                        <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
                          {$_("network.lldpSupport")}
                        </span>
                      {:else}
                        <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold bg-slate-500/10 text-slate-400 border border-slate-500/20">
                          {$_("network.lldpNotSupport")}
                        </span>
                      {/if}
                    {/if}
                  </div>
                  <div class="flex items-center gap-2">
                    <span class="text-[11px] font-medium {enableSnmp ? 'text-cyan-500 dark:text-cyan-400' : 'text-slate-400'}">
                      {enableSnmp ? $_("common.enabled") : $_("common.disabled")}
                    </span>
                    <button
                      type="button"
                      role="switch"
                      aria-checked={enableSnmp}
                      aria-label="Toggle SNMP"
                      onclick={() => (enableSnmp = !enableSnmp)}
                      class="relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none {enableSnmp ? 'bg-cyan-500' : 'bg-slate-300 dark:bg-slate-700'}"
                    >
                      <span
                        class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow-md ring-0 transition duration-200 ease-in-out {enableSnmp ? 'translate-x-4' : 'translate-x-0'}"
                      ></span>
                    </button>
                  </div>
                </div>

                {#if enableSnmp}
                  <SnmpConfigFields
                    bind:snmpMode
                    bind:community
                    bind:snmpPort
                    bind:snmpUser
                    bind:snmpPassword
                    idPrefix="network"
                  />
                {/if}
              </div>
            {/if}

            <!-- SSH Card -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
              <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <Terminal class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                  SSH
                </h3>
                <div class="flex items-center gap-2">
                  <span class="text-[11px] font-medium {enableSsh ? 'text-cyan-500 dark:text-cyan-400' : 'text-slate-400'}">
                    {enableSsh ? $_("common.enabled") : $_("common.disabled")}
                  </span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={enableSsh}
                    aria-label="Toggle SSH"
                    onclick={() => (enableSsh = !enableSsh)}
                    class="relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none {enableSsh ? 'bg-cyan-500' : 'bg-slate-300 dark:bg-slate-700'}"
                  >
                    <span
                      class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow-md ring-0 transition duration-200 ease-in-out {enableSsh ? 'translate-x-4' : 'translate-x-0'}"
                    ></span>
                  </button>
                </div>
              </div>

              {#if enableSsh}
                <SshConfigFields
                  bind:sshAuthMode
                  bind:sshUser
                  bind:sshPassword
                  bind:credentialId
                  bind:publicKey
                  {credentialsList}
                  idPrefix="network"
                />
              {/if}
            </div>

            <!-- gNMI Card -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
              <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <Network class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                  gNMI
                </h3>
                <div class="flex items-center gap-2">
                  <span class="text-[11px] font-medium {enableGnmi ? 'text-cyan-500 dark:text-cyan-400' : 'text-slate-400'}">
                    {enableGnmi ? $_("common.enabled") : $_("common.disabled")}
                  </span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={enableGnmi}
                    aria-label="Toggle gNMI"
                    onclick={() => (enableGnmi = !enableGnmi)}
                    class="relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none {enableGnmi ? 'bg-cyan-500' : 'bg-slate-300 dark:bg-slate-700'}"
                  >
                    <span
                      class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow-md ring-0 transition duration-200 ease-in-out {enableGnmi ? 'translate-x-4' : 'translate-x-0'}"
                    ></span>
                  </button>
                </div>
              </div>

              {#if enableGnmi}
                <GnmiConfigFields
                  bind:gnmiPort
                  bind:gnmiEncoding
                  bind:gnmiUser
                  bind:gnmiPassword
                  idPrefix="network"
                />
              {/if}
            </div>
          </div>
        </div>
      </div>

      <!-- Modal Footer -->
      <div class="flex items-center justify-end gap-3 border-t border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-3.5 shrink-0">
        <button
          type="button"
          data-testid="network-btn-cancel"
          disabled={isSubmitting}
          onclick={() => (show = false)}
          class="px-4 py-2 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 border border-slate-300 dark:border-slate-800 rounded-xl text-xs font-medium text-slate-700 dark:text-slate-300 disabled:opacity-50 disabled:cursor-not-allowed transition-colors cursor-pointer"
        >
          {$_("common.cancel")}
        </button>
        <button
          type="button"
          data-testid="network-btn-save"
          disabled={isSubmitting}
          onclick={handleSave}
          class="px-5 py-2.5 bg-gradient-to-r from-cyan-600 to-emerald-600 hover:from-cyan-500 hover:to-emerald-500 text-white rounded-xl text-xs font-bold shadow-lg shadow-cyan-600/30 flex items-center gap-2 transition-all cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
        >
          <Save class="w-4 h-4" />
          <span>{isSubmitting ? $_("common.saving") : $_("common.save")}</span>
        </button>
      </div>
    </div>
  </div>
{/if}

<DeviceCalibrationModal
  bind:show={showCalibration}
  deviceDef={editingCustomModel}
  networkPorts={ports}
  onSaved={onCalibrationSaved}
/>
