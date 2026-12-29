<script lang="ts">
  import { untrack } from "svelte";
  import {
    getMdiIconList,
    getImageIconList,
    getIconImage,
    getIconCode,
    normalizeIconValue,
  } from "../common";
  import { saveNode, fetchCredentials, type NodeEnt, type CredentialEnt } from "../api";
  import { checkNodePos } from "../map/map";
  import { X, Save, Cpu, Shield, Key, Network, Eye, EyeOff, Terminal } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { formatPermissionError } from "../stores/authStore.svelte";
  import WebUrlListEditor from "./shared/WebUrlListEditor.svelte";
  import SnmpConfigFields from "./shared/SnmpConfigFields.svelte";
  import SshConfigFields from "./shared/SshConfigFields.svelte";
  import GnmiConfigFields from "./shared/GnmiConfigFields.svelte";

  let {
    show = $bindable(false),
    node = $bindable<NodeEnt | null>(null),
    onSave = () => {},
  }: {
    show: boolean;
    node: NodeEnt | null;
    onSave?: (saved: NodeEnt) => void;
  } = $props();

  // Basic Info
  let name = $state("");
  let ip = $state("");
  let mac = $state("");
  let descr = $state("");
  let groupsText = $state("");
  let icon = $state("desktop");
  let image = $state("");
  let addrMode = $state("ip");
  let autoAck = $state(false);

  // URLs (Multiple list editor)
  let urlList = $state<string[]>([""]);

  // General Credentials (EST / SCEP / TWSNMP, etc.)
  let user = $state("");
  let password = $state("");
  let showPassword = $state(false);

  // SNMP
  let enableSnmp = $state(false);
  let snmpMode = $state("v2c");
  let community = $state("public");
  let snmpPort = $state(161);
  let snmpUser = $state("");
  let snmpPassword = $state("");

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

  let saveError = $state("");
  let isSubmitting = $state(false);

  $effect(() => {
    if (show) {
      untrack(() => {
        saveError = "";
        isSubmitting = false;
        showPassword = false;
        fetchCredentials()
          .then((list) => {
            credentialsList = list;
          })
          .catch(() => {});

        if (node && (node.id || (node as any).ID)) {
          name = node.name || (node as any).Name || "";
          ip = node.ip || (node as any).IP || "";
          mac = node.mac || (node as any).MAC || "";
          descr = node.descr || (node as any).Descr || "";
          const rawGroups = (node as any).Groups || (node as any).groups || [];
          groupsText = Array.isArray(rawGroups) ? rawGroups.join(", ") : "";
          icon = normalizeIconValue(node.icon || (node as any).Icon || "desktop");
          image = node.image || (node as any).Image || "";
          addrMode = (node as any).addr_mode || (node as any).AddrMode || "ip";
          autoAck = (node as any).auto_ack ?? (node as any).AutoAck ?? false;

          // Parse URLs
          const rawUrl = (node as any).url || (node as any).URL || "";
          const parsed = rawUrl
            ? rawUrl
                .split(/[,;\n]/)
                .map((u: string) => u.trim())
                .filter((u: string) => u.length > 0)
            : [];
          urlList = parsed.length > 0 ? parsed : [""];

          // General Credentials
          user = (node as any).user || (node as any).User || "";
          password = (node as any).password || (node as any).Password || "";

          // SNMP
          const rawSnmpMode = (node as any).snmp_mode || (node as any).SnmpMode;
          const rawCommunity = (node as any).community || (node as any).Community;
          const rawSnmpUser = (node as any).snmp_user || (node as any).SnmpUser || "";
          const rawSnmpPassword = (node as any).snmp_password || (node as any).SnmpPassword || "";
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
          snmpPort = Number((node as any).snmp_port || (node as any).SnmpPort || 161);
          // Legacy fallback for unmigrated SNMPv3 nodes
          snmpUser = rawSnmpUser || (isV3 ? user : "");
          snmpPassword = rawSnmpPassword || (isV3 && !rawSnmpUser ? password : "");

          // SSH
          sshUser = (node as any).ssh_user || (node as any).SSHUser || "";
          const rawSshPassword = (node as any).ssh_password || (node as any).SSHPassword || "";
          const rawSshAuthMode = ((node as any).ssh_auth_mode || (node as any).SSHAuthMode || "").toLowerCase();
          publicKey = (node as any).public_key || (node as any).PublicKey || "";
          credentialId = (node as any).CredentialID || (node as any).credential_id || "";
          if (rawSshAuthMode === "profile" || rawSshAuthMode === "custom") {
            sshAuthMode = rawSshAuthMode;
          } else if (credentialId) {
            sshAuthMode = "profile";
          } else {
            sshAuthMode = "custom";
          }
          sshPassword =
            rawSshPassword || (!rawSshAuthMode && sshAuthMode === "custom" && sshUser ? password : "");
          enableSsh = !!(sshUser || sshPassword || publicKey || credentialId || rawSshAuthMode);

          // gNMI
          gnmiPort = (node as any).gnmi_port || (node as any).GNMIPort || "57400";
          gnmiEncoding = (node as any).gnmi_encoding || (node as any).GNMIEncoding || "json_ietf";
          gnmiUser = (node as any).gnmi_user || (node as any).GNMIUser || "";
          gnmiPassword = (node as any).gnmi_password || (node as any).GNMIPassword || "";
          enableGnmi = !!(
            gnmiUser ||
            gnmiPassword ||
            ((node as any).gnmi_port && (node as any).gnmi_port !== "57400")
          );
        } else {
          const rawName = node?.name || (node as any)?.Name || "";
          if (rawName && rawName !== "新規ノード" && rawName !== "New Node") {
            name = rawName;
          } else {
            name = $_("node.defaultName");
          }
          ip = node?.ip || (node as any)?.IP || "";
          mac = node?.mac || (node as any)?.MAC || "";
          descr = node?.descr || (node as any)?.Descr || "";
          groupsText = "";
          icon = normalizeIconValue(node?.icon || (node as any)?.Icon || "desktop");
          image = node?.image || (node as any)?.Image || "";
          addrMode = (node as any)?.addr_mode || (node as any)?.AddrMode || "ip";
          autoAck = (node as any)?.auto_ack ?? (node as any)?.AutoAck ?? false;
          urlList = [""];

          user = "";
          password = "";

          enableSnmp = false;
          snmpMode = "v2c";
          community = "public";
          snmpPort = 161;
          snmpUser = "";
          snmpPassword = "";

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

  const handleSave = async () => {
    if (isSubmitting) return;
    if (!name || (!ip && addrMode !== "host")) {
      saveError = $_("node.saveError");
      return;
    }

    const finalUrl = urlList
      .map((u) => u.trim())
      .filter((u) => u.length > 0)
      .join(",");

    const isSnmpV3 = snmpMode.toLowerCase().startsWith("v3");
    const n: any = {
      ...(node || { id: "", state: "unknown" }),
      name,
      ip,
      mac,
      descr,
      Groups: groupsText
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean),
      icon,
      Icon: icon,
      image,
      Image: image,
      addr_mode: addrMode,
      auto_ack: autoAck,
      url: finalUrl,
      snmp_mode: enableSnmp ? snmpMode : "none",
      community: enableSnmp && !isSnmpV3 ? community : "",
      snmp_user: enableSnmp && isSnmpV3 ? snmpUser : "",
      snmp_password: enableSnmp && isSnmpV3 ? snmpPassword : "",
      snmp_port: enableSnmp ? Number(snmpPort) || 161 : 0,
      user,
      password,
      ssh_auth_mode: enableSsh ? sshAuthMode : "",
      ssh_user: enableSsh && sshAuthMode === "custom" ? sshUser : "",
      ssh_password: enableSsh && sshAuthMode === "custom" ? sshPassword : "",
      CredentialID: enableSsh && sshAuthMode === "profile" ? credentialId : "",
      credential_id: enableSsh && sshAuthMode === "profile" ? credentialId : "",
      public_key: enableSsh ? publicKey : "",
      gnmi_port: enableGnmi ? gnmiPort : "",
      gnmi_encoding: enableGnmi ? gnmiEncoding : "",
      gnmi_user: enableGnmi ? gnmiUser : "",
      gnmi_password: enableGnmi ? gnmiPassword : "",
      x: typeof node?.x === "number" && node.x > 0 ? node.x : 320,
      y: typeof node?.y === "number" && node.y > 0 ? node.y : 200,
    };
    checkNodePos(n);

    isSubmitting = true;
    saveError = "";
    try {
      const saved = await saveNode(n);
      onSave(saved);
      show = false;
    } catch (e: any) {
      saveError = $_("node.saveError") + ": " + formatPermissionError(e);
    } finally {
      isSubmitting = false;
    }
  };
</script>

{#if show}
  <div
    data-testid="node-dialog"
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
            <Cpu class="h-5 w-5" />
          </div>
          <div>
            <h2 class="text-base font-bold text-slate-900 dark:text-slate-100">
              {node?.id ? $_("node.editTitle") : $_("node.createTitle")}
            </h2>
            <p class="text-[11px] text-slate-400">{$_("app.subtitle")}</p>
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

      <!-- Modal Body (2-Column Grid) -->
      <div class="flex-1 overflow-y-auto p-6 bg-slate-50/60 dark:bg-slate-900/40 text-xs">
        {#if saveError}
          <div class="flex items-center gap-2 rounded-xl border border-rose-800/40 bg-rose-950/40 p-3.5 text-xs font-medium text-rose-300 shadow-sm mb-5">
            <X class="h-4 w-4 text-rose-400 shrink-0" />
            <span>{saveError}</span>
          </div>
        {/if}

        <div class="grid grid-cols-1 lg:grid-cols-2 gap-6 items-start">
          <!-- LEFT COLUMN: Basic Information & Web URLs -->
          <div class="space-y-5">
            <!-- Section 1: Basic Information -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
              <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2 border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <Network class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                {$_("node.tabBasic")}
              </h3>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label for="node-name" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.name")} <span class="text-rose-500">*</span>
                  </label>
                  <input
                    id="node-name"
                    data-testid="node-input-name"
                    type="text"
                    bind:value={name}
                    placeholder=""
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div>
                  <label for="node-ip" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.ip")} {#if addrMode !== "host"}<span class="text-rose-500">*</span>{/if}
                  </label>
                  <input
                    id="node-ip"
                    data-testid="node-input-ip"
                    type="text"
                    bind:value={ip}
                    placeholder={addrMode === "host" ? $_("node.ipHostPlaceholder") : ""}
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div>
                  <label for="node-mac" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.mac")}
                  </label>
                  <input
                    id="node-mac"
                    type="text"
                    bind:value={mac}
                    placeholder=""
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div>
                  <label for="node-addr-mode" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.addrMode")}
                  </label>
                  <select
                    id="node-addr-mode"
                    bind:value={addrMode}
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                  >
                    <option value="ip">{$_("node.addrModeIp")}</option>
                    <option value="mac">{$_("node.addrModeMac")}</option>
                    <option value="host">{$_("node.addrModeHost")}</option>
                  </select>
                </div>

                <div>
                  <label for="node-icon" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.icon")}
                  </label>
                  <div class="flex items-center gap-2">
                    <div class="w-9 h-9 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 flex items-center justify-center shrink-0 overflow-hidden shadow-inner">
                      <span class="text-xl text-cyan-500 dark:text-cyan-400" style="font-family: 'Material Design Icons'">
                        {getIconCode(icon)}
                      </span>
                    </div>
                    <select
                      id="node-icon"
                      bind:value={icon}
                      class="flex-1 min-w-0 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                    >
                      {#each getMdiIconList() as ic}
                        <option value={ic.value}>{$_("icons." + ic.value, { default: ic.name })}</option>
                      {/each}
                    </select>
                  </div>
                </div>

                <div>
                  <label for="node-image" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.image")}
                  </label>
                  <div class="flex items-center gap-2">
                    <div class="w-9 h-9 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 flex items-center justify-center shrink-0 overflow-hidden shadow-inner p-1">
                      {#if image && getIconImage(image)}
                        <img src={getIconImage(image)} class="max-w-[28px] max-h-[28px] object-contain" alt="" />
                      {:else}
                        <span class="text-[10px] text-slate-400 font-mono">-</span>
                      {/if}
                    </div>
                    <select
                      id="node-image"
                      bind:value={image}
                      class="flex-1 min-w-0 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                    >
                      <option value="">{$_("node.imageNone")}</option>
                      {#each getImageIconList() as imgIc}
                        <option value={imgIc.name || imgIc.value}>{imgIc.name}</option>
                      {/each}
                    </select>
                  </div>
                </div>

                <div class="sm:col-span-2">
                  <label for="node-descr" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.descr")}
                  </label>
                  <input
                    id="node-descr"
                    type="text"
                    bind:value={descr}
                    placeholder=""
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div class="sm:col-span-2">
                  <label for="node-groups" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.groups")}
                  </label>
                  <input
                    id="node-groups"
                    type="text"
                    bind:value={groupsText}
                    placeholder="core, site:tokyo, wifi-ap"
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div class="sm:col-span-2 pt-1">
                  <label class="flex items-center gap-2.5 cursor-pointer">
                    <input
                      type="checkbox"
                      bind:checked={autoAck}
                      class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-cyan-500 focus:ring-cyan-500/20"
                    />
                    <span class="text-xs text-slate-700 dark:text-slate-300 font-medium">{$_("node.autoAck")}</span>
                  </label>
                </div>
              </div>
            </div>

            <!-- Section 2: Web URLs (Multiple list editor) -->
            <WebUrlListEditor bind:urlList idPrefix="node" />

            <!-- Section 3: General Credentials (EST / SCEP / TWSNMP, etc.) -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-3">
              <div class="border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <Key class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                  {$_("node.tabCredentials")}
                </h3>
                <p class="text-[11px] text-slate-400 mt-1">{$_("node.credentialsDesc")}</p>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-1">
                <div>
                  <label for="node-user" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.generalUser")}
                  </label>
                  <input
                    id="node-user"
                    type="text"
                    bind:value={user}
                    autocomplete="username"
                    placeholder=""
                    class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                  />
                </div>

                <div>
                  <label for="node-pass" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
                    {$_("node.generalPassword")}
                  </label>
                  <div class="relative">
                    <input
                      id="node-pass"
                      type={showPassword ? "text" : "password"}
                      bind:value={password}
                      autocomplete="current-password"
                      placeholder=""
                      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 pl-3.5 pr-10 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                    />
                    <button
                      type="button"
                      onclick={() => (showPassword = !showPassword)}
                      class="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-slate-200 cursor-pointer"
                    >
                      {#if showPassword}
                        <EyeOff class="w-3.5 h-3.5" />
                      {:else}
                        <Eye class="w-3.5 h-3.5" />
                      {/if}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- RIGHT COLUMN: Protocols (SNMP, SSH, gNMI) -->
          <div class="space-y-5">
            <!-- SNMP Card -->
            <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
              <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
                <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <Shield class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
                  SNMP
                </h3>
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
                  idPrefix="node"
                />
              {/if}
            </div>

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
                  idPrefix="node"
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
                  idPrefix="node"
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
          data-testid="node-btn-cancel"
          disabled={isSubmitting}
          onclick={() => (show = false)}
          class="px-4 py-2 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 border border-slate-300 dark:border-slate-800 rounded-xl text-xs font-medium text-slate-700 dark:text-slate-300 disabled:opacity-50 disabled:cursor-not-allowed transition-colors cursor-pointer"
        >
          {$_("common.cancel")}
        </button>
        <button
          type="button"
          data-testid="node-btn-save"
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
