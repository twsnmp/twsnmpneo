import * as echarts from "echarts";
import "echarts-gl";

let chart: any;

export interface PingChartLabels {
  responseTime: string;
  sendTtl: string;
  recvTtl: string;
}

export const getPingChartOption = (labels: PingChartLabels) => {
  return {
    title: { show: false },
    tooltip: {
      trigger: "axis",
      axisPointer: { type: "shadow" },
    },
    grid: {
      left: "5%",
      right: "5%",
      top: 40,
      bottom: 50,
    },
    legend: {
      top: 10,
      data: [labels.responseTime, labels.sendTtl, labels.recvTtl],
      textStyle: { color: "#94a3b8", fontSize: 11 },
    },
    xAxis: {
      type: "time",
      axisLabel: {
        color: "#94a3b8",
        fontSize: 9,
        formatter(value: any) {
          const date = new Date(value);
          return echarts.time.format(date, "{yyyy}/{MM}/{dd} {HH}:{mm}:{ss}", false);
        },
      },
      axisLine: { lineStyle: { color: "#475569" } },
      splitLine: { show: false },
    },
    yAxis: [
      {
        type: "value",
        name: labels.responseTime,
        nameTextStyle: { color: "#94a3b8", fontSize: 10 },
        axisLabel: { color: "#94a3b8", fontSize: 9 },
        axisLine: { lineStyle: { color: "#475569" } },
        splitLine: { lineStyle: { color: "rgba(255, 255, 255, 0.08)" } },
      },
      {
        type: "value",
        name: "TTL",
        nameTextStyle: { color: "#94a3b8", fontSize: 10 },
        axisLabel: { color: "#94a3b8", fontSize: 9 },
        axisLine: { lineStyle: { color: "#475569" } },
        splitLine: { show: false },
      },
    ],
    series: [
      {
        name: labels.responseTime,
        color: "#06b6d4",
        type: "line",
        showSymbol: true,
        symbolSize: 4,
        data: [] as any[],
      },
      {
        name: labels.sendTtl,
        color: "#eab308",
        type: "line",
        showSymbol: false,
        yAxisIndex: 1,
        data: [] as any[],
      },
      {
        name: labels.recvTtl,
        color: "#f43f5e",
        type: "line",
        showSymbol: false,
        yAxisIndex: 1,
        data: [] as any[],
      },
    ],
  };
};

export const showPingHistogram = (divId: string, results: any[], countLabel: string) => {
  const container = document.getElementById(divId);
  if (!container || !results || results.length === 0) return null;
  if (chart) {
    chart.dispose();
  }
  chart = echarts.init(container, "dark");

  const rtts = results
    .filter((r) => r.Stat === 1)
    .map((r) => Number((r.Time / 1e6).toFixed(2)));

  if (rtts.length === 0) return null;

  const min = Math.min(...rtts);
  const max = Math.max(...rtts);
  const binCount = Math.min(15, Math.max(5, Math.ceil(Math.sqrt(rtts.length))));
  const step = (max - min) / binCount || 1;
  const bins = new Array(binCount).fill(0);
  const labels: string[] = [];

  for (let i = 0; i < binCount; i++) {
    const start = min + i * step;
    const end = start + step;
    labels.push(`${start.toFixed(1)}-${end.toFixed(1)}ms`);
  }

  for (const v of rtts) {
    let idx = Math.floor((v - min) / step);
    if (idx >= binCount) idx = binCount - 1;
    bins[idx]++;
  }

  const option = {
    title: { show: false },
    tooltip: { trigger: "axis" },
    grid: { left: "8%", right: "8%", top: 30, bottom: 45 },
    xAxis: {
      type: "category",
      data: labels,
      axisLabel: { color: "#94a3b8", fontSize: 9, rotate: 30 },
      axisLine: { lineStyle: { color: "#475569" } },
    },
    yAxis: {
      type: "value",
      name: countLabel,
      axisLabel: { color: "#94a3b8", fontSize: 9 },
      splitLine: { lineStyle: { color: "rgba(255, 255, 255, 0.08)" } },
    },
    series: [
      {
        name: countLabel,
        type: "bar",
        color: "#06b6d4",
        barWidth: "60%",
        data: bins,
      },
    ],
  };

  chart.setOption(option);
  chart.resize();
  return chart;
};

export interface PingSmokeLabels {
  responseTimeSeconds: string;
  medianRtt: string;
  smokeRange: string;
  lossRate: string;
  jitter: string;
}

