import P5 from "p5";
(P5 as any).disableFriendlyErrors = true;
import { get } from "svelte/store";
import { locale } from "svelte-i18n";
import { authStore } from "../stores/authStore.svelte";
import { getIconCode, getStateColor, isImageIcon, getIconImage, setCustomIcons } from "../common";
import {
  fetchNodes,
  saveNode,
  deleteNode,
  fetchLines,
  saveLine,
  deleteLine,
  fetchDrawItems,
  saveDrawItem,
  deleteDrawItem,
  fetchNetworks,
  saveNetwork,
  deleteNetwork,
  fetchMapConf,
  saveMapConf,
  fetchBackImage,
  fetchCustomIcons,
  updateNodePositions,
  type NodeEnt,
  type LineEnt,
  type NetworkEnt,
  type DrawItemEnt,
  normalizeDrawItem,
  formatLineDisplayInfo,
} from "../api";
import { gauge, line, bar, kpi, classicGauge } from "./chart/drawitem";
import {
  computeDevicePanelLayout,
  drawDevicePanelNetwork,
  drawHoveredPortTooltip,
  hitTestDevicePanelPort,
  invalidateDeviceImageCache,
  loadDeviceCatalogCache,
  type ResolvedPortSlot,
} from "./devicePanel";
import portImgUrl from "../../assets/images/port.png";

let mapSizeX = 2500;
let mapSizeY = 5000;
let mapRedraw = true;
let readOnly = false;
let publicDashboardKey = "";

let mapCallBack: any = undefined;

let nodes: Record<string, NodeEnt> = {};
let lines: LineEnt[] = [];
let items: Record<string, DrawItemEnt> = {};
let networks: Record<string, any> = {};
let backImage: any = {
  X: 0,
  Y: 0,
  Width: 0,
  Height: 0,
  Path: "",
};
let _backImage: any = undefined;
let lastBackImagePath = "";

let fontSize = 12;
let iconSize = 32;

const selectedNodes: string[] = [];
const selectedDrawItems: string[] = [];
let selectedNetwork = "";
let selectedNetworkPort = "";

const imageMap = new Map<string, any>();
const loadingImages = new Set<string>();

const isValidImage = (img: any): boolean => {
  return (
    Boolean(img) &&
    typeof img === "object" &&
    !(img instanceof Promise) &&
    typeof (img as any).width === "number" &&
    (img as any).width > 0 &&
    typeof (img as any).height === "number" &&
    (img as any).height > 0
  );
};
let mapState = 0;
let editDrawItems = false;
let showNodeInfo = false;
let hoveredLineId = "";
let hoveredDevicePort: { netId: string; slot: ResolvedPortSlot } | null = null;
let hasAnimatedLines = false;

export const refreshDeviceCatalog = async (modelId?: string) => {
  invalidateDeviceImageCache(modelId || null);
  await loadDeviceCatalogCache(true, publicDashboardKey);
  mapRedraw = true;
};
let activeLayerFilter = "all";

export const setMapLayerFilter = (layer: string) => {
  activeLayerFilter = (layer || "all").toLowerCase();
  mapRedraw = true;
};

export const getMapLayerFilter = (): string => activeLayerFilter;

let _mapP5: P5 | undefined = undefined;
let scale = 1.0;
let mapConf: any = undefined;
let portImage: any = undefined;

const isDark = (): boolean => {
  return typeof document !== "undefined" && (document.documentElement.classList.contains("dark") || readOnly);
};

let mapInitGen = 0;

let mapInteracting = false;
let mapMutationGen = 0;
let pendingPositionSaves = 0;
const activeDraggedNodes = new Set<string>();
const activeDraggedItems = new Set<string>();
let activeDraggedNetwork = "";
const savingNodePositions = new Map<string, { x: number; y: number; token: number }>();
const savingItemPositions = new Map<string, { x: number; y: number; token: number }>();
const savingNetworkPositions = new Map<string, { x: number; y: number; token: number }>();

export const isMapInteracting = (): boolean => {
  return mapInteracting || pendingPositionSaves > 0;
};

export const getMapMutationGen = (): number => {
  return mapMutationGen;
};

const trackNodePositionsSave = (list: { ID: string; X: number; Y: number }[]): Promise<any> => {
  const token = ++mapMutationGen;
  pendingPositionSaves++;
  list.forEach((p) => {
    if (p.ID) {
      savingNodePositions.set(p.ID, { x: p.X, y: p.Y, token });
    }
  });
  return updateNodePositions(list)
    .catch(console.error)
    .finally(() => {
      pendingPositionSaves = Math.max(0, pendingPositionSaves - 1);
      list.forEach((p) => {
        const cur = savingNodePositions.get(p.ID);
        if (cur && cur.token === token) {
          savingNodePositions.delete(p.ID);
        }
      });
    });
};

const trackDrawItemSave = (id: string, item: any): Promise<any> => {
  const token = ++mapMutationGen;
  pendingPositionSaves++;
  const ix = item.x ?? item.X ?? 0;
  const iy = item.y ?? item.Y ?? 0;
  savingItemPositions.set(id, { x: ix, y: iy, token });
  return saveDrawItem(item)
    .catch(console.error)
    .finally(() => {
      pendingPositionSaves = Math.max(0, pendingPositionSaves - 1);
      const cur = savingItemPositions.get(id);
      if (cur && cur.token === token) {
        savingItemPositions.delete(id);
      }
    });
};

const trackNetworkSave = (id: string, net: any): Promise<any> => {
  const token = ++mapMutationGen;
  pendingPositionSaves++;
  const nx = net.x ?? net.X ?? 0;
  const ny = net.y ?? net.Y ?? 0;
  savingNetworkPositions.set(id, { x: nx, y: ny, token });
  return saveNetwork(net)
    .catch(console.error)
    .finally(() => {
      pendingPositionSaves = Math.max(0, pendingPositionSaves - 1);
      const cur = savingNetworkPositions.get(id);
      if (cur && cur.token === token) {
        savingNetworkPositions.delete(id);
      }
    });
};

export const initMAP = async (div: HTMLElement, cb: any) => {
  const gen = ++mapInitGen;
  try {
    mapConf = await fetchMapConf();
    if (gen !== mapInitGen) return;
  } catch {
    if (gen !== mapInitGen) return;
    mapConf = { MapSize: 0, IconSize: 3 };
  }
  switch (mapConf?.MapSize) {
    case 1:
      mapSizeX = 2894;
      mapSizeY = 4093;
      break;
    case 2:
      mapSizeX = 4093;
      mapSizeY = 2894;
      break;
    default:
      mapSizeX = window.screen.width > 4000 ? 5000 : 2500;
      mapSizeY = 5000;
  }

  mapCallBack = cb;
  readOnly = false;
  mapRedraw = false;
  if (_mapP5 != undefined) {
    return;
  }
  div.oncontextmenu = (e) => {
    e.preventDefault();
  };
  ensureFontsReady();
  _mapP5 = new P5(mapMain, div);
};

export const resetMap = () => {
  mapInitGen++;
  if (_mapP5) {
    _mapP5.remove();
    _mapP5 = undefined;
  }
  publicPreloadedData = null;
  publicDashboardKey = "";
  readOnly = false;
  lastBackImagePath = "";
  _backImage = undefined;
  portImage = undefined;
  imageMap.clear();
  loadingImages.clear();
  mapInteracting = false;
  pendingPositionSaves = 0;
  activeDraggedNodes.clear();
  activeDraggedItems.clear();
  activeDraggedNetwork = "";
  savingNodePositions.clear();
  savingItemPositions.clear();
  savingNetworkPositions.clear();
};

let publicPreloadedData: any = null;
let mdiFontReady = false;

// Global font readiness listener
if (typeof document !== "undefined" && (document as any).fonts) {
  (document as any).fonts.ready.then(() => {
    mdiFontReady = true;
    mapRedraw = true;
    if (_mapP5) {
      try {
        _mapP5.redraw();
      } catch {}
    }
  });
  if ((document as any).fonts.addEventListener) {
    (document as any).fonts.addEventListener("loadingdone", () => {
      mdiFontReady = true;
      mapRedraw = true;
      if (_mapP5) {
        try {
          _mapP5.redraw();
        } catch {}
      }
    });
  }
}

export const ensureFontsReady = async (): Promise<boolean> => {
  if (mdiFontReady) return true;
  if (typeof document === "undefined" || !(document as any).fonts) {
    mdiFontReady = true;
    return true;
  }
  try {
    // Note: MDI webfont contains glyphs only in PUA (0xF0000+), NOT 0x20 space.
    // We must pass a valid glyph codepoint (\uF0379) for fonts.load and fonts.check.
    await (document as any).fonts.load('16px "Material Design Icons"', "\uF0379");
    await (document as any).fonts.ready;
    if ((document as any).fonts.check('16px "Material Design Icons"', "\uF0379")) {
      mdiFontReady = true;
    }
  } catch (e) {
    console.warn("ensureFontsReady warn:", e);
  }
  if (!mdiFontReady && (document as any).fonts.check) {
    mdiFontReady = (document as any).fonts.check('16px "Material Design Icons"', "\uF0379");
  }
  if (mdiFontReady) {
    mapRedraw = true;
    if (_mapP5) {
      try {
        _mapP5.redraw();
      } catch {}
    }
  }
  return mdiFontReady;
};

const updateDrawItemImages = (dark: boolean) => {
  const backColor = dark ? "rgb(23,23,23)" : "rgb(252,252,252)";

  for (const k in items) {
    const it = items[k];
    switch (it.type) {
      case 2:
      case 4: {
        const displayText = it.formatted_text || (it as any).FormattedText || it.text || (it as any).Text || (it.type === 4 ? "No Value" : "Empty");
        const textLen = Math.max(displayText.length, 4);
        const sz = it.size || 14;
        it.w = (it.w && it.w > 0) ? it.w : sz * textLen;
        it.h = (it.h && it.h > 0) ? it.h : sz;
        (it as any).W = it.w;
        (it as any).H = it.h;
        if (imageMap.has(k)) {
          imageMap.delete(k);
        }
        break;
      }
      case 3: {
        if (it.path && _mapP5) {
          let itemImgUrl = it.path;
          if (readOnly && publicDashboardKey) {
            const fileName = it.path.split("/").pop() || it.path;
            itemImgUrl = `/api/public/dashboard/${encodeURIComponent(publicDashboardKey)}/image/${encodeURIComponent(fileName)}`;
          } else if (!itemImgUrl.startsWith("http") && !itemImgUrl.startsWith("/") && !itemImgUrl.startsWith("data:")) {
            itemImgUrl = `/api/map/image/${itemImgUrl}`;
          }
          const loadKey = `item_path_${k}_${itemImgUrl}`;
          if (!imageMap.has(k) && !loadingImages.has(loadKey)) {
            loadingImages.add(loadKey);
            _mapP5.loadImage(
              itemImgUrl,
              (loaded) => {
                imageMap.set(k, loaded);
                loadingImages.delete(loadKey);
                mapRedraw = true;
              },
              () => {
                if (readOnly && publicDashboardKey) {
                  const fileName = it.path!.split("/").pop() || it.path!;
                  _mapP5?.loadImage(
                    `/public/api/dashboard/${encodeURIComponent(publicDashboardKey)}/image/${encodeURIComponent(fileName)}`,
                    (fallbackLoaded) => {
                      imageMap.set(k, fallbackLoaded);
                      loadingImages.delete(loadKey);
                      mapRedraw = true;
                    },
                    () => {
                      loadingImages.delete(loadKey);
                    }
                  );
                } else {
                  loadingImages.delete(loadKey);
                }
              }
            );
          }
        }
        break;
      }
      case 5: {
        const sz = it.size || 16;
        it.w = sz * 10;
        it.h = sz * 10;
        (it as any).W = it.w;
        (it as any).H = it.h;
        const dataUrl = classicGauge(it.text || "", it.color || "#00d2ff", it.value || 0, sz, dark);
        const loadKey = `item_data_${k}_${dataUrl}`;
        if (!loadingImages.has(loadKey) && _mapP5) {
          loadingImages.add(loadKey);
          _mapP5.loadImage(
            dataUrl,
            (loaded) => {
              imageMap.set(k, loaded);
              loadingImages.delete(loadKey);
              mapRedraw = true;
            },
            () => {
              loadingImages.delete(loadKey);
            }
          );
        }
        break;
      }
      case 6: {
        const gh = it.h || 120;
        it.h = gh;
        it.w = gh;
        (it as any).W = it.w;
        (it as any).H = it.h;
        const dataUrl = gauge(it.text || "", it.value || 0, backColor);
        const loadKey = `item_data_${k}_${dataUrl}`;
        if (!loadingImages.has(loadKey) && _mapP5) {
          loadingImages.add(loadKey);
          _mapP5.loadImage(
            dataUrl,
            (loaded) => {
              imageMap.set(k, loaded);
              loadingImages.delete(loadKey);
              mapRedraw = true;
            },
            () => {
              loadingImages.delete(loadKey);
            }
          );
        }
        break;
      }
      case 7: {
        const bh = it.h || 80;
        it.h = bh;
        it.w = bh * 4;
        (it as any).W = it.w;
        (it as any).H = it.h;
        const dataUrl = bar(it.text || "", it.color || "white", it.value || 0, backColor);
        const loadKey = `item_data_${k}_${dataUrl}`;
        if (!loadingImages.has(loadKey) && _mapP5) {
          loadingImages.add(loadKey);
          _mapP5.loadImage(
            dataUrl,
            (loaded) => {
              imageMap.set(k, loaded);
              loadingImages.delete(loadKey);
              mapRedraw = true;
            },
            () => {
              loadingImages.delete(loadKey);
            }
          );
        }
        break;
      }
      case 8: {
        const lh = it.h || 80;
        it.h = lh;
        it.w = lh * 4;
        (it as any).W = it.w;
        (it as any).H = it.h;
        const dataUrl = line(it.text || "", it.color || "white", it.values || [], backColor);
        const loadKey = `item_data_${k}_${dataUrl}`;
        if (!loadingImages.has(loadKey) && _mapP5) {
          loadingImages.add(loadKey);
          _mapP5.loadImage(
            dataUrl,
            (loaded) => {
              imageMap.set(k, loaded);
              loadingImages.delete(loadKey);
              mapRedraw = true;
            },
            () => {
              loadingImages.delete(loadKey);
            }
          );
        }
        break;
      }
      case 11: {
        const kpiW = (it.w || 0) > 0 ? it.w! : 220;
        const kpiH = (it.h || 0) > 0 ? it.h! : 84;
        it.w = kpiW;
        it.h = kpiH;
        (it as any).W = it.w;
        (it as any).H = it.h;
        let title = it.text || "";
        if (title.includes("\t")) title = title.split("\t")[0];
        let text = (it as any).formatted_text || (it as any).FormattedText || "";
        if (!text && it.value !== undefined) text = it.value.toFixed(1);
        const dataUrl = kpi(title, text, it.value || 0, it.color || "#00d2ff", it.values || [], dark, it.w, it.h);
        const loadKey = `item_data_${k}_${dataUrl}`;
        if (!loadingImages.has(loadKey) && _mapP5) {
          loadingImages.add(loadKey);
          _mapP5.loadImage(
            dataUrl,
            (loaded) => {
              imageMap.set(k, loaded);
              loadingImages.delete(loadKey);
              mapRedraw = true;
            },
            () => {
              loadingImages.delete(loadKey);
            }
          );
        }
        break;
      }
    }
  }
};

