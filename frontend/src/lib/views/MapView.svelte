<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { authStore } from "../stores/authStore.svelte";
  import {
    initMAP,
    updateMAP,
    resetMap,
    zoom,
    horizontal,
    vertical,
    circle,
    grid,
    getNodeBounds,
    getMapSize,
    getShowNodeInfo,
    setShowNodeInfo,
    getEditDrawItems,
    setEditDrawItems,
    isMapInteracting,
    getMapMutationGen,
    setMapLayerFilter,
  } from "../map/map";
  import NodeDialog from "../components/NodeDialog.svelte";
  import NetworkDialog from "../components/NetworkDialog.svelte";
  import DrawItemDialog from "../components/DrawItemDialog.svelte";
  import LineDialog from "../components/LineDialog.svelte";
  import NetworkLinesDialog from "../components/NetworkLinesDialog.svelte";
  import FindNeighborDialog from "../components/FindNeighborDialog.svelte";
  import DiscoverDialog from "../components/DiscoverDialog.svelte";
  import NodeDetailModal from "../components/NodeDetailModal.svelte";
  import PingDialog from "../components/PingDialog.svelte";
  import MIBBrowserDialog from "../components/MIBBrowserDialog.svelte";
  import GNMIToolDialog from "../components/GNMIToolDialog.svelte";
  import NetworkReportDialog from "../components/NetworkReportDialog.svelte";
  import PollingDialog from "../components/PollingDialog.svelte";
  import PollingTemplateDialog from "../components/PollingTemplateDialog.svelte";
  import GridDialog from "../components/GridDialog.svelte";
  import PollingDetailModal from "../components/PollingDetailModal.svelte";
  import CorrelationModal from "../components/CorrelationModal.svelte";
  import { showConfirm } from "../stores/modalStore";
  import {
    fetchNodes,
    fetchLines,
    fetchNetworks,
    fetchDrawItems,
    fetchEventLogs,
    fetchPollings,
    fetchCustomIcons,
    deleteNode,
    deletePolling,
    formatLineDisplayInfo,
    saveNode,
    deleteNetwork,
    checkNetwork,
    deleteDrawItem,
    copyDrawItem,
    deleteLine,
    approveLine,
    rejectLine,
    checkAllPollings,
    checkNodePollings,
    sendWol,
    applyAutoLayout,
    undoAutoLayout,
    checkUndoAutoLayout,
    type NodeEnt,
    type LineEnt,
    type NetworkEnt,
    type DrawItemEnt,
    type EventLogEnt,
    type PollingEnt,
  } from "../api";
  import { getStateColor, getStatusBadgeClass, getStateLabel, setCustomIcons } from "../common";
  import { _ } from "svelte-i18n";
  import {
    ZoomIn,
    ZoomOut,
    RefreshCw,
    Plus,
    Palette,
    Activity,
    Edit3,
    Pencil,
    Copy,
    Trash2,
    Info,
    Calendar,
    CheckCircle2,
    RotateCcw,
    AlignCenterHorizontal,
    AlignCenterVertical,
    CircleDot,
    Compass,
    Network,
    ChevronRight,
    Grid,
    FolderTree,
    Check,
    Sparkles,
    Layers,
    X,
    FileText,
    Eye,
    Radio,
    Power,
    ExternalLink,
    Unlink,
    GitCompareArrows,
  } from "@lucide/svelte";

  let nodes = $state<NodeEnt[]>([]);
  let lines = $state<LineEnt[]>([]);
  let networks = $state<NetworkEnt[]>([]);
  let drawItems = $state<DrawItemEnt[]>([]);
  let eventLogs = $state<EventLogEnt[]>([]);
  let pollings = $state<PollingEnt[]>([]);

  // Dialog controls
  let showNodeDialog = $state(false);
  let selectedNode = $state<NodeEnt | null>(null);

  let showNetworkDialog = $state(false);
  let selectedNetwork = $state<any>(null);

  let showDrawItemDialog = $state(false);
  let selectedDrawItem = $state<DrawItemEnt | null>(null);

  let showLineDialog = $state(false);
  let selectedLine = $state<LineEnt | null>(null);

  let showNetworkLinesDialog = $state(false);
  let targetHubNetwork = $state<NetworkEnt | null>(null);

  let showFindNeighborDialog = $state(false);
  let findNeighborTargetId = $state("");

  let showDiscoverDialog = $state(false);

  let showNodeDetailModal = $state(false);
  let detailNode = $state<NodeEnt | null>(null);
  let showNetworkReport = $state(false);
  let showPingDialog = $state(false);
  let showMIBBrowserDialog = $state(false);
  let showGNMIToolDialog = $state(false);
  let showPollingDialog = $state(false);
  let showTemplateDialog = $state(false);
  let templateNodeId = $state("");
  let selectedPolling = $state<PollingEnt | null>(null);

  // Context menu state
  let showContextMenu = $state(false);
  let contextX = $state(0);
  let contextY = $state(0);
  let contextMapX = $state(0);
  let contextMapY = $state(0);
  let contextTargetNode = $state("");
  let contextTargetNet = $state("");
  let contextTargetItem = $state("");
  let contextTargetLine = $state<LineEnt | null>(null);

  // Line hover tooltip state
  let hoveredLine = $state<LineEnt | null>(null);
  let hoverX = $state(0);
  let hoverY = $state(0);

  // Polling detail & correlation modals from line context menu
  let showPollingDetailModal = $state(false);
  let detailPolling = $state<PollingEnt | null>(null);
  let detailPollingNode = $state<NodeEnt | null>(null);
  let showCorrelationModal = $state(false);
  let corrPollingID1 = $state("");
  let corrPollingID2 = $state("");

  // Grid dialog
  let showGridDialog = $state(false);

  // Auto layout & undo toast state
  let hasUndo = $state(false);
  let showToast = $state(false);
  let toastMessage = $state("");
  let toastTimer: any = null;
  let showAutoLayoutSubmenu = $state(false);
  let activeLayer = $state("all");

  const handleLayerChange = (layer: string) => {
    activeLayer = layer;
    setMapLayerFilter(layer);
  };

  // Edit mode & node info state
  let editDrawItems = $state(false);
  let showNodeInfo = $state(false);

  // Multi-node format menu state
  let showFormatMenu = $state(false);
  let formatNodesList = $state<string[]>([]);
  let formatPosX = $state(0);
  let formatPosY = $state(0);

  let refreshTimer: any = null;
  let refreshCount = 0;
  let isDestroyed = false;
  let isReloading = false;
  let pendingReload = false;

  const hasOpenEditDialog = (): boolean =>
    showNodeDialog ||
    showNetworkDialog ||
    showDrawItemDialog ||
    showLineDialog ||
    showNetworkLinesDialog ||
    showFindNeighborDialog ||
    showDiscoverDialog ||
    showGridDialog ||
    showPollingDialog ||
    showTemplateDialog ||
    showContextMenu;

  const scheduleNextRefresh = (overrideDelayMs?: number) => {
    if (isDestroyed) return;
    if (refreshTimer) {
      clearTimeout(refreshTimer);
      refreshTimer = null;
    }
    let t = 10;
    if (refreshCount > 6) {
      t = 60;
    } else if (refreshCount === 0) {
      t = 2;
    }
    const delayMs = overrideDelayMs ?? t * 1000;
    refreshTimer = setTimeout(() => {
      void refreshMap();
    }, delayMs);
  };

  const refreshMap = async () => {
    if (isDestroyed) return;
    if (isMapInteracting() || hasOpenEditDialog()) {
      scheduleNextRefresh(2000);
      return;
    }
    if (isReloading) {
      pendingReload = true;
      scheduleNextRefresh();
      return;
    }
    isReloading = true;
    refreshCount++;
    const startGen = getMapMutationGen();
    try {
      const [el, pl, n, l, di, net] = await Promise.all([
        fetchEventLogs({ limit: 100 }),
        fetchPollings(),
        fetchNodes(),
        fetchLines(),
        fetchDrawItems(),
        fetchNetworks(),
      ]);
      if (isDestroyed || startGen !== getMapMutationGen() || isMapInteracting()) {
        return;
      }
      eventLogs = el;
      pollings = pl;
      nodes = n;
      lines = l;
      drawItems = di;
      networks = net;
      const cur = detailNode;
      if (cur) {
        const curId = cur.id || (cur as any).ID;
        const updated = n.find(
          (item) => (item.id || (item as any).ID) === curId
        );
        if (updated) {
          detailNode = updated;
        }
      }
      await updateMAP({
        nodes: n,
        lines: l,
        drawItems: di,
        networks: net,
        skipStatic: true,
      });
    } catch (e) {
      console.error("Polling error:", e);
    } finally {
      isReloading = false;
      if (pendingReload) {
        pendingReload = false;
        void reloadAllData();
      }
      scheduleNextRefresh();
    }
  };

  const reloadAllData = async () => {
    if (isReloading) {
      pendingReload = true;
      return;
    }
    isReloading = true;
    try {
      const [n, l, net, di, el, pl, icons] = await Promise.all([
        fetchNodes(),
        fetchLines(),
        fetchNetworks(),
        fetchDrawItems(),
        fetchEventLogs({ limit: 100 }),
        fetchPollings(),
        fetchCustomIcons().catch(() => []),
      ]);
      nodes = n;
      lines = l;
      networks = net;
      drawItems = di;
      eventLogs = el;
      pollings = pl;
      if (icons && icons.length > 0) {
        setCustomIcons(icons);
      }
      await updateMAP({
        nodes: n,
        lines: l,
        networks: net,
        drawItems: di,
        customIcons: icons,
      });
    } catch (e) {
      console.error("Failed to load map data:", e);
    } finally {
      isReloading = false;
      if (pendingReload) {
        pendingReload = false;
        void reloadAllData();
      }
    }
  };

  const onReloadMapEvent = () => {
    reloadAllData();
  };

  onMount(async () => {
    window.addEventListener("twsnmp:reload-map", onReloadMapEvent);
    const canvasDiv = document.getElementById("p5-map-canvas");
    if (canvasDiv) {
      await initMAP(canvasDiv, (ev: any) => {
        if (ev?.type === "lineHover" || ev?.Cmd === "lineHover") {
          hoveredLine = ev.line || null;
          if (ev.line) {
            hoverX = Math.min((ev.x ?? 0) + 14, window.innerWidth - 280);
            hoverY = Math.min((ev.y ?? 0) + 14, window.innerHeight - 160);
          }
          return;
        }
        if (ev?.type === "contextmenu" || ev?.Cmd === "contextMenu") {
          hoveredLine = null;
          contextX = Math.max(8, Math.min(ev.x, window.innerWidth - 200));
          contextY = Math.max(8, Math.min(ev.y, window.innerHeight - 480));
          contextMapX = ev.mapX ?? 300;
          contextMapY = ev.mapY ?? 200;
          contextTargetNode = ev.nodeId || ev.Node || "";
          contextTargetNet = ev.networkId || ev.Network || "";
          contextTargetItem = ev.itemId || ev.DrawItem || "";
          contextTargetLine = ev.Cmd === "lineContextMenu" ? (ev.line || null) : null;
          if (authStore.isReadonly && contextTargetItem) {
            return;
          }
          showFormatMenu = false;
          showAutoLayoutSubmenu = false;
          editDrawItems = getEditDrawItems();
          showNodeInfo = getShowNodeInfo();
          if (!authStore.isReadonly) {
            checkUndoAutoLayout()
              .then((res) => {
                hasUndo = res.hasUndo;
              })
              .catch(() => {});
          }
          showContextMenu = true;
        } else if (ev?.type === "formatNodes" || ev?.Cmd === "formatNodes") {
          if (authStore.isReadonly) return;
          formatNodesList = ev.Nodes || [];
          formatPosX = Math.min(ev.x, window.innerWidth - 200);
          formatPosY = Math.min(ev.y, window.innerHeight - 220);
          showContextMenu = false;
          showAutoLayoutSubmenu = false;
          showFormatMenu = true;
        } else if (ev?.type === "dblclick") {
          if (ev.nodeId) {
            const n = nodes.find((item) => (item.id || item.ID) === ev.nodeId);
            if (n) {
              detailNode = n;
              showNodeDetailModal = true;
            }
          } else if (ev.networkId) {
            const net = networks.find((item) => (item.id || item.ID) === ev.networkId);
            if (net) {
              contextTargetNet = ev.networkId;
              showNetworkReport = true;
            }
          } else if (ev.itemId && !authStore.isReadonly) {
            const it = drawItems.find((item) => (item.id || item.ID) === ev.itemId);
            if (it) {
              selectedDrawItem = { ...it };
              showDrawItemDialog = true;
            }
          } else if (ev.Cmd === "lineDoubleClicked" && ev.line && !authStore.isReadonly) {
            selectedLine = { ...ev.line };
            showLineDialog = true;
          }
        } else if (ev?.Cmd === "deleteNodes" && ev.Param) {
          (async () => {
            for (const id of ev.Param) {
              await deleteNode(id).catch(console.error);
            }
            await reloadAllData();
          })();
        } else if (ev?.Cmd === "deleteDrawItems" && ev.Param) {
          (async () => {
            for (const id of ev.Param) {
              await deleteDrawItem(id).catch(console.error);
            }
            await reloadAllData();
          })();
        } else if (ev?.Cmd === "deleteNetwork" && ev.Param) {
          (async () => {
            await deleteNetwork(ev.Param).catch(console.error);
            await reloadAllData();
          })();
        } else if (ev?.type === "addLine" || ev?.Cmd === "addLine") {
          if (ev.Param && ev.Param.length === 2) {
            const id1 = ev.Param[0];
            const id2 = ev.Param[1];
            selectedLine = {
              id: "",
              node_id1: id1,
              node_id2: id2,
              polling_id1: ev.pollingId1 || "",
              polling_id2: ev.pollingId2 || "",
              state: "normal",
              width: 2,
            };
            showLineDialog = true;
          }
        }
      });
    }

    await reloadAllData();

    // Progressive backoff refresh (2s -> 10s -> 60s), skipping during drag/save/dialog
    scheduleNextRefresh();
  });

  onDestroy(() => {
    isDestroyed = true;
    window.removeEventListener("twsnmp:reload-map", onReloadMapEvent);
    if (refreshTimer) {
      clearTimeout(refreshTimer);
      refreshTimer = null;
    }
    if (toastTimer) clearTimeout(toastTimer);
    resetMap();
  });

  const showToastMessage = (msg: string) => {
    toastMessage = msg;
    showToast = true;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      showToast = false;
    }, 8000);
  };

  const handleCheckAll = async () => {
    showContextMenu = false;
    try {
      await checkAllPollings();
      showToastMessage($_('map.context.checkAllStarted') || "全てのポーリング確認を開始しました");
      await reloadAllData();
    } catch (e: any) {
      showToastMessage("Error: " + (e.message || e));
    }
  };

  const handleDiscover = () => {
    showContextMenu = false;
    showDiscoverDialog = true;
  };

  const handleRunAutoLayout = async (type: number) => {
    showContextMenu = false;
    showAutoLayoutSubmenu = false;
    try {
      const res = await applyAutoLayout(type);
      hasUndo = true;
      const typeNames: Record<number, string> = {
        1: $_('map.autoLayout.hierarchical') || "階層型",
        2: $_('map.autoLayout.cluster') || "クラスター型",
        3: $_('map.autoLayout.categorized') || "分類型",
      };
      const name = typeNames[type] || $_('map.context.autoLayout') || "自動レイアウト";
      showToastMessage(`${name}を適用しました (${res.count}ノード)`);
      await reloadAllData();
    } catch (e: any) {
      showToastMessage("Error: " + (e.message || e));
    }
  };

  const handleUndoAutoLayout = async () => {
    showContextMenu = false;
    showAutoLayoutSubmenu = false;
    try {
      await undoAutoLayout();
      hasUndo = false;
      showToastMessage($_('map.autoLayout.undone') || "自動レイアウトを元に戻しました");
      await reloadAllData();
    } catch (e: any) {
      showToastMessage("Error: " + (e.message || e));
    }
  };

  const handleOpenGridDialog = () => {
    showContextMenu = false;
    showAutoLayoutSubmenu = false;
    showGridDialog = true;
  };

  const handleGridTest = async (size: number) => {
    await grid(size, true);
  };

  const handleGridExec = async (size: number) => {
    await grid(size, false);
    await reloadAllData();
    showToastMessage(($_('map.autoLayout.grid') || "グリッド整列") + "を適用しました");
  };

  const handleToggleEditMode = () => {
    editDrawItems = !editDrawItems;
    setEditDrawItems(editDrawItems);
    showContextMenu = false;
  };

  const handleToggleNodeInfo = () => {
    showNodeInfo = !showNodeInfo;
    setShowNodeInfo(showNodeInfo);
    showContextMenu = false;
  };

  const handleOpenAddNode = () => {
    const { halfW, topH, bottomH } = getNodeBounds();
    const mapSize = getMapSize();
    const targetX = contextMapX > 0 ? contextMapX : 320;
    const targetY = contextMapY > 0 ? contextMapY : 200;
    const clampedX = Math.max(halfW, Math.min(mapSize.width - halfW, targetX));
    const clampedY = Math.max(topH, Math.min(mapSize.height - bottomH, targetY));

    selectedNode = {
      id: "",
      name: "",
      ip: "",
      mac: "",
      descr: "",
      icon: "desktop",
      state: "unknown",
      x: clampedX,
      y: clampedY,
    };
    showNodeDialog = true;
    showContextMenu = false;
  };

  const handleOpenAddNetwork = () => {
    const mapSize = getMapSize();
    const targetX = contextMapX > 0 ? contextMapX : 240;
    const targetY = contextMapY > 0 ? contextMapY : 120;
    const clampedX = Math.max(8, Math.min(mapSize.width - 420 - 8, targetX));
    const clampedY = Math.max(8, Math.min(mapSize.height - 90 - 8, targetY));

    selectedNetwork = {
      id: "",
      name: "",
      ip: "",
      x: clampedX,
      y: clampedY,
      w: 420,
      h: 90,
      h_ports: 8,
      ports: [],
    };
    showNetworkDialog = true;
    showContextMenu = false;
  };

  const handleOpenAddLine = () => {
    selectedLine = {
      id: "",
      node_id1: nodes[0]?.id || "",
      node_id2: nodes[1]?.id || (networks[0] ? `NET:${networks[0].id}` : ""),
      state: "normal",
      width: 2,
    };
    showLineDialog = true;
    showContextMenu = false;
  };

  const handleOpenAddDrawItem = () => {
    const mapSize = getMapSize();
    const targetX = contextMapX > 0 ? contextMapX : 200;
    const targetY = contextMapY > 0 ? contextMapY : 200;
    const clampedX = Math.max(8, Math.min(mapSize.width - 120 - 8, targetX));
    const clampedY = Math.max(8, Math.min(mapSize.height - 40 - 8, targetY));

    selectedDrawItem = {
      id: "",
      type: 0,
      x: clampedX,
      y: clampedY,
      w: 120,
      h: 40,
      text: "",
      color: "#06b6d4",
    };
    showDrawItemDialog = true;
    showContextMenu = false;
  };

  const handleEditTargetNode = () => {
    const n = nodes.find((item) => (item.id || item.ID) === contextTargetNode);
    if (n) {
      selectedNode = { ...n };
      showNodeDialog = true;
    }
    showContextMenu = false;
  };

  const handleShowNodeReport = () => {
    const n = nodes.find((item) => (item.id || item.ID) === contextTargetNode);
    if (n) {
      detailNode = n;
      showNodeDetailModal = true;
    }
    showContextMenu = false;
  };

  const contextTargetNodeObj = $derived.by(() => {
    if (!contextTargetNode) return null;
    return nodes.find((item) => (item.id || item.ID) === contextTargetNode) || null;
  });

  const contextNodeHasMac = $derived.by(() => {
    const mac = (contextTargetNodeObj?.mac || (contextTargetNodeObj as any)?.MAC || "").split("(", 1)[0].trim();
    return mac.length > 0;
  });

  const contextNodeUrls = $derived.by(() => {
    if (!contextTargetNodeObj) return [];
    const rawUrl = contextTargetNodeObj.url || (contextTargetNodeObj as any).URL || "";
    if (!rawUrl) return [];
    return rawUrl
      .split(/[,;\n]/)
      .map((u: string) => u.trim())
      .filter((u: string) => u.length > 0);
  });

  const handleOpenNodePing = () => {
    showPingDialog = true;
    showContextMenu = false;
  };

  const handleOpenNodeMIBBrowser = () => {
    showMIBBrowserDialog = true;
    showContextMenu = false;
  };

  const handleOpenNodeGNMITool = () => {
    showGNMIToolDialog = true;
    showContextMenu = false;
  };

  const handleAddPollingFromTool = (poll: Partial<PollingEnt>) => {
    selectedPolling = {
      id: "",
      node_id: contextTargetNode,
      name: poll.name || "Polling",
      type: poll.type || "ping",
      params: poll.params || "",
      state: "unknown",
      ...poll,
    };
    showPollingDialog = true;
  };

  const handleSelectTemplate = (_template: any, prefilled?: Partial<PollingEnt>) => {
    selectedPolling = prefilled ? ({ ...prefilled } as PollingEnt) : null;
    showPollingDialog = true;
  };

  const handleRecheckTargetNode = async () => {
    showContextMenu = false;
    try {
      const result = await checkNodePollings(contextTargetNode);
      showToastMessage(`${$_("map.context.recheckStarted")}: ${result.count}`);
      await reloadAllData();
    } catch (e) {
      showToastMessage("Error: " + (e instanceof Error ? e.message : String(e)));
    }
  };

  const handleWakeTargetNode = async () => {
    showContextMenu = false;
    const node = nodes.find((item) => (item.id || item.ID) === contextTargetNode);
    const mac = (node?.mac || node?.MAC || "").split("(", 1)[0].trim();
    if (!mac) {
      showToastMessage($_("map.tools.noMac"));
      return;
    }
    try {
      await sendWol(mac, undefined, contextTargetNode);
      showToastMessage($_("map.tools.wolSent"));
    } catch (e) {
      showToastMessage("Error: " + (e instanceof Error ? e.message : String(e)));
    }
  };

  const handleCopyTargetNode = async () => {
    showContextMenu = false;
    const node = nodes.find((item) => (item.id || item.ID) === contextTargetNode);
    if (!node) return;
    try {
      const copy = {
        ...node,
        id: "",
        ID: "",
        name: `${node.name || node.Name}-Copy`,
        state: "unknown",
        x: (node.x || node.X || 0) + 100,
        y: node.y || node.Y || 0,
      };
      const { halfW, topH, bottomH } = getNodeBounds();
      const mapSize = getMapSize();
      copy.x = Math.max(halfW, Math.min(mapSize.width - halfW, copy.x));
      copy.y = Math.max(topH, Math.min(mapSize.height - bottomH, copy.y));
      const saved = await saveNode(copy);
      nodes = [...nodes, saved];
      await updateMAP({
        nodes,
        lines,
        networks,
        drawItems,
        skipStatic: true,
      });
      showToastMessage(
        $_("map.context.nodeCopied", { values: { name: saved.name || copy.name } }) ||
          `ノードをコピーしました (${saved.name || copy.name})`
      );
      await reloadAllData();
    } catch (e) {
      showToastMessage("Error: " + (e instanceof Error ? e.message : String(e)));
    }
  };

  const handleDeleteTargetNode = async () => {
    if (contextTargetNode) {
      await deleteNode(contextTargetNode);
      await reloadAllData();
    }
    showContextMenu = false;
  };

  const handleEditTargetNetwork = () => {
    const net = networks.find((item) => (item.id || item.ID) === contextTargetNet);
    if (net) {
      selectedNetwork = { ...net };
      showNetworkDialog = true;
    }
    showContextMenu = false;
  };

  const handleShowNetworkReport = () => {
    showNetworkReport = true;
    showContextMenu = false;
  };

  const handleCheckTargetNetwork = async () => {
    showContextMenu = false;
    try {
      await checkNetwork(contextTargetNet);
      await reloadAllData();
      showToastMessage($_("map.context.networkRecheckDone"));
    } catch (e) {
      showToastMessage("Error: " + (e instanceof Error ? e.message : String(e)));
    }
  };

  const handleOpenNetworkPing = () => {
    showPingDialog = true;
    showContextMenu = false;
  };

  const handleOpenNetworkMIBBrowser = () => {
    showMIBBrowserDialog = true;
    showContextMenu = false;
  };

  const handleDeleteTargetNetwork = async () => {
    if (contextTargetNet) {
      await deleteNetwork(contextTargetNet);
      await reloadAllData();
    }
    showContextMenu = false;
  };

  const handleFindNeighborNode = () => {
    findNeighborTargetId = "NODE:" + contextTargetNode;
    showFindNeighborDialog = true;
    showContextMenu = false;
  };

  const handleFindNeighborNet = () => {
    findNeighborTargetId = "NET:" + contextTargetNet;
    showFindNeighborDialog = true;
    showContextMenu = false;
  };

  const handleOpenNetworkLines = () => {
    const net = networks.find((item) => (item.id || item.ID) === contextTargetNet);
    if (net) {
      targetHubNetwork = net;
      showNetworkLinesDialog = true;
    }
    showContextMenu = false;
  };

  const handleEditLineFromHub = (l: LineEnt) => {
    selectedLine = { ...l };
    showLineDialog = true;
  };

  const getLineEndpointName = (id?: string): string => {
    if (!id) return "-";
    if (id.startsWith("NET:")) {
      const nid = id.replace("NET:", "");
      const net = networks.find((n) => (n.id || n.ID) === nid);
      return net?.name || (net as any)?.Name || nid;
    }
    const node = nodes.find((n) => (n.id || n.ID) === id);
    return node?.name || (node as any)?.Name || id;
  };

  const getLinePollingLabel = (endpointId?: string, pollingId?: string): string => {
    if (!pollingId) return "-";
    if (endpointId?.startsWith("NET:")) {
      const net = networks.find((n) => (n.id || n.ID) === endpointId.replace("NET:", ""));
      const pt = net?.ports?.find((p) => (p.id || (p as any).ID) === pollingId);
      return pt ? `${pt.name || (pt as any).Name}` : pollingId;
    }
    const p = pollings.find((item) => (item.id || (item as any).ID) === pollingId);
    return p ? `${p.name || (p as any).Name} (${p.type || (p as any).Type})` : pollingId;
  };

  const handleApproveTargetLine = async () => {
    const target = contextTargetLine;
    showContextMenu = false;
    const lid = target?.id || (target as any)?.ID;
    if (!lid) return;
    await approveLine(lid).catch(console.error);
    await reloadAllData();
  };

  const handleRejectTargetLine = async () => {
    const target = contextTargetLine;
    showContextMenu = false;
    const lid = target?.id || (target as any)?.ID;
    if (!lid) return;
    await rejectLine(lid).catch(console.error);
    await reloadAllData();
  };

  const handleEditTargetLine = () => {
    if (contextTargetLine) {
      selectedLine = { ...contextTargetLine };
      showLineDialog = true;
    }
    showContextMenu = false;
  };

  const handleOpenLinePollingDetail = (pid?: string) => {
    if (!pid) return;
    const p = pollings.find((item) => (item.id || (item as any).ID) === pid);
    if (p) {
      detailPolling = p;
      const nid = p.node_id || (p as any).NodeID;
      detailPollingNode = nodes.find((n) => (n.id || n.ID) === nid) || null;
      showPollingDetailModal = true;
    }
    showContextMenu = false;
  };

  const handleOpenLineCorrelation = () => {
    if (!contextTargetLine) return;
    const pid1 = contextTargetLine.polling_id1 || (contextTargetLine as any).PollingID1 || "";
    const pid2 = contextTargetLine.polling_id2 || (contextTargetLine as any).PollingID2 || "";
    corrPollingID1 = pid1;
    corrPollingID2 = pid2;
    showCorrelationModal = true;
    showContextMenu = false;
  };

  const handleDisconnectTargetLine = async () => {
    const target = contextTargetLine;
    showContextMenu = false;
    const lid = target?.id || (target as any)?.ID;
    if (!lid) return;
    const ok = await showConfirm({
      title: $_('common.confirmDelete') || 'ライン切断の確認',
      message: $_('line.disconnectConfirm'),
      type: 'danger',
      confirmText: $_('line.disconnect') || '切断',
    });
    if (ok) {
      await deleteLine(lid).catch(console.error);
      await reloadAllData();
    }
  };

  const handleEditTargetDrawItem = () => {
    const it = drawItems.find((item) => (item.id || item.ID) === contextTargetItem);
    if (it) {
      selectedDrawItem = { ...it };
      showDrawItemDialog = true;
    }
    showContextMenu = false;
  };

  const handleCopyTargetDrawItem = async () => {
    if (contextTargetItem) {
      try {
        await copyDrawItem(contextTargetItem);
        await reloadAllData();
        toastMessage = $_('drawItem.copied') || "描画アイテムをコピーしました";
        showToast = true;
        clearTimeout(toastTimer);
        toastTimer = setTimeout(() => {
          showToast = false;
        }, 3000);
      } catch (e: any) {
        console.error("Failed to copy draw item:", e);
        toastMessage = ($_('drawItem.copyError') || "描画アイテムのコピーに失敗しました") + ": " + (e.message || e);
        showToast = true;
        clearTimeout(toastTimer);
        toastTimer = setTimeout(() => {
          showToast = false;
        }, 4000);
      }
    }
    showContextMenu = false;
  };

  const handleDeleteTargetDrawItem = async () => {
    if (contextTargetItem) {
      await deleteDrawItem(contextTargetItem);
      await reloadAllData();
    }
    showContextMenu = false;
  };

  const handleFormat = async (type: 'horizontal' | 'vertical' | 'circle') => {
    showFormatMenu = false;
    if (type === 'horizontal') await horizontal(formatNodesList);
    else if (type === 'vertical') await vertical(formatNodesList);
    else if (type === 'circle') await circle(formatNodesList);
    await reloadAllData();
  };

  const handleDeleteSelectedNodes = async () => {
    showFormatMenu = false;
    for (const id of formatNodesList) {
      await deleteNode(id).catch(console.error);
    }
    formatNodesList = [];
    await reloadAllData();
  };

  const formatLogTime = (ts: number): string => {
    if (!ts) return "-";
    const d = new Date(ts > 1e12 ? ts / 1e6 : ts * 1000);
    return `${d.getFullYear()}/${String(d.getMonth() + 1).padStart(2, '0')}/${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}:${String(d.getSeconds()).padStart(2, '0')}`;
  };

  const getLevelBadgeClass = (lvl: string) => getStatusBadgeClass(lvl);