export const showPingSmokeChart = (
  divId: string,
  results: any[],
  labels: PingSmokeLabels,
) => {
  const container = document.getElementById(divId);
  if (!container || !results || results.length === 0) return null;
  if (chart) {
    chart.dispose();
  }

  // PingDialog stores newest result at index 0; reverse to chronological order
  const ordered = [...results].reverse();

  let windowSize = 5;
  if (ordered.length >= 1000) {
    windowSize = 25;
  } else if (ordered.length >= 300) {
    windowSize = 10;
  } else if (ordered.length < 10) {
    windowSize = Math.max(1, Math.floor(ordered.length / 2));
  }

  const times: string[] = [];
  const minData: (number | null)[] = [];
  const diffData: (number | null)[] = [];
  const medianData: (number | null)[] = [];
  const maxData: (number | null)[] = [];
  const jitterData: (number | null)[] = [];
  const lossData: any[] = [];
  const lossDetails: string[] = [];

  for (let i = 0; i < ordered.length; i += windowSize) {
    const chunk = ordered.slice(i, i + windowSize);
    const lastResult = chunk[chunk.length - 1];
    const t = new Date(lastResult.TimeStamp * 1000);
    const timeStr = echarts.time.format(t, "{yyyy}/{MM}/{dd} {HH}:{mm}:{ss}", false);
    times.push(timeStr);

    const valids: number[] = [];
    let lossCount = 0;

    chunk.forEach((r: any) => {
      if (r.Stat === 1 || r.Stat === 4) {
        valids.push(r.Time / 1e9);
      } else {
        lossCount++;
      }
    });

    const lossRatePct = (lossCount / chunk.length) * 100;
    const lossVal = Number(lossRatePct.toFixed(1));
    let lossBarColor = "rgba(239, 68, 68, 0.15)";
    if (lossVal > 50) {
      lossBarColor = "#ef4444";
    } else if (lossVal > 0) {
      lossBarColor = "#f59e0b";
    }
    lossData.push({
      value: lossVal,
      itemStyle: {
        color: lossBarColor,
      },
    });
    lossDetails.push(`${lossCount} / ${chunk.length} pkts (${lossVal}%)`);

    if (valids.length > 0) {
      valids.sort((a, b) => a - b);
      const min = valids[0];
      const max = valids[valids.length - 1];
      const jitter = max - min;
      const midIdx = Math.floor(valids.length / 2);
      const median =
        valids.length % 2 === 0 ? (valids[midIdx - 1] + valids[midIdx]) / 2 : valids[midIdx];

      minData.push(Number(min.toFixed(6)));
      diffData.push(Number(jitter.toFixed(6)));
      medianData.push(Number(median.toFixed(6)));
      maxData.push(Number(max.toFixed(6)));
      jitterData.push(Number(jitter.toFixed(6)));
    } else {
      minData.push(null);
      diffData.push(null);
      medianData.push(null);
      maxData.push(null);
      jitterData.push(null);
    }
  }

  chart = echarts.init(container, "dark");
  const option: any = {
    title: { show: false },
    tooltip: {
      trigger: "axis",
      axisPointer: { type: "shadow" },
      formatter(params: any) {
        if (!params || params.length === 0) return "";
        const idx = params[0].dataIndex;
        const time = times[idx];
        const minVal = minData[idx] !== null ? `${minData[idx]} s` : "N/A";
        const medVal = medianData[idx] !== null ? `${medianData[idx]} s` : "N/A";
        const maxVal = maxData[idx] !== null ? `${maxData[idx]} s` : "N/A";
        const jitVal = jitterData[idx] !== null ? `${jitterData[idx]} s` : "N/A";
        const lossVal = lossDetails[idx];

        return (
          `<div class="text-xs font-sans space-y-1">` +
          `<div class="font-bold border-b border-gray-600 pb-1 mb-1">${time}</div>` +
          `<div><span class="inline-block w-3 h-3 mr-1 bg-[#00fea8] rounded-full"></span>${labels.medianRtt}: <strong>${medVal}</strong></div>` +
          `<div><span class="inline-block w-3 h-3 mr-1 bg-[#38bdf8] rounded-sm"></span>Smoke (Min-Max): ${minVal} ~ ${maxVal}</div>` +
          `<div>${labels.jitter}: ${jitVal}</div>` +
          `<div>${labels.lossRate}: <strong>${lossVal}</strong></div>` +
          `</div>`
        );
      },
    },
    grid: {
      left: "7%",
      right: "7%",
      top: 45,
      bottom: 60,
    },
    legend: {
      top: 15,
      data: [labels.medianRtt, labels.smokeRange, labels.lossRate],
      textStyle: {
        color: "#ccc",
        fontSize: 10,
      },
    },
    xAxis: {
      type: "category",
      data: times,
      axisLabel: {
        color: "#ccc",
        fontSize: 8,
      },
      axisLine: {
        lineStyle: { color: "#ccc" },
      },
    },
    yAxis: [
      {
        type: "value",
        name: labels.responseTimeSeconds,
        nameTextStyle: { color: "#ccc", fontSize: 10 },
        axisLabel: { color: "#ccc", fontSize: 8 },
        axisLine: { lineStyle: { color: "#ccc" } },
        splitLine: { lineStyle: { color: "rgba(255, 255, 255, 0.1)" } },
      },
      {
        type: "value",
        name: labels.lossRate,
        min: 0,
        max: 100,
        nameTextStyle: { color: "#ccc", fontSize: 10 },
        axisLabel: {
          color: "#ccc",
          fontSize: 8,
          formatter: "{value}%",
        },
        axisLine: { lineStyle: { color: "#ccc" } },
        splitLine: { show: false },
      },
    ],
    series: [
      {
        name: "Smoke Base",
        type: "line",
        stack: "smoke",
        symbol: "none",
        lineStyle: { opacity: 0 },
        data: minData,
      },
      {
        name: labels.smokeRange,
        type: "line",
        stack: "smoke",
        symbol: "none",
        color: "#38bdf8",
        lineStyle: { opacity: 0 },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: "rgba(56, 189, 248, 0.65)" },
            { offset: 1, color: "rgba(56, 189, 248, 0.12)" },
          ]),
        },
        data: diffData,
      },
      {
        name: labels.medianRtt,
        type: "line",
        showSymbol: true,
        symbolSize: 6,
        color: "#00fea8",
        itemStyle: { color: "#00fea8" },
        lineStyle: { width: 2, color: "#00fea8" },
        data: medianData,
      },
      {
        name: labels.lossRate,
        type: "bar",
        yAxisIndex: 1,
        barWidth: "40%",
        color: "#f59e0b",
        itemStyle: { color: "#f59e0b" },
        data: lossData,
      },
    ],
  };

  chart.setOption(option);
  chart.resize();
  return chart;
};

