import { useEffect, useRef } from "react";
import { init, use, type EChartsCoreOption } from "echarts/core";
import { BarChart } from "echarts/charts";
import { GridComponent, TooltipComponent } from "echarts/components";
import { SVGRenderer } from "echarts/renderers";
import { formatNullableCount } from "../lib/analyticsFormat";
use([BarChart, GridComponent, TooltipComponent, SVGRenderer]);
type Props = {
  title: string;
  items: [string, number | null][];
  horizontal?: boolean;
  money?: boolean;
};
const compact = new Intl.NumberFormat("fa", {
  notation: "compact",
  maximumFractionDigits: 1,
});
function options(
  { items, horizontal, money }: Props,
  css: CSSStyleDeclaration,
): EChartsCoreOption {
  const token = (key: string) => css.getPropertyValue("--" + key).trim();
  const color = token(money ? "color-money" : "color-accent");
  const category = {
    type: "category",
    inverse: !!horizontal,
    data: items.map(([label]) => label),
    axisLine: { show: false },
    axisTick: { show: false },
    axisLabel: {
      interval: 0,
      rotate: horizontal ? 0 : 25,
      color: token("text-muted"),
      fontSize: 11,
    },
  };
  const numeric = {
    type: "value",
    min: 0,
    minInterval: 1,
    splitNumber: 3,
    axisLabel: {
      color: token("text-muted"),
      formatter: (n: number) => compact.format(n),
    },
    splitLine: { lineStyle: { color: token("border-subtle") } },
  };
  return {
    animation: false,
    textStyle: { fontFamily: "Vazirmatn, sans-serif" },
    grid: { top: 16, left: 10, bottom: 8, right: 24, outerBoundsMode: "same" },
    tooltip: {
      trigger: "item",
      renderMode: "richText",
      confine: true,
      backgroundColor: "#171a21",
      borderWidth: 0,
      textStyle: { color: "#fff" },
      valueFormatter: (n: number) =>
        formatNullableCount(n) + (money ? " ریال" : ""),
    },
    xAxis: horizontal ? numeric : category,
    yAxis: horizontal ? { ...category, position: "right" } : numeric,
    series: [
      {
        type: "bar",
        barMaxWidth: 30,
        data: items.map(([, n]) => n),
        itemStyle: {
          borderRadius: horizontal ? [0, 5, 5, 0] : [5, 5, 0, 0],
          color: {
            type: "linear",
            x: 0,
            y: horizontal ? 0 : 1,
            x2: horizontal ? 1 : 0,
            y2: 0,
            colorStops: [
              { offset: 0, color: color + "35" },
              { offset: 0.96, color: color + "66" },
              { offset: 0.96, color },
              { offset: 1, color },
            ],
          },
        },
      },
    ],
  };
}
export function EChart(props: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const chart = useRef<ReturnType<typeof init> | null>(null);
  const latest = useRef(props);
  useEffect(() => {
    const el = ref.current!;
    function draw() {
      if (!el.clientWidth || !el.clientHeight) return;
      chart.current ??= init(el, undefined, { renderer: "svg" });
      chart.current.resize();
      chart.current.setOption(
        options(latest.current, getComputedStyle(el)),
        true,
      );
    }
    const theme = new MutationObserver(draw);
    theme.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });
    const resize =
      typeof ResizeObserver !== "undefined" ? new ResizeObserver(draw) : null;
    resize?.observe(el);
    draw();
    return () => {
      theme.disconnect();
      resize?.disconnect();
      chart.current?.dispose();
      chart.current = null;
    };
  }, []);
  useEffect(() => {
    latest.current = props;
    chart.current?.setOption(
      options(props, getComputedStyle(ref.current!)),
      true,
    );
  }, [props]);
  return (
    <div
      role="img"
      aria-label={
        props.title +
        " · " +
        props.items
          .map(([k, v]) => k + " " + formatNullableCount(v))
          .join(" · ")
      }
      className="report-chart"
      dir="ltr"
      ref={ref}
    />
  );
}