export const initPublicMAP = async (div: HTMLElement, mapData: any, key: string = "") => {
  const gen = ++mapInitGen;
  readOnly = true;
  if (key) {
    publicDashboardKey = key;
  }
  publicPreloadedData = mapData;
  if (mapData?.MapConf) {
    mapConf = mapData.MapConf;
  } else {
    mapConf = { MapSize: 0, IconSize: 3 };
  }
  switch (mapConf?.MapSize) {
    case 1:
      mapSizeX = 2894;
      mapSizeY = 4093;
      break;
    case 2:
      mapSizeX = 4093;
      mapSizeY = 2894;
      break;
    default:
      mapSizeX = typeof window !== "undefined" && window.screen.width > 4000 ? 5000 : 2500;
      mapSizeY = 5000;
  }

  mapCallBack = () => {};
  mapRedraw = false;
  if (_mapP5 != undefined) {
    updatePublicMAP(mapData, key);
    return;
  }
  div.oncontextmenu = (e) => {
    e.preventDefault();
  };

  // Wait for font to prevent rendering fallback tofu glyphs
  await ensureFontsReady();
  if (gen !== mapInitGen || !div.isConnected) {
    return;
  }
  readOnly = true;
  publicPreloadedData = mapData;

  if (typeof document !== "undefined" && (document as any).fonts) {
    (document as any).fonts.ready.then(() => {
      mapRedraw = true;
      if (_mapP5) {
        try {
          _mapP5.redraw();
        } catch {}
      }
    });
  }
  _mapP5 = new P5(mapMain, div);
};

export const updatePublicMAP = (mapData: any, key: string = "") => {
  if (!mapData) return;
  publicPreloadedData = mapData;
  readOnly = true;
  if (key) {
    publicDashboardKey = key;
  }
  if (!mdiFontReady) {
    ensureFontsReady();
  }

  if (mapData.MapConf) {
    mapConf = mapData.MapConf;
  }
  switch (mapConf?.MapSize) {
    case 1:
      mapSizeX = 2894;
      mapSizeY = 4093;
      break;
    case 2:
      mapSizeX = 4093;
      mapSizeY = 2894;
      break;
    default:
      mapSizeX = typeof window !== "undefined" && window.screen.width > 4000 ? 5000 : 2500;
      mapSizeY = 5000;
  }
  if (_mapP5 && (_mapP5.width !== mapSizeX || _mapP5.height !== mapSizeY)) {
    _mapP5.resizeCanvas(mapSizeX, mapSizeY);
  }
  const z = mapConf?.IconSize ?? (mapConf?.icon_size ?? 24);
  if (z <= 5) {
    iconSize = 8 + z * 8;
    fontSize = 6 + z * 2;
  } else {
    iconSize = z;
    fontSize = (mapConf as any)?.FontSize || (mapConf as any)?.font_size || Math.max(10, Math.min(16, Math.round(z * 0.45)));
  }

  // Nodes
  nodes = {};
  const rawNodes = mapData.Nodes || {};
  if (Array.isArray(rawNodes)) {
    rawNodes.forEach((n: any) => {
      const id = n.id || n.ID || '';
      if (id) {
        checkNodePos(n);
        nodes[id] = n;
      }
    });
  } else {
    for (const [id, n] of Object.entries(rawNodes)) {
      const nodeObj: any = n;
      if (id && nodeObj) {
        if (!nodeObj.id) nodeObj.id = id;
        checkNodePos(nodeObj);
        nodes[id] = nodeObj;
      }
    }
  }

  // Lines
  lines = Array.isArray(mapData.Lines) ? mapData.Lines : [];

  // Items (normalized)
  items = {};
  const rawItems = mapData.Items || {};
  if (Array.isArray(rawItems)) {
    rawItems.forEach((it: any) => {
      const normalized = normalizeDrawItem(it);
      if (normalized.id) {
        checkItemPos(normalized);
        items[normalized.id] = normalized;
      }
    });
  } else {
    for (const [id, it] of Object.entries(rawItems)) {
      if (id && it) {
        const itemObj: any = { ...it, id: (it as any).id || (it as any).ID || id };
        const normalized = normalizeDrawItem(itemObj);
        checkItemPos(normalized);
        items[normalized.id] = normalized;
      }
    }
  }

  // Networks
  networks = {};
  const rawNetworks = mapData.Networks || {};
  if (Array.isArray(rawNetworks)) {
    rawNetworks.forEach((net: any) => {
      const id = net.id || net.ID || '';
      if (id) {
        checkNetworkPos(net);
        networks[id] = net;
      }
    });
  } else {
    for (const [id, net] of Object.entries(rawNetworks)) {
      const netObj: any = net;
      if (id && netObj) {
        if (!netObj.id) netObj.id = id;
        checkNetworkPos(netObj);
        networks[id] = netObj;
      }
    }
  }

  // Custom Icons
  if (mapData.Icons && Array.isArray(mapData.Icons)) {
    setCustomIcons(mapData.Icons);
  }

  // Node Images
  for (const k in nodes) {
    const imgKey = nodes[k].image || (nodes[k] as any).Image;
    if (imgKey && !imageMap.has(imgKey) && !loadingImages.has(imgKey) && _mapP5) {
      const imgData = getIconImage(imgKey);
      if (imgData) {
        loadingImages.add(imgKey);
        _mapP5.loadImage(
          imgData,
          (loaded) => {
            imageMap.set(imgKey, loaded);
            loadingImages.delete(imgKey);
            mapRedraw = true;
          },
          () => {
            loadingImages.delete(imgKey);
          }
        );
      }
    }
  }

  // Port image for network switches
  if (!portImage && _mapP5 && !loadingImages.has("portImage")) {
    loadingImages.add("portImage");
    _mapP5.loadImage(
      portImgUrl,
      (loaded) => {
        portImage = loaded;
        loadingImages.delete("portImage");
        mapRedraw = true;
      },
      () => {
        loadingImages.delete("portImage");
      }
    );
  }

  // Update draw item images (KPI, gauges, line, bar, image)
  _setMapState();
  updateDrawItemImages(isDark());

  // Background Image for public map
  const bi = mapData.BackImage || mapData.MapConf?.BackImage;
  if (bi) {
    backImage = bi;
    if (bi.Path && (bi.Path !== lastBackImagePath || !_backImage) && _mapP5) {
      lastBackImagePath = bi.Path;
      let imgUrl = bi.Path;
      if (bi.Path.startsWith("data:") || bi.Path.startsWith("http://") || bi.Path.startsWith("https://")) {
        imgUrl = bi.Path;
      } else if (publicDashboardKey) {
        const fileName = bi.Path.split("/").pop() || bi.Path;
        imgUrl = `/api/public/dashboard/${encodeURIComponent(publicDashboardKey)}/image/${encodeURIComponent(fileName)}`;
      } else if (!imgUrl.startsWith("/")) {
        imgUrl = `/api/map/image/${imgUrl}`;
      }
      loadingImages.add("backimage");
      _mapP5.loadImage(
        imgUrl,
        (img) => {
          _backImage = img;
          loadingImages.delete("backimage");
          mapRedraw = true;
        },
        () => {
          if (_mapP5 && publicDashboardKey) {
            const fileName = bi.Path.split("/").pop() || bi.Path;
            _mapP5.loadImage(
              `/public/api/dashboard/${encodeURIComponent(publicDashboardKey)}/image/${encodeURIComponent(fileName)}`,
              (img2) => {
                _backImage = img2;
                loadingImages.delete("backimage");
                mapRedraw = true;
              },
              () => {
                _mapP5?.loadImage(
                  `/backimage?t=${Date.now()}`,
                  (fcImg) => {
                    _backImage = fcImg;
                    loadingImages.delete("backimage");
                    mapRedraw = true;
                  },
                  () => {
                    loadingImages.delete("backimage");
                  }
                );
              }
            );
          } else {
            loadingImages.delete("backimage");
          }
        }
      );
    }
  } else {
    lastBackImagePath = "";
    _backImage = undefined;
  }

  mapRedraw = true;
  if (_mapP5) {
    try {
      _mapP5.redraw();
    } catch {}
  }
};

export const reloadBackImage = () => {
  lastBackImagePath = "";
  _backImage = undefined;
  mapRedraw = true;
};

export const getMapSize = () => ({
  width: mapSizeX,
  height: mapSizeY,
});

export const getNodeBounds = () => {
  const halfW = Math.max(Math.round((iconSize + 24) / 2), 36);
  const topH = Math.max(Math.round(iconSize / 2 + 14), 32);
  const bottomH = Math.max(Math.round(iconSize / 2 + fontSize * 2 + 24), 56);
  return { halfW, topH, bottomH };
};

export const checkNodePos = (n: any) => {
  const { halfW, topH, bottomH } = getNodeBounds();
  const curX = typeof n.x === "number" ? n.x : (typeof n.X === "number" ? n.X : halfW);
  const curY = typeof n.y === "number" ? n.y : (typeof n.Y === "number" ? n.Y : topH);

  let nx = curX;
  let ny = curY;

  if (nx < halfW) nx = halfW;
  if (nx > mapSizeX - halfW) nx = mapSizeX - halfW;
  if (ny < topH) ny = topH;
  if (ny > mapSizeY - bottomH) ny = mapSizeY - bottomH;

  n.x = Math.round(nx);
  n.X = n.x;
  n.y = Math.round(ny);
  n.Y = n.y;
};

export const checkItemPos = (i: any) => {
  const iw = i.w || (i as any).W || 120;
  const ih = i.h || (i as any).H || 40;
  const curX = typeof i.x === "number" ? i.x : (typeof i.X === "number" ? i.X : 8);
  const curY = typeof i.y === "number" ? i.y : (typeof i.Y === "number" ? i.Y : 8);

  let ix = curX;
  let iy = curY;

  if (ix < 8) ix = 8;
  if (iy < 8) iy = 8;
  if (ix > mapSizeX - iw - 8) ix = mapSizeX - iw - 8;
  if (iy > mapSizeY - ih - 8) iy = mapSizeY - ih - 8;

  i.x = Math.round(ix);
  i.X = i.x;
  i.y = Math.round(iy);
  i.Y = i.y;
};