export interface Ping3DLabels {
  size: string;
  dateTime: string;
  responseTimeSeconds: string;
  seriesName: string;
}

export const showPing3DChart = (
  divId: string,
  results: any[],
  labels: Ping3DLabels,
) => {
  const container = document.getElementById(divId);
  if (!container || !results || results.length === 0) return null;
  if (chart) {
    chart.dispose();
  }

  let maxRtt = 0.0;
  const data: any[] = [];
  const ordered = [...results].reverse();
  ordered.forEach((r: any) => {
    if (r.Stat !== 1) {
      return;
    }
    const t = new Date(r.TimeStamp * 1000);
    const rtt = r.Time / 1e9;
    if (rtt > maxRtt) {
      maxRtt = rtt;
    }
    data.push([r.Size, t, rtt]);
  });

  chart = echarts.init(container, "dark");
  const options: any = {
    title: { show: false },
    tooltip: {},
    animationDurationUpdate: 1500,
    animationEasingUpdate: "quinticInOut",
    visualMap: {
      show: false,
      min: 0,
      max: maxRtt > 0 ? maxRtt : 0.001,
      dimension: 2,
      inRange: {
        color: [
          "#1710c0",
          "#0b9df0",
          "#00fea8",
          "#00ff0d",
          "#f5f811",
          "#f09a09",
          "#fe0300",
        ],
      },
    },
    xAxis3D: {
      type: "value",
      name: labels.size,
      nameTextStyle: { color: "#ccc", fontSize: 12, margin: 2 },
      axisLabel: { color: "#ccc", fontSize: 10, margin: 2 },
      axisLine: { lineStyle: { color: "#ccc" } },
    },
    yAxis3D: {
      type: "time",
      name: labels.dateTime,
      nameTextStyle: { color: "#ccc", fontSize: 12, margin: 2 },
      axisLabel: {
        color: "#ccc",
        fontSize: 8,
        formatter(value: any) {
          const date = new Date(value);
          return echarts.time.format(date, "{yyyy}/{MM}/{dd} {HH}:{mm}", false);
        },
      },
      axisLine: { lineStyle: { color: "#ccc" } },
    },
    zAxis3D: {
      type: "value",
      name: labels.responseTimeSeconds,
      nameTextStyle: { color: "#ccc", fontSize: 12, margin: 2 },
      axisLabel: { color: "#ccc", fontSize: 8, margin: 2 },
      axisLine: { lineStyle: { color: "#ccc" } },
    },
    grid3D: {
      axisLine: { lineStyle: { color: "#ccc" } },
      axisPointer: { lineStyle: { color: "#ccc" } },
      viewControl: { projection: "orthographic" },
    },
    series: [
      {
        name: labels.seriesName,
        type: "scatter3D",
        symbolSize: 10,
        dimensions: [labels.size, labels.dateTime, labels.responseTimeSeconds],
        data,
      },
    ],
  };

  chart.setOption(options);
  chart.resize();
  return chart;
};
