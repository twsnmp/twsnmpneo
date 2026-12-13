import * as echarts from "echarts";
import type { FDBTableEnt } from "../api";
import { isDarkMode } from "./utils";

export const renderFDBTableGraph = (
  container: HTMLElement,
  fdbTable: FDBTableEnt[],
  existingChart?: echarts.ECharts | null
): echarts.ECharts => {
  if (existingChart) {
    existingChart.dispose();
  }

  const dark = isDarkMode();
  const chart = echarts.init(container, dark ? "dark" : undefined);

  const nodeMap = new Map<string, any>();
  const edgeMap = new Map<string, any>();

  for (const f of fdbTable) {
    const portLabel = f.PortName ? `${f.PortName} (#${f.Port})` : `Port ${f.Port}`;
    const targetLabel = f.Node ? `${f.Node} (${f.MAC})` : f.MAC;
    const edgeKey = `${portLabel}|${targetLabel}`;

    const existingEdge = edgeMap.get(edgeKey);
    if (!existingEdge) {
      edgeMap.set(edgeKey, {
        source: portLabel,
        target: targetLabel,
        value: 1,
        lineStyle: { width: 1.2 },
      });
    } else {
      existingEdge.value += 1;
    }

    const portNode = nodeMap.get(portLabel);
    if (!portNode) {
      nodeMap.set(portLabel, {
        name: portLabel,
        value: 1,
        draggable: true,
        category: 0,
        symbolSize: 10,
      });
    } else {
      portNode.value += 1;
      portNode.category = 1;
      portNode.symbolSize = Math.min(18, 10 + portNode.value);
    }

    if (!nodeMap.has(targetLabel)) {
      nodeMap.set(targetLabel, {
        name: targetLabel,
        value: 1,
        draggable: true,
        category: 2,
        symbolSize: 6,
      });
    }
  }

  const categories = [
    { name: "Port", itemStyle: { color: "#0ea5e9" } },
    { name: "Multi-MAC Port", itemStyle: { color: "#e11d48" } },
    { name: "Node / MAC", itemStyle: { color: "#f59e0b" } },
  ];

  const option: echarts.EChartsOption = {
    backgroundColor: "transparent",
    tooltip: {
      trigger: "item",
      textStyle: { fontSize: 11 },
    },
    legend: [
      {
        orient: "vertical",
        top: 12,
        left: 16,
        textStyle: {
          fontSize: 11,
          color: dark ? "#cbd5e1" : "#334155",
        },
        data: categories.map((c) => c.name),
      },
    ],
    animationDurationUpdate: 600,
    series: [
      {
        name: "FDB",
        type: "graph",
        layout: "circular",
        top: 100,
        bottom: 100,
        left: 140,
        right: 140,
        circular: {
          rotateLabel: true,
        },
        data: Array.from(nodeMap.values()),
        links: Array.from(edgeMap.values()),
        categories,
        roam: true,
        label: {
          show: true,
          position: "right",
          formatter: "{b}",
          fontSize: 10,
          color: dark ? "#e2e8f0" : "#1e293b",
        },
        lineStyle: {
          color: "source",
          curveness: 0.25,
          opacity: 0.7,
        },
        emphasis: {
          focus: "adjacency",
          lineStyle: { width: 3 },
        },
      },
    ],
  };

  chart.setOption(option);
  return chart;
};