export const checkNetworkPos = (net: any) => {
  const nw = net.w || (net as any).W || 320;
  const nh = net.h || (net as any).H || 140;
  const curX = typeof net.x === "number" ? net.x : (typeof net.X === "number" ? net.X : 8);
  const curY = typeof net.y === "number" ? net.y : (typeof net.Y === "number" ? net.Y : 8);

  let nx = curX;
  let ny = curY;

  if (nx < 8) nx = 8;
  if (ny < 8) ny = 8;
  if (nx > mapSizeX - nw - 8) nx = mapSizeX - nw - 8;
  if (ny > mapSizeY - nh - 8) ny = mapSizeY - nh - 8;

  net.x = Math.round(nx);
  net.X = net.x;
  net.y = Math.round(ny);
  net.Y = net.y;
};

export interface MapPreloadedData {
  nodes?: NodeEnt[];
  lines?: LineEnt[];
  networks?: NetworkEnt[];
  drawItems?: DrawItemEnt[];
  customIcons?: any[];
  mapConf?: any;
  backImage?: any;
  skipStatic?: boolean;
}

export const updateMAP = async (preloaded?: MapPreloadedData) => {
  if (readOnly) {
    if (publicPreloadedData) {
      updatePublicMAP(publicPreloadedData, publicDashboardKey);
    }
    return;
  }
  if (!_mapP5) return;
  try {
    _mapP5.loop();
  } catch {}
  const dark = isDark();

  const shouldFetchStatic = !preloaded?.skipStatic || !mapConf;
  const [
    fetchedMapConf,
    nodeList,
    lineList,
    itemList,
    netList,
    iconListRes,
    fetchedBackImage,
  ] = await Promise.all([
    preloaded?.mapConf !== undefined
      ? Promise.resolve(preloaded.mapConf)
      : shouldFetchStatic
        ? fetchMapConf().catch(() => null)
        : Promise.resolve(mapConf),
    preloaded?.nodes !== undefined ? Promise.resolve(preloaded.nodes) : fetchNodes(),
    preloaded?.lines !== undefined ? Promise.resolve(preloaded.lines) : fetchLines(),
    preloaded?.drawItems !== undefined ? Promise.resolve(preloaded.drawItems) : fetchDrawItems(),
    preloaded?.networks !== undefined ? Promise.resolve(preloaded.networks) : fetchNetworks(),
    preloaded?.customIcons !== undefined
      ? Promise.resolve(preloaded.customIcons)
      : shouldFetchStatic
        ? fetchCustomIcons().catch(() => [])
        : Promise.resolve(null),
    preloaded?.backImage !== undefined
      ? Promise.resolve(preloaded.backImage)
      : shouldFetchStatic
        ? fetchBackImage().catch(() => null)
        : Promise.resolve(backImage),
  ]);
  loadDeviceCatalogCache(false, publicDashboardKey)
    .then(() => {
      mapRedraw = true;
    })
    .catch(() => {});

  if (fetchedMapConf) {
    mapConf = fetchedMapConf;
  } else if (!mapConf) {
    mapConf = { IconSize: 3, MapSize: 0 };
  }

  switch (mapConf?.MapSize) {
    case 1:
      mapSizeX = 2894;
      mapSizeY = 4093;
      break;
    case 2:
      mapSizeX = 4093;
      mapSizeY = 2894;
      break;
    default:
      mapSizeX = typeof window !== "undefined" && window.screen.width > 4000 ? 5000 : 2500;
      mapSizeY = 5000;
  }
  if (_mapP5 && (_mapP5.width !== mapSizeX || _mapP5.height !== mapSizeY)) {
    _mapP5.resizeCanvas(mapSizeX, mapSizeY);
  }
  const z = mapConf?.IconSize ?? (mapConf?.icon_size ?? 24);
  if (z <= 5) {
    iconSize = 8 + z * 8;
    fontSize = 6 + z * 2;
  } else {
    iconSize = z;
    fontSize = (mapConf as any)?.FontSize || (mapConf as any)?.font_size || Math.max(10, Math.min(16, Math.round(z * 0.45)));
  }

  try {
    const prevNodes = nodes;
    const prevItems = items;
    const prevNetworks = networks;

    nodes = {};
    nodeList.forEach((n) => {
      const id = n.id || (n as any).ID || '';
      if (id) {
        if (activeDraggedNodes.has(id) && prevNodes[id]) {
          const px = prevNodes[id].x ?? (prevNodes[id] as any).X;
          const py = prevNodes[id].y ?? (prevNodes[id] as any).Y;
          if (typeof px === "number" && typeof py === "number") {
            n.x = px;
            (n as any).X = px;
            n.y = py;
            (n as any).Y = py;
          }
        } else {
          const saved = savingNodePositions.get(id);
          if (saved) {
            n.x = saved.x;
            (n as any).X = saved.x;
            n.y = saved.y;
            (n as any).Y = saved.y;
          }
        }
        checkNodePos(n);
        nodes[id] = n;
      }
    });

    lines = lineList;

    items = {};
    itemList.forEach((item) => {
      const id = item.id || (item as any).ID || '';
      if (id) {
        if (activeDraggedItems.has(id) && prevItems[id]) {
          const px = prevItems[id].x ?? (prevItems[id] as any).X;
          const py = prevItems[id].y ?? (prevItems[id] as any).Y;
          if (typeof px === "number" && typeof py === "number") {
            item.x = px;
            (item as any).X = px;
            item.y = py;
            (item as any).Y = py;
          }
        } else {
          const saved = savingItemPositions.get(id);
          if (saved) {
            item.x = saved.x;
            (item as any).X = saved.x;
            item.y = saved.y;
            (item as any).Y = saved.y;
          }
        }
        checkItemPos(item);
        items[id] = item;
      }
    });

    networks = {};
    netList.forEach((net) => {
      const id = net.id || (net as any).ID || '';
      if (id) {
        if (activeDraggedNetwork === id && prevNetworks[id]) {
          const px = prevNetworks[id].x ?? (prevNetworks[id] as any).X;
          const py = prevNetworks[id].y ?? (prevNetworks[id] as any).Y;
          if (typeof px === "number" && typeof py === "number") {
            net.x = px;
            (net as any).X = px;
            net.y = py;
            (net as any).Y = py;
          }
        } else {
          const saved = savingNetworkPositions.get(id);
          if (saved) {
            net.x = saved.x;
            (net as any).X = saved.x;
            net.y = saved.y;
            (net as any).Y = saved.y;
          }
        }
        checkNetworkPos(net);
        networks[id] = net;
      }
    });

    if (iconListRes && iconListRes.length > 0) {
      setCustomIcons(iconListRes);
    }

    for (const k in nodes) {
      const imgKey = nodes[k].image || (nodes[k] as any).Image;
      if (imgKey && !imageMap.has(imgKey) && !loadingImages.has(imgKey) && _mapP5) {
        const imgData = getIconImage(imgKey);
        if (imgData) {
          loadingImages.add(imgKey);
          _mapP5.loadImage(
            imgData,
            (loaded) => {
              imageMap.set(imgKey, loaded);
              loadingImages.delete(imgKey);
              mapRedraw = true;
            },
            () => {
              loadingImages.delete(imgKey);
            }
          );
        }
      }
    }

    try {
      backImage = fetchedBackImage;
      // If backImage has no path but mapConf has BackImage metadata, fallback
      if (!backImage?.Path && (mapConf as any)?.BackImage?.Path) {
        backImage = (mapConf as any).BackImage;
      }
      if (backImage?.Path) {
        if ((backImage.Path !== lastBackImagePath || !_backImage) && _mapP5) {
          lastBackImagePath = backImage.Path;
          let imgUrl = backImage.Path;
          if (!imgUrl.startsWith("http") && !imgUrl.startsWith("/") && !imgUrl.startsWith("data:")) {
            imgUrl = `/api/map/image/${imgUrl}`;
          } else if (imgUrl === "/backimage") {
            imgUrl = `/api/map/image/backimage_map.png`;
          }
          imgUrl = `${imgUrl}?t=${Date.now()}`;
          loadingImages.add("backimage");
          _mapP5.loadImage(
            imgUrl,
            (img) => {
              _backImage = img;
              loadingImages.delete("backimage");
              mapRedraw = true;
            },
            () => {
              if (_mapP5) {
                _mapP5.loadImage(
                  `/api/map/backimage/raw?t=${Date.now()}`,
                  (fallbackImg) => {
                    _backImage = fallbackImg;
                    loadingImages.delete("backimage");
                    mapRedraw = true;
                  },
                  () => {
                    _mapP5?.loadImage(
                      `/backimage?t=${Date.now()}`,
                      (fcImg) => {
                        _backImage = fcImg;
                        loadingImages.delete("backimage");
                        mapRedraw = true;
                      },
                      () => {
                        loadingImages.delete("backimage");
                      }
                    );
                  }
                );
              } else {
                loadingImages.delete("backimage");
              }
            }
          );
        } else {
          // Path unchanged, but position/size might have changed
          mapRedraw = true;
        }
      } else {
        lastBackImagePath = "";
        _backImage = undefined;
        mapRedraw = true;
      }
    } catch {
      // ignore
    }
  } catch (e) {
    console.error("Failed to fetch map elements:", e);
  }

  if (!portImage && _mapP5 && !loadingImages.has("portImage")) {
    loadingImages.add("portImage");
    _mapP5.loadImage(
      portImgUrl,
      (loaded) => {
        portImage = loaded;
        loadingImages.delete("portImage");
        mapRedraw = true;
      },
      () => {
        loadingImages.delete("portImage");
      }
    );
  }

  _setMapState();
  mapRedraw = true;

  updateDrawItemImages(dark);

  mapRedraw = true;
};

export const zoom = (zoomin: boolean) => {
  scale += zoomin ? 0.05 : -0.05;
  if (scale > 3.0) scale = 3.0;
  else if (scale < 0.05) scale = 0.05;
  mapRedraw = true;
};

export const resetZoom = () => {
  scale = 1.0;
  mapRedraw = true;
  if (_mapP5) {
    try {
      _mapP5.redraw();
    } catch {}
  }
};

const _setMapState = () => {
  mapState = 0;
  for (const id in nodes) {
    switch (nodes[id].state) {
      case "high":
      case "error":
        mapState = 2;
        return;
      case "low":
      case "warn":
        mapState = 1;
        break;
    }
  }
};

export const setMapReadOnly = (ro: boolean) => {
  readOnly = ro;
};

export const setShowNodeInfo = (s: boolean) => {
  showNodeInfo = s;
  mapRedraw = true;
};

export const getShowNodeInfo = (): boolean => showNodeInfo;

export const setEditDrawItems = (e: boolean) => {
  editDrawItems = e;
  if (!editDrawItems) {
    selectedDrawItems.length = 0;
  }
  mapRedraw = true;
};

export const getEditDrawItems = (): boolean => editDrawItems;

const getLinePos = (id: string, polling: string) => {
  if (id.startsWith("NET:")) {
    const a = id.split(":");
    if (a.length !== 2) return undefined;
    const net = networks[a[1]];
    if (!net) return undefined;
    const displayMode = net.display_mode || (net as any).DisplayMode || "";
    if (displayMode === "device") {
      const layout = computeDevicePanelLayout(net);
      if (polling && layout.portCoords.has(polling)) {
        return layout.portCoords.get(polling);
      }
      const nx = net.x ?? (net as any).X ?? 0;
      const ny = net.y ?? (net as any).Y ?? 0;
      return {
        X: nx + layout.totalW / 2,
        Y: ny + layout.totalH,
      };
    }
    const ports = net.ports || (net as any).Ports || [];
    let pi = -1;
    if (polling) {
      for (let i = 0; i < ports.length; i++) {
        if ((ports[i].id || (ports[i] as any).ID) === polling) {
          pi = i;
          break;
        }
      }
    }
    // Fallback if port not specified or not found: use first port or center of network
    if (pi < 0) {
      if (ports.length > 0) {
        pi = 0;
      } else {
        const nw = net.w || (net as any).W || 320;
        const nh = net.h || (net as any).H || 140;
        return {
          X: (net.x ?? (net as any).X ?? 0) + nw / 2,
          Y: (net.y ?? (net as any).Y ?? 0) + nh / 2,
        };
      }
    }
    // Port center: port is 40x40 at (X * 45 + 10, Y * 55 + fontSize + 15)
    const px = ((ports[pi].x ?? (ports[pi] as any).X) || 0) * 45 + 10 + 20;
    const py = ((ports[pi].y ?? (ports[pi] as any).Y) || 0) * 55 + fontSize + 15 + 20;
    return {
      X: (net.x ?? (net as any).X ?? 0) + px,
      Y: (net.y ?? (net as any).Y ?? 0) + py,
    };
  }
  if (!nodes[id]) return undefined;
  return {
    X: nodes[id].x ?? (nodes[id] as any).X ?? 0,
    Y: (nodes[id].y ?? (nodes[id] as any).Y ?? 0) + 6,
  };
};