</script>

<svelte:window
  onclick={(e) => {
    if (e.button === 0) {
      showContextMenu = false;
      showFormatMenu = false;
      showAutoLayoutSubmenu = false;
    }
  }}
  onkeydown={(e) => {
    if (e.key === "Escape") {
      showContextMenu = false;
      showFormatMenu = false;
      showAutoLayoutSubmenu = false;
    }
  }}
/>

<!-- Two-tier layout matching twsnmpfk Image 1 + twnoaa styling -->
<div class="flex h-[calc(100vh-4.25rem)] w-full flex-col overflow-hidden bg-slate-100 dark:bg-[#0b1329] transition-colors">
  <!-- Upper Section: Topology Map Canvas (approx 62%) -->
  <div class="relative h-[62%] w-full overflow-hidden border-b border-slate-200 dark:border-slate-800">
    <!-- Top-right Pinned Reload Button -->
    <div class="absolute top-3 right-4 z-20">
      <button
        data-testid="map-reload"
        onclick={reloadAllData}
        title={$_('map.reload')}
        class="flex h-9 w-9 items-center justify-center rounded-xl border border-slate-300 dark:border-slate-700 bg-white/90 dark:bg-slate-900/90 text-slate-700 dark:text-slate-200 shadow-md dark:shadow-xl hover:bg-slate-100 dark:hover:bg-slate-800 hover:border-cyan-500/50 hover:text-cyan-600 dark:hover:text-cyan-400 transition-all backdrop-blur-md active:scale-95"
      >
        <RefreshCw class="h-4 w-4" />
      </button>
    </div>

    <!-- Bottom-right Floating Map Controls (Layer Filter, Zoom In, Zoom Out) -->
    <div class="absolute bottom-4 right-4 z-20 flex flex-col items-end gap-2">
      <div class="flex items-center gap-1.5">
        <select
          data-testid="map-layer-select"
          aria-label={$_('map.layer.label')}
          value={activeLayer}
          onchange={(e) => handleLayerChange((e.currentTarget as HTMLSelectElement).value)}
          class="h-9 rounded-xl border border-slate-300 dark:border-slate-700 bg-white/90 dark:bg-slate-900/90 px-2.5 text-xs font-semibold text-slate-700 dark:text-slate-200 shadow-md dark:shadow-xl hover:border-cyan-500/50 focus:border-cyan-500 focus:outline-none backdrop-blur-md cursor-pointer"
        >
          <option value="all">{$_('map.layer.all')}</option>
          <option value="l2_physical">{$_('map.layer.l2')}</option>
          <option value="l3_logical">{$_('map.layer.l3')}</option>
          <option value="flow">{$_('map.layer.flow')}</option>
          <option value="otel">{$_('map.layer.otel')}</option>
          <option value="wireless">{$_('map.layer.wireless')}</option>
        </select>
        <button
          data-testid="map-zoom-in"
          onclick={() => zoom(true)}
          title={$_('map.zoomIn')}
          class="flex h-9 w-9 items-center justify-center rounded-xl border border-slate-300 dark:border-slate-700 bg-white/90 dark:bg-slate-900/90 text-slate-700 dark:text-slate-200 shadow-md dark:shadow-xl hover:bg-slate-100 dark:hover:bg-slate-800 hover:border-slate-400 dark:hover:border-slate-600 transition-all backdrop-blur-md"
        >
          <ZoomIn class="h-4 w-4" />
        </button>
        <button
          data-testid="map-zoom-out"
          onclick={() => zoom(false)}
          title={$_('map.zoomOut')}
          class="flex h-9 w-9 items-center justify-center rounded-xl border border-slate-300 dark:border-slate-700 bg-white/90 dark:bg-slate-900/90 text-slate-700 dark:text-slate-200 shadow-md dark:shadow-xl hover:bg-slate-100 dark:hover:bg-slate-800 hover:border-slate-400 dark:hover:border-slate-600 transition-all backdrop-blur-md"
        >
          <ZoomOut class="h-4 w-4" />
        </button>
      </div>
    </div>

    <!-- p5.js Canvas Container with native scrolling matching twsnmpfk -->
    <div id="p5-map-canvas" data-testid="map-canvas" class="h-full w-full overflow-auto"></div>
  </div>

  <!-- Lower Section: Realtime Event Log Table (approx 38%) matching Image 1 + twnoaa style -->
  <div class="flex h-[38%] w-full flex-col min-h-0 bg-slate-100 dark:bg-[#0b1329] p-3 space-y-2 overflow-hidden transition-colors">
    <div class="flex items-center justify-between flex-shrink-0 px-1">
      <div class="flex items-center gap-2">
        <Calendar class="h-4 w-4 text-cyan-600 dark:text-cyan-400" />
        <span class="text-xs font-bold text-slate-800 dark:text-slate-200">{$_('map.eventLogTitle')}</span>
        <span class="text-[11px] font-mono text-slate-500 dark:text-slate-400">({eventLogs.length})</span>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 shadow-sm dark:shadow-lg min-h-0 transition-colors">
      <table class="w-full text-left text-xs">
        <thead class="sticky top-0 z-10 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 text-[10px] font-semibold uppercase text-slate-500 dark:text-slate-400">
          <tr>
            <th class="py-1 px-2 w-28">{$_('map.level')}</th>
            <th class="py-1 px-2 w-44  w-44 min-w-[175px] whitespace-nowrap">{$_('map.time')}</th>
            <th class="py-1 px-2 w-28">{$_('map.type')}</th>
            <th class="py-1 px-2 w-48">{$_('map.node')}</th>
            <th class="py-1 px-2">{$_('map.event')}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100 dark:divide-slate-800/60 font-mono text-slate-700 dark:text-slate-300">
          {#each eventLogs as log}
            <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 transition-colors">
              <td class="py-1 px-2">
                <span class="inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-[10px] font-bold uppercase border {getLevelBadgeClass(log.level || (log as any).Level)}">
                  <span class="h-1.5 w-1.5 rounded-full" style="background-color: {getStateColor(log.level || (log as any).Level)}"></span>
                  {getStateLabel(log.level || (log as any).Level || 'info')}
                </span>
              </td>
              <td class="py-1 px-2 text-slate-500 dark:text-slate-400 text-[11px]">
                {formatLogTime(log.time || (log as any).Time)}
              </td>
              <td class="py-1 px-2 text-slate-500 dark:text-slate-400 text-[11px] font-sans">
                {log.type || (log as any).Type || 'system'}
              </td>
              <td class="py-1 px-2 font-semibold text-slate-800 dark:text-slate-200 font-sans truncate">
                {log.node_name || (log as any).NodeName || '-'}
              </td>
              <td class="py-1 px-2 text-slate-800 dark:text-slate-100 font-sans truncate" title={log.event || (log as any).Event}>
                {log.event || (log as any).Event || '-'}
              </td>
            </tr>
          {/each}

          {#if eventLogs.length === 0}
            <tr>
              <td colspan="5" class="py-8 text-center text-slate-400 dark:text-slate-500 font-sans">
                {$_('map.noLogs')}
              </td>
            </tr>
          {/if}
        </tbody>
      </table>
    </div>
  </div>

  <!-- Right Click Context Menu -->
  {#if showContextMenu}
    <div
      data-testid="map-context-menu"
      role="menu"
      tabindex="-1"
      class="fixed z-50 min-w-[180px] rounded-xl border border-slate-200 dark:border-slate-700 bg-white/95 dark:bg-slate-900/95 p-1.5 text-xs shadow-xl dark:shadow-2xl backdrop-blur-md {contextTargetNode ? 'max-h-[calc(100vh-1rem)] overflow-y-auto' : 'overflow-visible'}"
      style="left: {contextX}px; top: {contextY}px;"
      onclick={(e) => e.stopPropagation()}
      oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation(); }}
      onkeydown={(e) => e.key === 'Escape' && (showContextMenu = false)}
    >
      {#if contextTargetNode}
        <button onclick={handleShowNodeReport} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
          <FileText class="h-3.5 w-3.5 text-sky-500" />
          {$_('map.context.info')}
        </button>
        {#if !authStore.isReadonly}
          <button onclick={handleRecheckTargetNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <RefreshCw class="h-3.5 w-3.5 text-blue-500" />
            {$_('map.context.recheck')}
          </button>
        {/if}
        <button onclick={handleOpenNodePing} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
          <Activity class="h-3.5 w-3.5 text-emerald-500" />PING
        </button>
        <button onclick={handleOpenNodeMIBBrowser} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
          <Eye class="h-3.5 w-3.5 text-teal-500" />
          {$_('map.context.mibBrowser')}
        </button>
        <button onclick={handleOpenNodeGNMITool} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
          <Radio class="h-3.5 w-3.5 text-cyan-500" />
          {$_('map.context.gnmiTool')}
        </button>
        {#if !authStore.isReadonly}
          {#if contextNodeHasMac}
            <button onclick={handleWakeTargetNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
              <Power class="h-3.5 w-3.5 text-amber-500" />
              {$_('map.context.wakeOnLan')}
            </button>
          {/if}
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
          <button onclick={handleEditTargetNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Edit3 class="h-3.5 w-3.5 text-slate-400" />
            {$_('map.context.editNode')}
          </button>
          <button onclick={handleFindNeighborNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Compass class="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
            {$_('map.context.findNeighbor')}
          </button>
          <button onclick={handleCopyTargetNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Copy class="h-3.5 w-3.5 text-blue-500" />
            {$_('map.context.copy')}
          </button>
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
          <button onclick={handleDeleteTargetNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-500/10">
            <Trash2 class="h-3.5 w-3.5" />
            {$_('map.context.deleteNode')}
          </button>
        {/if}
        {#if contextNodeUrls.length > 0}
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
          {#each contextNodeUrls as url}
            <button
              type="button"
              onclick={() => {
                showContextMenu = false;
                window.open(url, "_blank", "noopener,noreferrer");
              }}
              class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800"
              title={url}
            >
              <ExternalLink class="h-3.5 w-3.5 text-sky-500 shrink-0" />
              <span class="truncate">{url}</span>
            </button>
          {/each}
        {/if}
      {:else if contextTargetNet}
        <button onclick={handleShowNetworkReport} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
          <FileText class="h-3.5 w-3.5 text-sky-500" />
          {$_('map.context.info')}
        </button>
        {#if !authStore.isReadonly}
          <button onclick={handleCheckTargetNetwork} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <RefreshCw class="h-3.5 w-3.5 text-emerald-500" />
            {$_('map.context.recheck')}
          </button>
        {/if}
        <button onclick={handleOpenNetworkPing} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
          <Activity class="h-3.5 w-3.5 text-emerald-500" />PING
        </button>
        <button onclick={handleOpenNetworkMIBBrowser} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
          <Eye class="h-3.5 w-3.5 text-teal-500" />
          {$_('map.context.mibBrowser')}
        </button>
        {#if !authStore.isReadonly}
          <button onclick={handleFindNeighborNet} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Compass class="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
            {$_('map.context.findNeighbor')}
          </button>
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
          <button onclick={handleEditTargetNetwork} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
            <Network class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
            {$_('map.context.editNetwork')}
          </button>
          <button data-testid="map-ctx-edit-lines" onclick={handleOpenNetworkLines} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Activity class="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
            {$_('map.context.editLines')}
          </button>
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
          <button onclick={handleDeleteTargetNetwork} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-500/10">
            <Trash2 class="h-3.5 w-3.5" />
            {$_('map.context.deleteNetwork')}
          </button>
        {/if}
      {:else if contextTargetItem}
        <button onclick={handleEditTargetDrawItem} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
          <Pencil class="h-3.5 w-3.5 text-blue-400" />
          {$_('map.context.edit')}
        </button>
        <button onclick={handleCopyTargetDrawItem} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
          <Copy class="h-3.5 w-3.5 text-blue-400" />
          {$_('map.context.copy')}
        </button>
        <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
        <button onclick={handleDeleteTargetDrawItem} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-500/10">
          <Trash2 class="h-3.5 w-3.5 text-rose-500" />
          {$_('map.context.delete')}
        </button>
      {:else if contextTargetLine}
        {@const linePid1 = contextTargetLine.polling_id1 || (contextTargetLine as any).PollingID1 || ""}
        {@const linePid2 = contextTargetLine.polling_id2 || (contextTargetLine as any).PollingID2 || ""}
        {@const lineInfoPid = contextTargetLine.polling_id || (contextTargetLine as any).PollingID || ""}
        {@const lineNid1 = contextTargetLine.node_id1 || (contextTargetLine as any).NodeID1 || ""}
        {@const lineNid2 = contextTargetLine.node_id2 || (contextTargetLine as any).NodeID2 || ""}
        {@const lineStatus = (contextTargetLine.status || (contextTargetLine as any).Status || "").toLowerCase()}
        {#if !authStore.isReadonly && lineStatus === "pending"}
          <button onclick={handleApproveTargetLine} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-emerald-700 dark:text-emerald-300 hover:bg-emerald-50 dark:hover:bg-emerald-500/15 font-medium">
            <Check class="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
            {$_('line.context.approve')}
          </button>
          <button onclick={handleRejectTargetLine} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-amber-700 dark:text-amber-300 hover:bg-amber-50 dark:hover:bg-amber-500/15 font-medium">
            <X class="h-3.5 w-3.5 text-amber-600 dark:text-amber-400" />
            {$_('line.context.reject')}
          </button>
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
        {/if}
        {#if !authStore.isReadonly}
          <button onclick={handleEditTargetLine} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
            <Edit3 class="h-3.5 w-3.5 text-cyan-500" />
            {$_('line.context.edit')}
          </button>
        {/if}
        {#if linePid1 && !lineNid1.startsWith("NET:")}
          <button onclick={() => handleOpenLinePollingDetail(linePid1)} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Activity class="h-3.5 w-3.5 text-emerald-500" />
            {$_('line.context.pollingDetail1')}
          </button>
        {/if}
        {#if linePid2 && !lineNid2.startsWith("NET:")}
          <button onclick={() => handleOpenLinePollingDetail(linePid2)} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Activity class="h-3.5 w-3.5 text-emerald-500" />
            {$_('line.context.pollingDetail2')}
          </button>
        {/if}
        {#if lineInfoPid}
          <button onclick={() => handleOpenLinePollingDetail(lineInfoPid)} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Info class="h-3.5 w-3.5 text-sky-500" />
            {$_('line.context.infoPollingDetail')}
          </button>
        {/if}
        {#if linePid1 && linePid2 && !lineNid1.startsWith("NET:") && !lineNid2.startsWith("NET:")}
          <button onclick={handleOpenLineCorrelation} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800">
            <GitCompareArrows class="h-3.5 w-3.5 text-indigo-500" />
            {$_('line.context.correlation')}
          </button>
        {/if}
        {#if !authStore.isReadonly}
          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
          <button onclick={handleDisconnectTargetLine} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-500/10">
            <Unlink class="h-3.5 w-3.5 text-rose-500" />
            {$_('line.context.disconnect')}
          </button>
        {/if}
      {:else}
        {#if !authStore.isReadonly}
          <!-- Add node (ノード追加) -->
          <button data-testid="map-ctx-add-node" onclick={handleOpenAddNode} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
            <Plus class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
            <span>{$_('map.context.addNode')}</span>
          </button>
          <!-- Draw item (描画アイテム) -->
          <button data-testid="map-ctx-add-drawitem" onclick={handleOpenAddDrawItem} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
            <Palette class="h-3.5 w-3.5 text-purple-600 dark:text-purple-400" />
            <span>{$_('map.context.addDrawItem')}</span>
          </button>
          <!-- New Network (新規ネットワーク) -->
          <button data-testid="map-ctx-add-network" onclick={handleOpenAddNetwork} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
            <Network class="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
            <span>{$_('map.context.addNetwork')}</span>
          </button>
          <!-- Line (ライン) -->
          <button onclick={handleOpenAddLine} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium">
            <Activity class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
            <span>{$_('map.context.addLine')}</span>
          </button>

          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>

          <!-- Check all (全て確認) -->
          <button onclick={handleCheckAll} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800">
            <CheckCircle2 class="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
            <span>{$_('map.context.checkAll')}</span>
          </button>

          <!-- Discover (自動発見) -->
          <button onclick={handleDiscover} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800">
            <Compass class="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
            <span>{$_('map.context.discover')}</span>
          </button>

          <!-- Auto Layout (自動レイアウト) Submenu Trigger -->
          <div
            class="relative"
            role="none"
            onmouseenter={() => (showAutoLayoutSubmenu = true)}
            onmouseleave={() => (showAutoLayoutSubmenu = false)}
          >
            <button
              type="button"
              class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
            >
              <div class="flex items-center gap-2">
                <Sparkles class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
                <span>{$_('map.context.autoLayout')}</span>
              </div>
              <ChevronRight class="h-3.5 w-3.5 text-slate-400" />
            </button>

            {#if showAutoLayoutSubmenu}
              <div
                role="menu"
                tabindex="-1"
                class="absolute {contextX + 370 > (typeof window !== 'undefined' ? window.innerWidth : 1200) ? 'right-full mr-1 before:absolute before:-right-2 before:top-0 before:bottom-0 before:w-2 before:content-[\'\']' : 'left-full ml-1 before:absolute before:-left-2 before:top-0 before:bottom-0 before:w-2 before:content-[\'\']'} top-0 min-w-[170px] rounded-xl border border-slate-200 dark:border-slate-700 bg-white/95 dark:bg-slate-900/95 p-1.5 text-xs shadow-xl dark:shadow-2xl backdrop-blur-md z-50"
              >
                <!-- 階層型 (Hierarchical) -->
                <button
                  onclick={() => handleRunAutoLayout(1)}
                  class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <Layers class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
                  <span>{$_('map.autoLayout.hierarchical')}</span>
                </button>
                <!-- クラスター型 (Cluster) -->
                <button
                  onclick={() => handleRunAutoLayout(2)}
                  class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <CircleDot class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
                  <span>{$_('map.autoLayout.cluster')}</span>
                </button>
                <!-- 分類型 (Categorized) -->
                <button
                  onclick={() => handleRunAutoLayout(3)}
                  class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <FolderTree class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
                  <span>{$_('map.autoLayout.categorized')}</span>
                </button>
                <!-- VLAN/サブネット クラスタ型 (VLAN Cluster) -->
                <button
                  onclick={() => handleRunAutoLayout(4)}
                  class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <Layers class="h-3.5 w-3.5 text-indigo-600 dark:text-indigo-400" />
                  <span>{$_('map.autoLayout.vlanCluster')}</span>
                </button>
                <!-- グリッド整列... (Grid align) -->
                <button
                  onclick={handleOpenGridDialog}
                  class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <Grid class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
                  <span>{$_('map.autoLayout.grid')}...</span>
                </button>

                {#if hasUndo}
                  <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
                  <!-- 元に戻す (Undo) -->
                  <button
                    onclick={handleUndoAutoLayout}
                    class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-amber-600 dark:text-amber-400 hover:bg-amber-50 dark:hover:bg-amber-500/10"
                  >
                    <RotateCcw class="h-3.5 w-3.5" />
                    <span>{$_('map.autoLayout.undo')}</span>
                  </button>
                {/if}
              </div>
            {/if}
          </div>

          <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>

          <!-- Edit mode (編集モード) -->
          <button
            onclick={handleToggleEditMode}
            class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <div class="flex items-center gap-2">
              <Edit3 class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
              <span>{$_('map.context.editMode')}</span>
            </div>
            {#if editDrawItems}
              <Check class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
            {/if}
          </button>
        {/if}

        <!-- Node Info (ノード情報) -->
        <button
          onclick={handleToggleNodeInfo}
          class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <div class="flex items-center gap-2">
            <Info class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
            <span>{$_('map.context.nodeInfo')}</span>
          </div>
          {#if showNodeInfo}
            <Check class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
          {/if}
        </button>
      {/if}
    </div>
  {/if}

  <!-- Multi-Node Alignment Context Menu -->
  {#if showFormatMenu}
    <div
      role="menu"
      tabindex="-1"
      class="fixed z-50 min-w-[180px] rounded-xl border border-slate-200 dark:border-slate-700 bg-white/95 dark:bg-slate-900/95 p-1.5 text-xs shadow-2xl backdrop-blur-md"
      style="left: {formatPosX}px; top: {formatPosY}px;"
      onclick={(e) => e.stopPropagation()}
      oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation(); }}
      onkeydown={(e) => e.key === 'Escape' && (showFormatMenu = false)}
    >
      <div class="px-3 py-1.5 text-[11px] font-semibold text-slate-500 dark:text-slate-400">{$_('map.context.selectedNodes')} ({formatNodesList.length})</div>
      <button onclick={() => handleFormat('horizontal')} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800">
        <AlignCenterHorizontal class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
        {$_('map.context.alignH')}
      </button>
      <button onclick={() => handleFormat('vertical')} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800">
        <AlignCenterVertical class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
        {$_('map.context.alignV')}
      </button>
      <button onclick={() => handleFormat('circle')} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-slate-800 dark:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800">
        <CircleDot class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
        {$_('map.context.alignCircle')}
      </button>
      <div class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
      <button onclick={handleDeleteSelectedNodes} class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-rose-400 hover:bg-rose-500/10">
        <Trash2 class="h-3.5 w-3.5" />
        {$_('map.context.deleteSelected')}
      </button>
    </div>
  {/if}

  <!-- Modals -->
  <NodeDialog bind:show={showNodeDialog} node={selectedNode} onSave={reloadAllData} />
  <NetworkDialog bind:show={showNetworkDialog} network={selectedNetwork} onSave={reloadAllData} />
  <DrawItemDialog bind:show={showDrawItemDialog} item={selectedDrawItem} {nodes} {pollings} onSave={reloadAllData} />
  <LineDialog bind:show={showLineDialog} line={selectedLine} {nodes} {networks} {pollings} {lines} onSave={reloadAllData} onDelete={() => reloadAllData()} />
  <NetworkLinesDialog
    bind:show={showNetworkLinesDialog}
    network={targetHubNetwork}
    {lines}
    {nodes}
    {networks}
    {pollings}
    onEditLine={handleEditLineFromHub}
    onDeleteLine={() => reloadAllData()}
  />
  <FindNeighborDialog
    bind:show={showFindNeighborDialog}
    targetId={findNeighborTargetId}
    {nodes}
    {networks}
    onConnect={reloadAllData}
  />
  <DiscoverDialog
    bind:show={showDiscoverDialog}
    posX={contextMapX}
    posY={contextMapY}
    onComplete={reloadAllData}
  />
  <NodeDetailModal
    bind:show={showNodeDetailModal}
    node={detailNode}
    bind:pollings={pollings}
    logs={eventLogs}
    onPollingChanged={reloadAllData}
    onNodeUpdated={reloadAllData}
  />
  <NetworkReportDialog
    bind:show={showNetworkReport}
    network={networks.find((item) => (item.id || item.ID) === contextTargetNet) || null}
    {lines}
    {nodes}
  />
  <PingDialog
    bind:show={showPingDialog}
    node={contextTargetNet ? null : (nodes.find((item) => (item.id || item.ID) === contextTargetNode) || null)}
    network={contextTargetNet ? (networks.find((item) => (item.id || item.ID) === contextTargetNet) || null) : null}
  />
  <MIBBrowserDialog
    bind:show={showMIBBrowserDialog}
    node={contextTargetNet ? null : (nodes.find((item) => (item.id || item.ID) === contextTargetNode) || null)}
    network={contextTargetNet ? (networks.find((item) => (item.id || item.ID) === contextTargetNet) || null) : null}
    onAddPolling={handleAddPollingFromTool}
  />
  <GNMIToolDialog
    bind:show={showGNMIToolDialog}
    node={contextTargetNet ? null : (nodes.find((item) => (item.id || item.ID) === contextTargetNode) || null)}
    onAddPolling={handleAddPollingFromTool}
  />
  <PollingTemplateDialog
    bind:show={showTemplateDialog}
    nodeId={templateNodeId}
    {nodes}
    onSelect={handleSelectTemplate}
    onCreated={reloadAllData}
  />
  <PollingDialog bind:show={showPollingDialog} bind:polling={selectedPolling} {nodes} onSave={reloadAllData} />
  <PollingDetailModal bind:show={showPollingDetailModal} polling={detailPolling} node={detailPollingNode} />
  <CorrelationModal bind:show={showCorrelationModal} initialTab="pair" initialPollingID1={corrPollingID1} initialPollingID2={corrPollingID2} />
  <GridDialog bind:show={showGridDialog} onTest={handleGridTest} onExec={handleGridExec} />

  <!-- Floating Line Hover Tooltip -->
  {#if hoveredLine && !showContextMenu}
    {@const hlNid1 = hoveredLine.node_id1 || (hoveredLine as any).NodeID1 || ""}
    {@const hlNid2 = hoveredLine.node_id2 || (hoveredLine as any).NodeID2 || ""}
    {@const hlPid1 = hoveredLine.polling_id1 || (hoveredLine as any).PollingID1 || ""}
    {@const hlPid2 = hoveredLine.polling_id2 || (hoveredLine as any).PollingID2 || ""}
    {@const hlInfo = formatLineDisplayInfo(hoveredLine)}
    <div
      class="pointer-events-none fixed z-40 min-w-[210px] max-w-[300px] rounded-xl border border-slate-200 dark:border-slate-700/80 bg-white/95 dark:bg-slate-900/95 px-3 py-2.5 text-[11px] shadow-xl backdrop-blur-md space-y-1.5"
      style="left: {hoverX}px; top: {hoverY}px;"
    >
      <div class="font-bold text-slate-800 dark:text-slate-100 truncate">
        {getLineEndpointName(hlNid1)} ↔ {getLineEndpointName(hlNid2)}
      </div>
      {#if hlPid1}
        <div class="flex items-center gap-1.5 text-slate-600 dark:text-slate-300 truncate">
          <span class="h-2 w-2 rounded-full shrink-0" style="background-color: {getStateColor(hoveredLine.state1 || hoveredLine.state || 'normal')}"></span>
          <span class="truncate">{getLineEndpointName(hlNid1)}: {getLinePollingLabel(hlNid1, hlPid1)}</span>
        </div>
      {/if}
      {#if hlPid2}
        <div class="flex items-center gap-1.5 text-slate-600 dark:text-slate-300 truncate">
          <span class="h-2 w-2 rounded-full shrink-0" style="background-color: {getStateColor(hoveredLine.state2 || hoveredLine.state || 'normal')}"></span>
          <span class="truncate">{getLineEndpointName(hlNid2)}: {getLinePollingLabel(hlNid2, hlPid2)}</span>
        </div>
      {/if}
      {#if hlInfo}
        <div class="pt-1 border-t border-slate-200 dark:border-slate-800 font-mono text-[10px] text-cyan-700 dark:text-cyan-300 truncate">
          {hlInfo}
        </div>
      {/if}
    </div>
  {/if}

  <!-- Floating Toast Notification for Auto Layout / Check All -->
  {#if showToast}
    <div class="fixed bottom-6 left-1/2 -translate-x-1/2 z-50 flex items-center gap-3 px-4 py-2.5 rounded-2xl bg-slate-900/95 dark:bg-slate-800/95 text-white shadow-2xl border border-slate-700/60 backdrop-blur-md">
      <Sparkles class="w-4 h-4 text-cyan-400 shrink-0" />
      <span class="text-xs font-medium">{toastMessage}</span>
      {#if hasUndo}
        <button
          type="button"
          onclick={handleUndoAutoLayout}
          class="ml-2 flex items-center gap-1.5 px-2.5 py-1 rounded-xl bg-cyan-600/30 hover:bg-cyan-600/50 text-cyan-300 border border-cyan-500/40 text-xs font-bold transition-colors cursor-pointer"
        >
          <RotateCcw class="w-3.5 h-3.5" />
          <span>{$_('map.autoLayout.undo')}</span>
        </button>
      {/if}
      <button
        type="button"
        onclick={() => (showToast = false)}
        class="text-slate-400 hover:text-white transition-colors ml-1 p-0.5 cursor-pointer"
        aria-label={$_('common.close')}
      >
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  {/if}
</div>