export const grid = async (g: number, test: boolean) => {
  const list: { ID: string; X: number; Y: number }[] = [];
  const mx = Math.ceil(mapSizeX / g);
  const my = Math.ceil(mapSizeY / g);
  const m = new Array(mx);
  for (let x = 0; x < m.length; x++) {
    m[x] = new Array(my);
    for (let y = 0; y < m[x].length; y++) {
      m[x][y] = false;
    }
  }
  for (const id in nodes) {
    const curX = nodes[id].x ?? (nodes[id] as any).X ?? 0;
    const curY = nodes[id].y ?? (nodes[id] as any).Y ?? 0;
    let x = Math.max(Math.min(Math.ceil((curX * 1.0) / g), mx - 1), 0);
    let y = Math.max(Math.min(Math.ceil((curY * 1.0) / g), my - 1), 0);
    while (m[x] && m[x][y]) {
      x++;
      if (x >= mx) {
        y++;
        x = 0;
        if (y >= my) {
          y = 0;
          break;
        }
      }
    }
    if (m[x]) {
      m[x][y] = true;
    }
    nodes[id].x = x * g;
    nodes[id].y = y * g;
    (nodes[id] as any).X = x * g;
    (nodes[id] as any).Y = y * g;
    list.push({
      ID: id,
      X: x * g,
      Y: y * g,
    });
  }
  if (!test && list.length > 0) {
    await trackNodePositionsSave(list);
  }
  mapRedraw = true;
};

export const horizontal = async (selected: string[]) => {
  if (!selected || selected.length < 2) return;
  selected.sort((a, b) => {
    const ax = nodes[a]?.x ?? (nodes[a] as any)?.X ?? 0;
    const bx = nodes[b]?.x ?? (nodes[b] as any)?.X ?? 0;
    return ax - bx;
  });
  const id0 = selected[0];
  const x0 = nodes[id0]?.x ?? (nodes[id0] as any)?.X ?? 0;
  const x1 = nodes[selected[1]]?.x ?? (nodes[selected[1]] as any)?.X ?? 0;
  let dx = x1 - x0;
  if (dx < 60) dx = 60;
  let prevX = x0;
  const y0 = nodes[id0]?.y ?? (nodes[id0] as any)?.Y ?? 0;

  const list: { ID: string; X: number; Y: number }[] = [];
  for (let i = 1; i < selected.length; i++) {
    const id = selected[i];
    if (nodes[id]) {
      nodes[id].y = y0;
      nodes[id].Y = y0;
      prevX = prevX + dx;
      nodes[id].x = prevX;
      nodes[id].X = prevX;
      checkNodePos(nodes[id]);
      list.push({
        ID: id,
        X: prevX,
        Y: y0,
      });
    }
  }
  if (list.length > 0) {
    await trackNodePositionsSave(list);
  }
  mapRedraw = true;
};

export const vertical = async (selected: string[]) => {
  if (!selected || selected.length < 2) return;
  selected.sort((a, b) => {
    const ay = nodes[a]?.y ?? (nodes[a] as any)?.Y ?? 0;
    const by = nodes[b]?.y ?? (nodes[b] as any)?.Y ?? 0;
    return ay - by;
  });
  const id0 = selected[0];
  const y0 = nodes[id0]?.y ?? (nodes[id0] as any)?.Y ?? 0;
  const y1 = nodes[selected[1]]?.y ?? (nodes[selected[1]] as any)?.Y ?? 0;
  let dy = y1 - y0;
  if (dy < 60) dy = 60;
  let prevY = y0;
  const x0 = nodes[id0]?.x ?? (nodes[id0] as any)?.X ?? 0;

  const list: { ID: string; X: number; Y: number }[] = [];
  for (let i = 1; i < selected.length; i++) {
    const id = selected[i];
    if (nodes[id]) {
      nodes[id].x = x0;
      nodes[id].X = x0;
      prevY = prevY + dy;
      nodes[id].y = prevY;
      nodes[id].Y = prevY;
      checkNodePos(nodes[id]);
      list.push({
        ID: id,
        X: x0,
        Y: prevY,
      });
    }
  }
  if (list.length > 0) {
    await trackNodePositionsSave(list);
  }
  mapRedraw = true;
};

export const circle = async (selected: string[]) => {
  if (!selected || selected.length < 2) return;
  selected.sort((a, b) => {
    const ax = nodes[a]?.x ?? (nodes[a] as any)?.X ?? 0;
    const bx = nodes[b]?.x ?? (nodes[b] as any)?.X ?? 0;
    return ax - bx;
  });
  const c = 80 * selected.length;
  const r = Math.min(Math.trunc(c / Math.PI / 2), mapSizeX / 2 - 80);
  const cx = (nodes[selected[0]]?.x ?? (nodes[selected[0]] as any)?.X ?? 0) + r;
  let cy = nodes[selected[0]]?.y ?? (nodes[selected[0]] as any)?.Y ?? 0;
  if (cy - r < 0) cy = 40 + r;

  const list: { ID: string; X: number; Y: number }[] = [];
  for (let i = 0; i < selected.length; i++) {
    const id = selected[i];
    if (nodes[id]) {
      const d = 180 - i * (360 / selected.length);
      const a = (d * Math.PI) / 180;
      const nx = Math.trunc(r * Math.cos(a) + cx);
      const ny = Math.trunc(r * Math.sin(a) + cy);
      nodes[id].x = nx;
      nodes[id].X = nx;
      nodes[id].y = ny;
      nodes[id].Y = ny;
      checkNodePos(nodes[id]);
      list.push({
        ID: id,
        X: nx,
        Y: ny,
      });
    }
  }
  if (list.length > 0) {
    await trackNodePositionsSave(list);
  }
  mapRedraw = true;
};

const mapMain = (p5: P5) => {
  _mapP5 = p5;
  let startMouseX = 0;
  let startMouseY = 0;
  let lastMouseX = 0;
  let lastMouseY = 0;
  let dragMode = 0; // 0: None, 1: Select box, 2: Move elements, 3: Selection finished
  let oldDark = isDark();
  let draggedNetwork = "";
  const draggedNodes: string[] = [];
  const draggedItems: string[] = [];
  let clickInCanvas = false;

  p5.setup = () => {
    _mapP5 = p5;
    const c = p5.createCanvas(mapSizeX, mapSizeY);
    c.mousePressed(canvasMousePressed);
    c.elt.addEventListener("contextmenu", handleCanvasContextMenu);
    c.elt.addEventListener("mousemove", handleCanvasMouseMove);
    c.elt.addEventListener("mouseleave", handleCanvasMouseLeave);
    const parentEl = (p5 as any)._userNode as HTMLElement | undefined;
    if (parentEl) {
      parentEl.addEventListener("contextmenu", handleCanvasContextMenu);
    }
    p5.frameRate(30);
    p5.strokeWeight(1);
    p5.textFont("Roboto, sans-serif");
    if (readOnly || publicPreloadedData) {
      if (publicPreloadedData) {
        updatePublicMAP(publicPreloadedData, publicDashboardKey);
      }
    } else {
      updateMAP();
    }
  };

  const handleCanvasContextMenu = (e: MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (readOnly) return false;

    const canvasEl = ((p5 as any).canvas as HTMLCanvasElement) || ((p5 as any)._userNode?.querySelector("canvas") as HTMLCanvasElement);
    const rect = canvasEl ? canvasEl.getBoundingClientRect() : { left: 0, top: 0 };
    const clickX = e.clientX - rect.left;
    const clickY = e.clientY - rect.top;
    const mx = Math.max(0, Math.min(mapSizeX, Math.round(clickX / scale)));
    const my = Math.max(0, Math.min(mapSizeY, Math.round(clickY / scale)));

    // 1. Multiple nodes selected: format menu
    if (selectedNodes.length > 1) {
      if (mapCallBack) {
        mapCallBack({
          type: "formatNodes",
          Cmd: "formatNodes",
          Nodes: [...selectedNodes],
          x: e.clientX,
          y: e.clientY,
          mapX: mx,
          mapY: my,
        });
      }
      return false;
    }

    // 2. Hit test single node
    let hitNodeId = "";
    for (const k in nodes) {
      const n = nodes[k];
      const nid = n.id || (n as any).ID;
      const nx = n.x ?? (n as any).X ?? 0;
      const ny = n.y ?? (n as any).Y ?? 0;
      const r = Math.max(iconSize / 2 + 10, 24);
      if (mx >= nx - r && mx <= nx + r && my >= ny - r && my <= ny + r) {
        hitNodeId = nid;
        break;
      }
    }

    if (hitNodeId) {
      selectedNodes.length = 0;
      selectedNodes.push(hitNodeId);
      selectedDrawItems.length = 0;
      selectedNetwork = "";
      selectedNetworkPort = "";
      mapRedraw = true;
      if (mapCallBack) {
        mapCallBack({
          type: "contextmenu",
          Cmd: "contextMenu",
          Node: hitNodeId,
          nodeId: hitNodeId,
          DrawItem: "",
          itemId: "",
          Network: "",
          networkId: "",
          x: e.clientX,
          y: e.clientY,
          mapX: mx,
          mapY: my,
        });
      }
      return false;
    }

    // 3. Hit test draw items
    let hitItemId = "";
    for (const k in items) {
      const it = items[k];
      const iid = it.id || (it as any).ID;
      const ix = it.x ?? (it as any).X ?? 0;
      const iy = it.y ?? (it as any).Y ?? 0;
      const iw = it.w || (it as any).W || 120;
      const ih = it.h || (it as any).H || 40;
      if (mx >= ix - 5 && mx <= ix + iw + 5 && my >= iy - 5 && my <= iy + ih + 5) {
        hitItemId = iid;
        break;
      }
    }

    if (hitItemId) {
      selectedDrawItems.length = 0;
      selectedDrawItems.push(hitItemId);
      selectedNodes.length = 0;
      selectedNetwork = "";
      selectedNetworkPort = "";
      mapRedraw = true;
      if (mapCallBack) {
        mapCallBack({
          type: "contextmenu",
          Cmd: "contextMenu",
          Node: "",
          nodeId: "",
          DrawItem: hitItemId,
          itemId: hitItemId,
          Network: "",
          networkId: "",
          x: e.clientX,
          y: e.clientY,
          mapX: mx,
          mapY: my,
        });
      }
      return false;
    }

    // 4. Hit test networks
    let hitNetId = "";
    for (const k in networks) {
      const net = networks[k];
      const nid = net.id || (net as any).ID;
      const nx = net.x ?? (net as any).X ?? 0;
      const ny = net.y ?? (net as any).Y ?? 0;
      const nw = net.w || (net as any).W || 320;
      const nh = net.h || (net as any).H || 140;
      if (mx >= nx && mx <= nx + nw && my >= ny && my <= ny + nh) {
        hitNetId = nid;
        break;
      }
    }

    if (hitNetId) {
      selectedNetwork = hitNetId;
      selectedNetworkPort = "";
      selectedNodes.length = 0;
      selectedDrawItems.length = 0;
      mapRedraw = true;
      if (mapCallBack) {
        mapCallBack({
          type: "contextmenu",
          Cmd: "contextMenu",
          Node: "",
          nodeId: "",
          DrawItem: "",
          itemId: "",
          Network: hitNetId,
          networkId: hitNetId,
          x: e.clientX,
          y: e.clientY,
          mapX: mx,
          mapY: my,
        });
      }
      return false;
    }

    // 4.5 Hit test lines
    const hitLine = hitTestLine(mx, my);
    if (hitLine) {
      const lid = hitLine.id || (hitLine as any).ID || "";
      hoveredLineId = lid;
      selectedNodes.length = 0;
      selectedDrawItems.length = 0;
      selectedNetwork = "";
      selectedNetworkPort = "";
      mapRedraw = true;
      if (mapCallBack) {
        mapCallBack({
          type: "contextmenu",
          Cmd: "lineContextMenu",
          lineId: lid,
          line: hitLine,
          x: e.clientX,
          y: e.clientY,
          mapX: mx,
          mapY: my,
        });
      }
      return false;
    }

    // 5. Empty map canvas
    selectedNodes.length = 0;
    selectedDrawItems.length = 0;
    selectedNetwork = "";
    selectedNetworkPort = "";
    mapRedraw = true;
    if (mapCallBack) {
      mapCallBack({
        type: "contextmenu",
        Cmd: "contextMenu",
        Node: "",
        nodeId: "",
        DrawItem: "",
        itemId: "",
        Network: "",
        networkId: "",
        x: e.clientX,
        y: e.clientY,
        mapX: mx,
        mapY: my,
      });
    }
    return false;
  };

  p5.draw = () => {
    const dark = isDark();
    if (dark !== oldDark) {
      mapRedraw = true;
      oldDark = dark;
    }
    if (!mapRedraw && !hasAnimatedLines) return;
    mapRedraw = false;

    try {
      p5.clear();
      p5.background(dark ? p5.color(11, 19, 41) : p5.color(252));

      p5.push();
      if (scale !== 1.0) {
        p5.scale(scale);
      }

      // Draw background image if configured
      if (isValidImage(_backImage)) {
        if (backImage.Width > 0 && backImage.Height > 0) {
          p5.image(_backImage, backImage.X || 0, backImage.Y || 0, backImage.Width, backImage.Height);
        } else {
          p5.image(_backImage, backImage.X || 0, backImage.Y || 0);
        }
      }

      // 1. Draw draw items (background layers)
      drawItems(p5, dark);
      // 2. Draw networks
      drawNetworks(p5, dark);
      // 3. Draw lines (rendered in front of networks into ports)
      drawLines(p5, dark);
      // 4. Draw nodes (rendered in front)
      drawNodes(p5, dark);
      if (hoveredDevicePort && networks[hoveredDevicePort.netId]) {
        drawHoveredPortTooltip(
          p5,
          networks[hoveredDevicePort.netId],
          hoveredDevicePort.slot
        );
      }

      // Draw selection box in dragMode 1
      if (dragMode === 1) {
        const curX = lastMouseX;
        const curY = lastMouseY;
        const x = Math.min(startMouseX, curX);
        const y = Math.min(startMouseY, curY);
        const w = Math.abs(curX - startMouseX);
        const h = Math.abs(curY - startMouseY);

        p5.push();
        p5.fill("rgba(6, 182, 212, 0.15)");
        p5.stroke("#06b6d4");
        p5.strokeWeight(1.5);
        p5.rect(x, y, w, h, 4);
        p5.pop();
      }

      p5.pop();
    } catch (err) {
      console.error("Error in p5.draw:", err);
    }
  };

  const formatPortLabel = (name: string): string => {
    if (!name) return "";
    let s = name.trim();
    const replacements: [RegExp, string][] = [
      [/^TwentyFiveGigabitEthernet/i, "Twe"],
      [/^TwentyFiveGigE/i, "Twe"],
      [/^HundredGigabitEthernet/i, "Hu"],
      [/^HundredGigE/i, "Hu"],
      [/^FortyGigabitEthernet/i, "Fo"],
      [/^FortyGigE/i, "Fo"],
      [/^TenGigabitEthernet/i, "Te"],
      [/^TenGigE/i, "Te"],
      [/^XGigabitEthernet/i, "Te"],
      [/^GigabitEthernet/i, "Gi"],
      [/^FastEthernet/i, "Fa"],
      [/^Port-?[Cc]hannel/i, "Po"],
      [/^EtherChannel/i, "Po"],
      [/^Bridge-Aggregation/i, "BAGG"],
      [/^Route-Aggregation/i, "RAGG"],
      [/^Eth-Trunk/i, "Trunk"],
      [/^Ethernet/i, "Eth"],
      [/^Management/i, "Mgmt"],
    ];
    for (const [re, abbr] of replacements) {
      if (re.test(s)) {
        s = s.replace(re, abbr);
        break;
      }
    }
    if (s.length > 10) {
      return s.slice(0, 9) + "…";
    }
    return s;
  };

  const drawNetworks = (p5: P5, dark: boolean) => {
    const portlessNetIds = new Set<string>();
    for (const l of lines || []) {
      const st = (l as any).status || (l as any).Status || "";
      if (st === "rejected") continue;
      const n1 = l.node_id1 || (l as any).NodeID1 || "";
      const p1 = l.polling_id1 || (l as any).PollingID1 || "";
      const n2 = l.node_id2 || (l as any).NodeID2 || "";
      const p2 = l.polling_id2 || (l as any).PollingID2 || "";
      if (n1.startsWith("NET:") && !p1) {
        portlessNetIds.add(n1.slice(4));
      }
      if (n2.startsWith("NET:") && !p2) {
        portlessNetIds.add(n2.slice(4));
      }
    }
    for (const k in networks) {
      const net = networks[k];
      const netId = net.id || (net as any).ID;
      const displayMode = net.display_mode || (net as any).DisplayMode || "";
      if (displayMode === "device") {
        const hoveredPortId =
          hoveredDevicePort && hoveredDevicePort.netId === netId
            ? hoveredDevicePort.slot.port?.ID || hoveredDevicePort.slot.port?.id || ""
            : "";
        drawDevicePanelNetwork(
          p5,
          net,
          selectedNetwork === netId,
          scale,
          fontSize,
          hoveredPortId,
          portlessNetIds.has(netId),
          () => {
            mapRedraw = true;
          }
        );
        continue;
      }
      p5.push();
      const nx = net.x ?? (net as any).X ?? 0;
      const ny = net.y ?? (net as any).Y ?? 0;
      p5.translate(nx, ny);

      const ports = net.ports || (net as any).Ports || [];
      const { w: nw, h: nh } = getNetworkSize(net);

      if (selectedNetwork === netId) {
        p5.stroke("#06b6d4");
        p5.strokeWeight(2);
      } else if (net.error || (net as any).Error) {
        p5.stroke("#ef4444");
        p5.strokeWeight(1.5);
      } else {
        p5.stroke("#334155");
        p5.strokeWeight(1);
      }
      p5.fill(dark ? "rgba(15, 23, 42, 0.9)" : "rgba(243,244,246,0.9)");
      p5.rect(0, 0, nw, nh, 8);

      p5.stroke("#9ca3af");
      p5.strokeWeight(1);
      p5.textFont("Roboto, sans-serif");
      p5.textSize(fontSize);
      p5.fill(dark ? "#f1f5f9" : "#1e293b");
      const isJa = (get(locale) || "ja").startsWith("ja");
      p5.text(net.name || (net as any).Name || (isJa ? "ネットワーク" : "Network"), 10, fontSize + 8);

      const netError = net.error || (net as any).Error || "";
      if (ports.length < 1) {
        p5.fill(netError ? "#ef4444" : "#10b981");
        p5.text(netError ? netError : (isJa ? "ネットワーク (ポートなし)" : "Network (No Ports)"), 15, fontSize * 2 + 15);
      } else {
        p5.textSize(7);
        p5.textAlign(p5.CENTER, p5.TOP);
        for (const pt of ports) {
          const px = ((pt.x ?? pt.X) || 0) * 45 + 10;
          const py = ((pt.y ?? pt.Y) || 0) * 55 + fontSize + 15;
          if (isValidImage(portImage)) {
            p5.image(portImage, px, py, 40, 40);
          } else {
            // RJ45 port socket graphic
            p5.stroke(dark ? "#475569" : "#94a3b8");
            p5.strokeWeight(1);
            p5.fill(dark ? "#1e293b" : "#e2e8f0");
            p5.rect(px, py, 38, 38, 4);
            p5.fill(dark ? "#0f172a" : "#64748b");
            p5.rect(px + 6, py + 8, 26, 22, 2);
          }
          const st = (pt.state || pt.State || "none").toLowerCase();
          p5.noStroke();
          p5.fill(st === "up" ? "#10b981" : "#64748b");
          p5.circle(px + 8, py + 8, 7);
          p5.fill(dark ? "#f1f5f9" : "#1e293b");
          p5.text(formatPortLabel(pt.name || pt.Name || ""), px + 20, py + 40 + 4);
        }
        p5.textAlign(p5.LEFT, p5.BASELINE);
      }
      p5.pop();
    }
  };

  interface LineGeom {
    line: LineEnt;
    id: string;
    p1: { X: number; Y: number };
    p2: { X: number; Y: number };
    cx: number;
    cy: number;
    c1x: number;
    c1y: number;
    c2x: number;
    c2y: number;
    xm: number;
    ym: number;
    isCurved: boolean;
    lw: number;
    bps: number;
    flowDir: number;
    stColor1: string;
    stColor2: string;
    infoText: string;
  }

  const computeLineGeometries = (): LineGeom[] => {
    type RawItem = {
      line: LineEnt;
      id: string;
      p1: { X: number; Y: number };
      p2: { X: number; Y: number };
      pairKey: string;
    };
    const itemsList: RawItem[] = [];
    const pairCounts = new Map<string, number>();

    for (const l of lines) {
      const lineStatus = (l.status || (l as any).Status || "").toLowerCase();
      if (lineStatus === "rejected") {
        continue;
      }
      const lineLayer = (l.layer || (l as any).Layer || "l2_physical").toLowerCase();
      if (activeLayerFilter !== "all" && lineLayer !== activeLayerFilter) {
        continue;
      }
      const nid1 = l.node_id1 || (l as any).NodeID1 || "";
      const pid1 = l.polling_id1 || (l as any).PollingID1 || (l as any).port || "";
      const nid2 = l.node_id2 || (l as any).NodeID2 || "";
      const pid2 = l.polling_id2 || (l as any).PollingID2 || "";
      const p1 = getLinePos(nid1, pid1);
      const p2 = getLinePos(nid2, pid2);
      if (!p1 || !p2) continue;

      const k1 = `${Math.round(p1.X)},${Math.round(p1.Y)}`;
      const k2 = `${Math.round(p2.X)},${Math.round(p2.Y)}`;
      const pairKey = k1 < k2 ? `${k1}|${k2}` : `${k2}|${k1}`;
      pairCounts.set(pairKey, (pairCounts.get(pairKey) || 0) + 1);
      itemsList.push({
        line: l,
        id: l.id || (l as any).ID || "",
        p1,
        p2,
        pairKey,
      });
    }

    const pairIndices = new Map<string, number>();
    const result: LineGeom[] = [];

    for (const item of itemsList) {
      const total = pairCounts.get(item.pairKey) || 1;
      const idx = pairIndices.get(item.pairKey) || 0;
      pairIndices.set(item.pairKey, idx + 1);

      const { line: l, p1, p2 } = item;
      const midX = (p1.X + p2.X) / 2;
      const midY = (p1.Y + p2.Y) / 2;
      let cx = midX;
      let cy = midY;
      let isCurved = false;

      if (total > 1) {
        const dx = p2.X - p1.X;
        const dy = p2.Y - p1.Y;
        const len = Math.hypot(dx, dy) || 1;
        // Canonical normal direction so parallel lines fan out symmetrically regardless of node order
        const canonSign = (p1.X < p2.X || (p1.X === p2.X && p1.Y <= p2.Y)) ? 1 : -1;
        const nx = (-dy / len) * canonSign;
        const ny = (dx / len) * canonSign;
        const offset = (idx - (total - 1) / 2) * 36;
        if (Math.abs(offset) > 0.5) {
          cx = midX + nx * offset;
          cy = midY + ny * offset;
          isCurved = true;
        }
      }

      // De Casteljau split at t=0.5 for two-half state coloring
      const c1x = (p1.X + cx) / 2;
      const c1y = (p1.Y + cy) / 2;
      const c2x = (cx + p2.X) / 2;
      const c2y = (cy + p2.Y) / 2;
      const xm = (c1x + c2x) / 2;
      const ym = (c1y + c2y) / 2;

      const lw = l.width || (l as any).Width || 2;
      const bps = l.bps || (l as any).Bps || 0;
      const flowDir = l.flow_dir ?? (l as any).FlowDir ?? 1;
      const stColor1 = getStateColor(l.state1 || l.state || "normal");
      const stColor2 = getStateColor(l.state2 || l.state || "normal");
      const infoText = formatLineDisplayInfo(l);

      result.push({
        line: l,
        id: item.id,
        p1,
        p2,
        cx,
        cy,
        c1x,
        c1y,
        c2x,
        c2y,
        xm,
        ym,
        isCurved,
        lw,
        bps,
        flowDir,
        stColor1,
        stColor2,
        infoText,
      });
    }
    return result;
  };

  const distToSegmentSq = (px: number, py: number, x1: number, y1: number, x2: number, y2: number): number => {
    const l2 = (x2 - x1) * (x2 - x1) + (y2 - y1) * (y2 - y1);
    if (l2 === 0) return (px - x1) * (px - x1) + (py - y1) * (py - y1);
    let t = ((px - x1) * (x2 - x1) + (py - y1) * (y2 - y1)) / l2;
    t = Math.max(0, Math.min(1, t));
    const projX = x1 + t * (x2 - x1);
    const projY = y1 + t * (y2 - y1);
    return (px - projX) * (px - projX) + (py - projY) * (py - projY);
  };

  const hitTestLine = (mx: number, my: number): LineEnt | null => {
    const geoms = computeLineGeometries();
    let best: LineEnt | null = null;
    let bestDistSq = Infinity;
    for (const g of geoms) {
      const thresh = Math.max(8, g.lw / 2 + 6);
      const threshSq = thresh * thresh;
      let minDSq = Infinity;
      if (!g.isCurved) {
        minDSq = distToSegmentSq(mx, my, g.p1.X, g.p1.Y, g.p2.X, g.p2.Y);
      } else {
        const steps = 12;
        let prevX = g.p1.X;
        let prevY = g.p1.Y;
        for (let i = 1; i <= steps; i++) {
          const t = i / steps;
          const u = 1 - t;
          const bx = u * u * g.p1.X + 2 * u * t * g.cx + t * t * g.p2.X;
          const by = u * u * g.p1.Y + 2 * u * t * g.cy + t * t * g.p2.Y;
          const dSq = distToSegmentSq(mx, my, prevX, prevY, bx, by);
          if (dSq < minDSq) minDSq = dSq;
          prevX = bx;
          prevY = by;
        }
      }
      if (minDSq <= threshSq && minDSq < bestDistSq) {
        bestDistSq = minDSq;
        best = g.line;
      }
    }
    return best;
  };

  const isPointOnNodeOrNet = (mx: number, my: number): boolean => {
    for (const k in nodes) {
      const n = nodes[k];
      const nx = n.x ?? (n as any).X ?? 0;
      const ny = n.y ?? (n as any).Y ?? 0;
      const r = Math.max(iconSize / 2 + 10, 24);
      if (mx >= nx - r && mx <= nx + r && my >= ny - r && my <= ny + r) return true;
    }
    for (const k in networks) {
      const net = networks[k];
      const nx = net.x ?? (net as any).X ?? 0;
      const ny = net.y ?? (net as any).Y ?? 0;
      const { w: nw, h: nh } = getNetworkSize(net);
      if (mx >= nx && mx <= nx + nw && my >= ny && my <= ny + nh) return true;
    }
    return false;
  };

  const handleCanvasMouseMove = (e: MouseEvent) => {
    if (dragMode !== 0) {
      if (hoveredLineId || hoveredDevicePort) {
        hoveredLineId = "";
        hoveredDevicePort = null;
        mapRedraw = true;
        if (mapCallBack) mapCallBack({ type: "lineHover", Cmd: "lineHover", line: null });
      }
      return;
    }
    const canvasEl = ((p5 as any).canvas as HTMLCanvasElement) || ((p5 as any)._userNode?.querySelector("canvas") as HTMLCanvasElement);
    const rect = canvasEl ? canvasEl.getBoundingClientRect() : { left: 0, top: 0 };
    const mx = (e.clientX - rect.left) / scale;
    const my = (e.clientY - rect.top) / scale;
    let nextHoveredPort: { netId: string; slot: ResolvedPortSlot } | null = null;
    for (const k in networks) {
      const net = networks[k];
      const displayMode = net?.display_mode || (net as any)?.DisplayMode || "";
      if (net && displayMode === "device") {
        const slot = hitTestDevicePanelPort(net, mx, my);
        if (slot) {
          nextHoveredPort = { netId: net.id || (net as any).ID || k, slot };
          break;
        }
      }
    }
    const prevKey = hoveredDevicePort
      ? `${hoveredDevicePort.netId}:${hoveredDevicePort.slot.port?.ID || hoveredDevicePort.slot.port?.id || ""}`
      : "";
    const nextKey = nextHoveredPort
      ? `${nextHoveredPort.netId}:${nextHoveredPort.slot.port?.ID || nextHoveredPort.slot.port?.id || ""}`
      : "";
    if (prevKey !== nextKey) {
      hoveredDevicePort = nextHoveredPort;
      mapRedraw = true;
    }
    const hit = nextHoveredPort || isPointOnNodeOrNet(mx, my) ? null : hitTestLine(mx, my);
    const hitId = hit ? (hit.id || (hit as any).ID || "") : "";
    if (hitId !== hoveredLineId) {
      hoveredLineId = hitId;
      mapRedraw = true;
    }
    if (canvasEl) {
      canvasEl.style.cursor = hit || nextHoveredPort ? "pointer" : "";
    }
    if (mapCallBack) {
      mapCallBack({
        type: "lineHover",
        Cmd: "lineHover",
        line: hit,
        x: e.clientX,
        y: e.clientY,
      });
    }
  };

  const handleCanvasMouseLeave = () => {
    if (hoveredLineId) {
      hoveredLineId = "";
      mapRedraw = true;
    }
    if (hoveredDevicePort) {
      hoveredDevicePort = null;
      mapRedraw = true;
    }
    if (mapCallBack) {
      mapCallBack({ type: "lineHover", Cmd: "lineHover", line: null });
    }
  };

  const drawLines = (p5: P5, dark: boolean) => {
    const geoms = computeLineGeometries();
    hasAnimatedLines = geoms.some((g) => g.bps > 0);
    const ctx = p5.drawingContext as CanvasRenderingContext2D;
    const nowMs = p5.millis();

    for (const g of geoms) {
      const { p1, p2, c1x, c1y, c2x, c2y, xm, ym, isCurved, lw, bps, flowDir, stColor1, stColor2, infoText, id } = g;
      const isHovered = Boolean(hoveredLineId && id === hoveredLineId);

      p5.push();
      ctx.save();
      ctx.lineCap = "round";

      // Hover highlight halo
      if (isHovered) {
        ctx.beginPath();
        ctx.moveTo(p1.X, p1.Y);
        if (isCurved) {
          ctx.quadraticCurveTo(g.cx, g.cy, p2.X, p2.Y);
        } else {
          ctx.lineTo(p2.X, p2.Y);
        }
        ctx.strokeStyle = dark ? "rgba(34, 211, 238, 0.45)" : "rgba(6, 182, 212, 0.4)";
        ctx.lineWidth = lw + 6;
        ctx.stroke();
      }

      // Draw two line segments (half-and-half state color matching twsnmpfk)
      const lineStatus = (g.line.status || (g.line as any).Status || "").toLowerCase();
      const lineLayer = (g.line.layer || (g.line as any).Layer || "l2_physical").toLowerCase();
      if (lineStatus === "pending") {
        ctx.setLineDash([6, 4]);
      } else if (lineLayer === "l3_logical") {
        ctx.setLineDash([8, 4]);
      } else if (lineLayer === "flow" || lineLayer === "otel") {
        ctx.setLineDash([3, 5]);
      } else if (lineLayer === "wireless") {
        ctx.setLineDash([5, 5]);
      }
      ctx.lineWidth = lw;
      ctx.beginPath();
      ctx.moveTo(p1.X, p1.Y);
      if (isCurved) {
        ctx.quadraticCurveTo(c1x, c1y, xm, ym);
      } else {
        ctx.lineTo(xm, ym);
      }
      ctx.strokeStyle = stColor1;
      ctx.stroke();

      ctx.beginPath();
      ctx.moveTo(xm, ym);
      if (isCurved) {
        ctx.quadraticCurveTo(c2x, c2y, p2.X, p2.Y);
      } else {
        ctx.lineTo(p2.X, p2.Y);
      }
      ctx.strokeStyle = stColor2;
      ctx.stroke();
      ctx.setLineDash([]);

      // Animated traffic dash flow when bps > 0
      if (bps > 0) {
        const speed = Math.min(0.12, Math.max(0.02, Math.log10(bps + 1) * 0.01));
        ctx.beginPath();
        ctx.moveTo(p1.X, p1.Y);
        if (isCurved) {
          ctx.quadraticCurveTo(g.cx, g.cy, p2.X, p2.Y);
        } else {
          ctx.lineTo(p2.X, p2.Y);
        }
        ctx.setLineDash([6, 12]);
        ctx.lineDashOffset = flowDir < 0 ? (nowMs * speed) : -(nowMs * speed);
        ctx.strokeStyle = dark ? "rgba(255, 255, 255, 0.55)" : "rgba(255, 255, 255, 0.75)";
        ctx.lineWidth = Math.max(1, lw * 0.55);
        ctx.stroke();
        ctx.setLineDash([]);
      }
      ctx.restore();

      // Line Info label pill badge if present
      if (infoText) {
        const tSize = Math.max(10, fontSize - 2);
        p5.textSize(tSize);
        const tw = p5.textWidth(infoText);
        const padX = 6;
        const padY = 3;
        const boxW = tw + padX * 2;
        const boxH = tSize + padY * 2;
        p5.fill(dark ? "rgba(15, 23, 42, 0.85)" : "rgba(255, 255, 255, 0.92)");
        p5.stroke(isHovered ? "#06b6d4" : (dark ? "rgba(71, 85, 105, 0.75)" : "rgba(203, 213, 225, 0.95)"));
        p5.strokeWeight(1);
        p5.rectMode(p5.CENTER);
        p5.rect(xm, ym, boxW, boxH, 6);
        p5.rectMode(p5.CORNER);
        p5.noStroke();
        p5.fill(dark ? "#e2e8f0" : "#1e293b");
        p5.textAlign(p5.CENTER, p5.CENTER);
        p5.text(infoText, xm, ym);
      }

      p5.pop();
    }
  };

  const drawItems = (p5: P5, dark: boolean) => {
    for (const k in items) {
      const it = items[k];
      if (it.cond && it.cond > 0 && mapState < it.cond && !editDrawItems) {
        continue;
      }
      const iid = it.id || (it as any).ID || "";
      const ix = it.x ?? (it as any).X ?? 0;
      const iy = it.y ?? (it as any).Y ?? 0;
      const iw = it.w || (it as any).W || 120;
      const ih = it.h || (it as any).H || 40;

      p5.push();
      p5.translate(ix, iy);

      if (editDrawItems && selectedDrawItems.includes(iid)) {
        p5.stroke("#06b6d4");
        p5.strokeWeight(2);
        p5.fill(dark ? "rgba(6, 182, 212, 0.1)" : "rgba(6, 182, 212, 0.15)");
        p5.rect(-4, -4, iw + 8, ih + 8, 6);
      }

      const img = imageMap.get(k);
      if (isValidImage(img)) {
        p5.image(img, 0, 0, iw, ih);
      } else {
        switch (it.type) {
          case 0: // Rect
            p5.fill(it.color || "#06b6d4");
            p5.stroke(dark ? "rgba(255,255,255,0.15)" : "rgba(0,0,0,0.12)");
            p5.strokeWeight(1);
            p5.rect(0, 0, iw, ih, 6);
            break;
          case 1: // Ellipse
            p5.fill(it.color || "#06b6d4");
            p5.stroke(dark ? "rgba(255,255,255,0.15)" : "rgba(0,0,0,0.12)");
            p5.strokeWeight(1);
            p5.ellipse(iw / 2, ih / 2, iw, ih);
            break;
          case 2: // Label
          case 4: // Polling Text
            p5.textSize(it.size || 14);
            p5.fill(it.color || (dark ? "#f3f4f6" : "#1f2937"));
            p5.noStroke();
            p5.textAlign(p5.LEFT, p5.TOP);
            const textToDraw = it.formatted_text || (it as any).FormattedText || it.text || (it as any).Text || (it.type === 4 ? "No Value" : "Empty");
            p5.text(textToDraw, 0, 0);
            break;
          case 3: // Image fallback
            p5.fill("#888");
            p5.rect(0, 0, iw, ih, 4);
            break;
          case 9: // GroupFrame
            p5.fill("rgba(23,23,23,0.02)");
            p5.strokeWeight(2);
            p5.stroke(it.color || "#06b6d4");
            p5.rect(0, 0, iw, ih, 8);
            if (it.text) {
              p5.textSize(it.size || 12);
              p5.fill(dark ? "#eee" : "#333");
              p5.noStroke();
              p5.textAlign(p5.RIGHT, p5.BOTTOM);
              p5.text(it.text, iw - 8, ih - 8);
            }
            break;
          case 10: // GroupFill
            p5.fill(it.color || "#06b6d4");
            p5.stroke(dark ? "rgba(255,255,255,0.08)" : "rgba(0,0,0,0.06)");
            p5.strokeWeight(1);
            p5.rect(0, 0, iw, ih, 8);
            if (it.text) {
              p5.textSize(it.size || 12);
              p5.fill(dark ? "#eee" : "#333");
              p5.noStroke();
              p5.textAlign(p5.RIGHT, p5.BOTTOM);
              p5.text(it.text, iw - 8, ih - 8);
            }
            break;
          default:
            p5.stroke(it.color || "#6b7280");
            p5.fill("rgba(100,100,100,0.1)");
            p5.rect(0, 0, iw, ih, 4);
            if (it.text) {
              p5.fill(dark ? "#f3f4f6" : "#1f2937");
              p5.text(it.text, 5, 15);
            }
            break;
        }
      }
      p5.pop();
    }
  };

  const drawNodes = (p5: P5, dark: boolean) => {
    for (const k in nodes) {
      const n = nodes[k];
      const nid = n.id || (n as any).ID || "";
      const nx = n.x ?? (n as any).X ?? 0;
      const ny = n.y ?? (n as any).Y ?? 0;
      const nname = n.name || (n as any).Name || "Node";
      const nip = n.ip || (n as any).IP || "";
      const nstate = n.state || (n as any).State || "normal";
      const nicon = n.icon || (n as any).Icon || "desktop";
      const nimage = n.image || (n as any).Image || "";
      const icon = getIconCode(nicon);

      p5.push();
      p5.translate(nx, ny);

      const isSelected = selectedNodes.includes(nid);
      const stColor = getStateColor(nstate);

      if (nimage) {
        let img = imageMap.get(nimage);
        if (!img && _mapP5 && !loadingImages.has(nimage)) {
          const imgData = getIconImage(nimage);
          if (imgData) {
            loadingImages.add(nimage);
            _mapP5.loadImage(
              imgData,
              (loaded) => {
                imageMap.set(nimage, loaded);
                loadingImages.delete(nimage);
                mapRedraw = true;
              },
              () => {
                loadingImages.delete(nimage);
              }
            );
          }
        }
        if (isValidImage(img)) {
          const iw = isSelected ? iconSize + 8 : iconSize;
          const ih = (img.height * iw) / img.width;
          const w = iw + 16;
          const h = ih + 16 + fontSize + (showNodeInfo ? fontSize : 0);
          if (isSelected) {
            p5.stroke("#06b6d4");
            p5.strokeWeight(2);
            p5.fill(dark ? "rgba(15, 23, 42, 0.85)" : "rgba(243,244,246,0.85)");
            p5.rect(-w / 2, -ih / 2 - 8, w, h, 6);
          }
          p5.tint(stColor);
          p5.image(img, -iw / 2, -ih / 2, iw, ih);
          p5.noTint();

          // Node label
          p5.textFont("Roboto, sans-serif");
          p5.textAlign(p5.CENTER, p5.CENTER);
          p5.textSize(fontSize);
          p5.fill(dark ? 250 : 23);
          p5.text(nname, 0, ih / 2 + 8 + fontSize / 2);

          if (showNodeInfo && nip) {
            p5.textSize(Math.max(fontSize - 2, 8));
            p5.text(nip, 0, ih / 2 + 8 + fontSize + fontSize / 2);
          }
        } else {
          // If image is still loading or unavailable, draw standard MDI icon
          if (isSelected) {
            p5.stroke("#06b6d4");
            p5.strokeWeight(2);
            p5.fill(dark ? "rgba(15, 23, 42, 0.85)" : "rgba(243,244,246,0.85)");
            const selW = iconSize + 20;
            const selH = iconSize + 16 + fontSize + (showNodeInfo ? fontSize : 0);
            p5.rect(-selW / 2, -iconSize / 2 - 8, selW, selH, 6);
          }
          const isFontReady =
            mdiFontReady ||
            typeof document === "undefined" ||
            !(document as any).fonts ||
            (document as any).fonts.check('16px "Material Design Icons"', icon || "\uF0379");
          if (isFontReady) {
            mdiFontReady = true;
            p5.textFont("Material Design Icons");
            p5.textAlign(p5.CENTER, p5.CENTER);
            p5.textSize(iconSize);
            p5.fill(stColor);
            p5.text(icon, 0, 0);
          } else {
            p5.noStroke();
            p5.fill(stColor);
            p5.circle(0, 0, iconSize * 0.7);
            ensureFontsReady();
          }

          p5.textFont("Roboto, sans-serif");
          p5.textAlign(p5.CENTER, p5.CENTER);
          p5.textSize(fontSize);
          p5.fill(dark ? 250 : 23);
          p5.text(nname, 0, iconSize / 2 + 8 + fontSize / 2);

          if (showNodeInfo && nip) {
            p5.textSize(Math.max(fontSize - 2, 8));
            p5.text(nip, 0, iconSize / 2 + 8 + fontSize + fontSize / 2);
          }
        }
      } else {
        if (isSelected) {
          p5.stroke("#06b6d4");
          p5.strokeWeight(2);
          p5.fill(dark ? "rgba(15, 23, 42, 0.85)" : "rgba(243,244,246,0.85)");
          const selW = iconSize + 20;
          const selH = iconSize + 16 + fontSize + (showNodeInfo ? fontSize : 0);
          p5.rect(-selW / 2, -iconSize / 2 - 8, selW, selH, 6);
        }
        const isFontReady =
          mdiFontReady ||
          typeof document === "undefined" ||
          !(document as any).fonts ||
          (document as any).fonts.check('16px "Material Design Icons"', icon || "\uF0379");
        if (isFontReady) {
          mdiFontReady = true;
          p5.textFont("Material Design Icons");
          p5.textAlign(p5.CENTER, p5.CENTER);
          p5.textSize(iconSize);
          p5.fill(stColor);
          p5.text(icon, 0, 0);
        } else {
          p5.noStroke();
          p5.fill(stColor);
          p5.circle(0, 0, iconSize * 0.7);
          ensureFontsReady();
        }

        // Node label
        p5.textFont("Roboto, sans-serif");
        p5.textAlign(p5.CENTER, p5.CENTER);
        p5.textSize(fontSize);
        p5.fill(dark ? 250 : 23);
        p5.text(nname, 0, iconSize / 2 + 8 + fontSize / 2);

        if (showNodeInfo && nip) {
          p5.textSize(Math.max(fontSize - 2, 8));
          p5.text(nip, 0, iconSize / 2 + 8 + fontSize + fontSize / 2);
        }
      }

      p5.pop();
    }
  };

  const dragMoveNodes = () => {
    const curX = p5.mouseX / scale;
    const curY = p5.mouseY / scale;
    const dx = Math.trunc(curX - lastMouseX);
    const dy = Math.trunc(curY - lastMouseY);
    if (dx === 0 && dy === 0) return;

    selectedNodes.forEach((id: string) => {
      if (nodes[id]) {
        nodes[id].x = (nodes[id].x ?? (nodes[id] as any).X ?? 0) + dx;
        nodes[id].y = (nodes[id].y ?? (nodes[id] as any).Y ?? 0) + dy;
        checkNodePos(nodes[id]);
        if (!draggedNodes.includes(id)) {
          draggedNodes.push(id);
        }
        activeDraggedNodes.add(id);
      }
    });

    if (editDrawItems) {
      selectedDrawItems.forEach((id: string) => {
        if (items[id]) {
          items[id].x = (items[id].x ?? (items[id] as any).X ?? 0) + dx;
          items[id].y = (items[id].y ?? (items[id] as any).Y ?? 0) + dy;
          checkItemPos(items[id]);
          if (!draggedItems.includes(id)) {
            draggedItems.push(id);
          }
          activeDraggedItems.add(id);
        }
      });
    }

    if (selectedNetwork !== "" && networks[selectedNetwork]) {
      networks[selectedNetwork].x = (networks[selectedNetwork].x ?? (networks[selectedNetwork] as any).X ?? 0) + dx;
      networks[selectedNetwork].y = (networks[selectedNetwork].y ?? (networks[selectedNetwork] as any).Y ?? 0) + dy;
      (networks[selectedNetwork] as any).X = networks[selectedNetwork].x;
      (networks[selectedNetwork] as any).Y = networks[selectedNetwork].y;
      checkNetworkPos(networks[selectedNetwork]);
      draggedNetwork = selectedNetwork;
      activeDraggedNetwork = selectedNetwork;
    }
    mapRedraw = true;
  };

  const dragSelectNodes = () => {
    selectedNodes.length = 0;
    const curX = p5.mouseX / scale;
    const curY = p5.mouseY / scale;
    const sx = Math.min(startMouseX, curX);
    const sy = Math.min(startMouseY, curY);
    const lx = Math.max(startMouseX, curX);
    const ly = Math.max(startMouseY, curY);

    for (const k in nodes) {
      const nx = nodes[k].x ?? (nodes[k] as any).X ?? 0;
      const ny = nodes[k].y ?? (nodes[k] as any).Y ?? 0;
      if (nx > sx && nx < lx && ny > sy && ny < ly) {
        selectedNodes.push(nodes[k].id || (nodes[k] as any).ID);
      }
    }
    selectedDrawItems.length = 0;
    if (editDrawItems) {
      for (const k in items) {
        const ix = items[k].x ?? (items[k] as any).X ?? 0;
        const iy = items[k].y ?? (items[k] as any).Y ?? 0;
        if (ix > sx && ix < lx && iy > sy && iy < ly) {
          selectedDrawItems.push(items[k].id || (items[k] as any).ID);
        }
      }
    }
    mapRedraw = true;
  };

  const setSelectNode = (bMulti: boolean) => {
    if (readOnly) return false;
    const l = selectedNodes.length;
    const x = p5.mouseX / scale;
    const y = p5.mouseY / scale;
    for (const k in nodes) {
      const n = nodes[k];
      const nid = n.id || (n as any).ID;
      const nx = n.x ?? (n as any).X ?? 0;
      const ny = n.y ?? (n as any).Y ?? 0;
      const r = Math.max(iconSize / 2 + 10, 24);
      if (x >= nx - r && x <= nx + r && y >= ny - r && y <= ny + r) {
        if (selectedNodes.includes(nid)) {
          if (bMulti) {
            const idx = selectedNodes.indexOf(nid);
            selectedNodes.splice(idx, 1);
          }
          return true;
        }
        if (!bMulti) {
          selectedNodes.length = 0;
        }
        selectedNodes.push(nid);
        return true;
      }
    }
    if (!bMulti) {
      selectedNodes.length = 0;
    }
    return l !== selectedNodes.length;
  };

  const setSelectItem = () => {
    if (readOnly || !editDrawItems) {
      selectedDrawItems.length = 0;
      return false;
    }
    const x = p5.mouseX / scale;
    const y = p5.mouseY / scale;
    for (const k in items) {
      const it = items[k];
      const iid = it.id || (it as any).ID;
      const ix = it.x ?? (it as any).X ?? 0;
      const iy = it.y ?? (it as any).Y ?? 0;
      const iw = it.w || (it as any).W || 120;
      const ih = it.h || (it as any).H || 40;
      if (x >= ix - 5 && x <= ix + iw + 5 && y >= iy - 5 && y <= iy + ih + 5) {
        if (selectedDrawItems.includes(iid)) {
          return true;
        }
        selectedDrawItems.length = 0;
        selectedDrawItems.push(iid);
        return true;
      }
    }
    selectedDrawItems.length = 0;
    return false;
  };

  const getNetworkSize = (net: NetworkEnt): { w: number; h: number } => {
    const displayMode = net.display_mode || (net as any).DisplayMode || "";
    if (displayMode === "device") {
      const layout = computeDevicePanelLayout(net);
      return { w: layout.totalW, h: layout.totalH };
    }
    const ports = net.ports || (net as any).Ports || [];
    let calcW = 200;
    let calcH = 80;
    if (ports.length > 0) {
      let xMax = 5;
      let yMax = 0;
      for (const pt of ports) {
        const px = (pt.x ?? (pt as any).X) || 0;
        const py = (pt.y ?? (pt as any).Y) || 0;
        if (xMax < px) xMax = px;
        if (yMax < py) yMax = py;
      }
      calcW = (xMax + 1) * 45 + 20;
      calcH = (yMax + 1) * 55 + fontSize + 25;
    }
    return {
      w: Math.max(net.w || (net as any).W || 0, calcW),
      h: Math.max(net.h || (net as any).H || 0, calcH),
    };
  };

  const findNetworkPortAt = (net: NetworkEnt, x: number, y: number): string => {
    const displayMode = net.display_mode || (net as any).DisplayMode || "";
    if (displayMode === "device") {
      const slot = hitTestDevicePanelPort(net, x, y);
      return slot?.port?.ID || slot?.port?.id || "";
    }
    const nx = net.x ?? (net as any).X ?? 0;
    const ny = net.y ?? (net as any).Y ?? 0;
    const ports = net.ports || (net as any).Ports || [];
    for (const pt of ports) {
      const px = nx + (((pt.x ?? (pt as any).X) || 0) * 45 + 10);
      const py = ny + (((pt.y ?? (pt as any).Y) || 0) * 55 + fontSize + 15);
      if (x >= px && x <= px + 40 && y >= py && y <= py + 40) {
        return pt.id || (pt as any).ID || "";
      }
    }
    return "";
  };

  let selectedNetwork2 = "";
  let selectedNetwork2Port = "";
  const setSelectNetwork = (second: boolean = false) => {
    if (readOnly) {
      if (!second) {
        selectedNetwork = "";
        selectedNetworkPort = "";
      }
      return false;
    }
    const x = p5.mouseX / scale;
    const y = p5.mouseY / scale;
    for (const k in networks) {
      const net = networks[k];
      const nid = net.id || (net as any).ID;
      const nx = net.x ?? (net as any).X ?? 0;
      const ny = net.y ?? (net as any).Y ?? 0;
      const { w: nw, h: nh } = getNetworkSize(net);
      if (x >= nx && x <= nx + nw && y >= ny && y <= ny + nh) {
        const portId = findNetworkPortAt(net, x, y);
        if (second) {
          if (nid === selectedNetwork) {
            selectedNetworkPort = portId;
            return false;
          }
          selectedNetwork2 = nid;
          selectedNetwork2Port = portId;
        } else {
          selectedNetwork = nid;
          selectedNetworkPort = portId;
        }
        return true;
      }
    }
    if (!second) {
      selectedNetwork = "";
      selectedNetworkPort = "";
    }
    return false;
  };

  const checkLine = (e?: MouseEvent) => {
    const isShift = (p5.keyIsDown && p5.keyIsDown(p5.SHIFT)) || (e && e.shiftKey);
    if (!isShift) {
      return false;
    }
    if (selectedNetwork !== "") {
      if (setSelectNode(true)) {
        return true;
      }
      if (setSelectNetwork(true)) {
        return true;
      }
    } else if (selectedNodes.length === 1) {
      if (setSelectNode(true)) {
        return true;
      }
      if (setSelectNetwork(false)) {
        return true;
      }
    }
    return false;
  };

  const addLine = () => {
    const endpoints: { id: string; pollingId: string }[] = [];
    for (const nid of selectedNodes) {
      endpoints.push({ id: nid, pollingId: "" });
    }
    if (selectedNetwork !== "") {
      endpoints.push({ id: "NET:" + selectedNetwork, pollingId: selectedNetworkPort });
    }
    if (selectedNetwork2 !== "") {
      endpoints.push({ id: "NET:" + selectedNetwork2, pollingId: selectedNetwork2Port });
    }
    if (endpoints.length !== 2) {
      return;
    }
    if (mapCallBack) {
      mapCallBack({
        Cmd: "addLine",
        type: "addLine",
        Param: [endpoints[0].id, endpoints[1].id],
        pollingId1: endpoints[0].pollingId,
        pollingId2: endpoints[1].pollingId,
      });
    }
    selectedNodes.length = 0;
    selectedNetwork = "";
    selectedNetworkPort = "";
    selectedNetwork2 = "";
    selectedNetwork2Port = "";
    mapRedraw = true;
  };

  const canvasMousePressed = (e?: MouseEvent) => {
    if (readOnly) {
      clickInCanvas = true;
      lastMouseX = p5.mouseX;
      lastMouseY = p5.mouseY;
      startMouseX = p5.mouseX;
      startMouseY = p5.mouseY;
      dragMode = 0;
      return false;
    }
    if (p5.mouseButton === p5.RIGHT || (e && (e.button === 2 || e.which === 3))) {
      return false;
    }
    clickInCanvas = true;
    mapInteracting = true;
    mapMutationGen++;
    mapRedraw = true;

    if (checkLine(e)) {
      addLine();
      dragMode = 0;
      return false;
    }

    const mx = p5.mouseX / scale;
    const my = p5.mouseY / scale;

    const isShift = (p5.keyIsDown && p5.keyIsDown(p5.SHIFT)) || (e && e.shiftKey);
    const isMulti = p5.keyIsDown && (p5.keyIsDown(p5.ALT) || (e && e.altKey) || isShift);

    if (isMulti) {
      if (!setSelectNode(true) && isShift && selectedNodes.length === 0) {
        setSelectNetwork(false);
      }
    } else if (dragMode === 3) {
      let hitSelected = false;
      for (const id of selectedNodes) {
        if (nodes[id]) {
          const nx = nodes[id].x ?? (nodes[id] as any).X ?? 0;
          const ny = nodes[id].y ?? (nodes[id] as any).Y ?? 0;
          const r = Math.max(iconSize / 2 + 10, 24);
          if (mx >= nx - r && mx <= nx + r && my >= ny - r && my <= ny + r) {
            hitSelected = true;
            break;
          }
        }
      }
      if (!hitSelected && editDrawItems) {
        for (const id of selectedDrawItems) {
          if (items[id]) {
            const ix = items[id].x ?? (items[id] as any).X ?? 0;
            const iy = items[id].y ?? (items[id] as any).Y ?? 0;
            const iw = items[id].w || (items[id] as any).W || 120;
            const ih = items[id].h || (items[id] as any).H || 40;
            if (mx >= ix - 5 && mx <= ix + iw + 5 && my >= iy - 5 && my <= iy + ih + 5) {
              hitSelected = true;
              break;
            }
          }
        }
      }

      if (!hitSelected) {
        selectedNodes.length = 0;
        selectedDrawItems.length = 0;
        selectedNetwork = "";
        selectedNetworkPort = "";
        setSelectNode(false);
        setSelectItem();
        setSelectNetwork(false);
      }
    } else {
      setSelectNode(false);
      setSelectItem();
      setSelectNetwork(false);
    }

    lastMouseX = mx;
    lastMouseY = my;
    startMouseX = mx;
    startMouseY = my;
    dragMode = 0;
    return false;
  };

  p5.mouseDragged = () => {
    if (!clickInCanvas) return true;
    if (readOnly) {
      const parentEl = (p5 as any)._userNode as HTMLElement | undefined;
      if (parentEl) {
        const dx = p5.mouseX - lastMouseX;
        const dy = p5.mouseY - lastMouseY;
        parentEl.scrollLeft -= dx;
        parentEl.scrollTop -= dy;
      }
      lastMouseX = p5.mouseX;
      lastMouseY = p5.mouseY;
      return false;
    }
    if (p5.mouseButton === p5.RIGHT) return true;

    // Space key or middle click panning
    if (p5.mouseButton === p5.CENTER || (p5.keyIsDown && p5.keyIsDown(32))) {
      const parentEl = (p5 as any)._userNode as HTMLElement | undefined;
      if (parentEl) {
        parentEl.scrollLeft -= (p5.mouseX / scale - lastMouseX) * scale;
        parentEl.scrollTop -= (p5.mouseY / scale - lastMouseY) * scale;
      }
      lastMouseX = p5.mouseX / scale;
      lastMouseY = p5.mouseY / scale;
      return false;
    }

    if (dragMode === 0) {
      if (
        selectedNodes.length > 0 ||
        (editDrawItems && selectedDrawItems.length > 0) ||
        selectedNetwork !== ""
      ) {
        dragMode = 2; // Move mode
        mapMutationGen++;
      } else {
        dragMode = 1; // Select box mode
      }
    }

    if (dragMode === 1) {
      lastMouseX = p5.mouseX / scale;
      lastMouseY = p5.mouseY / scale;
      dragSelectNodes();
    } else if (dragMode === 2) {
      dragMoveNodes();
      lastMouseX = p5.mouseX / scale;
      lastMouseY = p5.mouseY / scale;
    }
    return false;
  };

  p5.mouseReleased = (e?: MouseEvent) => {
    if (readOnly) {
      clickInCanvas = false;
      mapInteracting = false;
      dragMode = 0;
      selectedNodes.length = 0;
      selectedDrawItems.length = 0;
      selectedNetwork = "";
      selectedNetworkPort = "";
      return false;
    }
    if (p5.mouseButton === p5.RIGHT || (e && (e.button === 2 || e.which === 3))) {
      return false;
    }
    mapRedraw = true;

    if (!clickInCanvas) {
      mapInteracting = false;
      selectedNodes.length = 0;
      selectedDrawItems.length = 0;
      selectedNetwork = "";
      selectedNetworkPort = "";
      return true;
    }

    clickInCanvas = false;
    mapInteracting = false;

    if (dragMode === 0) {
      return false;
    }

    if (dragMode === 1) {
      if (selectedNodes.length > 0 || (editDrawItems && selectedDrawItems.length > 0)) {
        dragMode = 3;
      } else {
        dragMode = 0;
      }
      return false;
    }

    if (dragMode === 2) {
      if (draggedNodes.length > 0) {
        const list: { ID: string; X: number; Y: number }[] = [];
        draggedNodes.forEach((id) => {
          if (nodes[id]) {
            const nx = nodes[id].x ?? (nodes[id] as any).X ?? 0;
            const ny = nodes[id].y ?? (nodes[id] as any).Y ?? 0;
            list.push({
              ID: id,
              X: nx,
              Y: ny,
            });
          }
        });
        if (list.length > 0 && !authStore.isReadonly) {
          void trackNodePositionsSave(list);
        }
        draggedNodes.length = 0;
        activeDraggedNodes.clear();
      }
      if (draggedItems.length > 0) {
        if (!authStore.isReadonly) {
          draggedItems.forEach((id) => {
            if (items[id]) {
              void trackDrawItemSave(id, items[id]);
            }
          });
        }
        draggedItems.length = 0;
        activeDraggedItems.clear();
      }
      if (draggedNetwork !== "" && networks[draggedNetwork]) {
        if (!authStore.isReadonly) {
          void trackNetworkSave(draggedNetwork, networks[draggedNetwork]);
        }
        draggedNetwork = "";
        activeDraggedNetwork = "";
      }
      dragMode = 0;
    }
    return false;
  };

  p5.doubleClicked = () => {
    if (selectedNodes.length === 1 && mapCallBack) {
      mapCallBack({
        type: "dblclick",
        Cmd: "nodeDoubleClicked",
        nodeId: selectedNodes[0],
        Param: selectedNodes[0],
      });
    } else if (selectedNetwork && mapCallBack) {
      mapCallBack({
        type: "dblclick",
        Cmd: "networkDoubleClicked",
        networkId: selectedNetwork,
        Param: selectedNetwork,
      });
    } else if (editDrawItems && selectedDrawItems.length === 1 && mapCallBack) {
      mapCallBack({
        type: "dblclick",
        Cmd: "itemDoubleClicked",
        itemId: selectedDrawItems[0],
        Param: selectedDrawItems[0],
      });
    } else if (mapCallBack) {
      const mx = p5.mouseX / scale;
      const my = p5.mouseY / scale;
      if (!isPointOnNodeOrNet(mx, my)) {
        const hitLine = hitTestLine(mx, my);
        if (hitLine) {
          mapCallBack({
            type: "dblclick",
            Cmd: "lineDoubleClicked",
            line: hitLine,
          });
        }
      }
    }
    return true;
  };

  p5.keyReleased = () => {
    if (readOnly) return true;
    if (p5.keyCode === p5.DELETE || p5.keyCode === p5.BACKSPACE) {
      if (selectedNodes.length > 0 && mapCallBack) {
        mapCallBack({
          Cmd: "deleteNodes",
          Param: [...selectedNodes],
        });
        selectedNodes.length = 0;
      } else if (editDrawItems && selectedDrawItems.length > 0 && mapCallBack) {
        mapCallBack({
          Cmd: "deleteDrawItems",
          Param: [...selectedDrawItems],
        });
        selectedDrawItems.length = 0;
      } else if (selectedNetwork !== "" && mapCallBack) {
        mapCallBack({
          Cmd: "deleteNetwork",
          Param: selectedNetwork,
        });
        selectedNetwork = "";
        selectedNetworkPort = "";
      }
      return false;
    }
    if (p5.keyCode === p5.ENTER) {
      p5.doubleClicked();
      return false;
    }
    return true;
  };

  p5.mouseWheel = (event: WheelEvent) => {
    if (event.ctrlKey || event.metaKey) {
      if (event.deltaY < 0) zoom(true);
      else zoom(false);
      return false;
    }
    return true;
  };
};
