// Plan 341: one slim picture instead of paragraphs — how a 转发 travels:
// 你的设备 → 入口 → 隧道 → 落地. Blue = the 隧道 part (built by the admin), green = the 落地 (the
// user's own node). Plan 346: the 利群汇聚 page uses the same strip (teal = the 利群专线, like
// the page's own 利群 pills). Plan 372 (user 12-03): it took too much room — now only a small
// 「ⓘ 问题」 line; the picture opens in a bubble on tap (the 预热 ⓘ bubble, HelpTip), never by
// itself, and nothing is remembered (old `flvx.flow-strip.v1.*` keys are left alone).
import type { LucideIcon } from "lucide-react";

import {
  ArrowRight,
  LogIn,
  LogOut,
  Server,
  Smartphone,
  Waypoints,
} from "lucide-react";

import { HelpTip } from "@/components/help-tip";

type Tone = "device" | "tunnel" | "landing" | "line";
type Page = "forward" | "tunnel" | "leikwan";

interface FlowStep {
  icon: LucideIcon;
  label: string;
  sub?: string;
  tone: Tone;
}

const toneClass: Record<Tone, string> = {
  device:
    "bg-slate-500/10 text-slate-700 dark:bg-slate-400/15 dark:text-slate-200",
  tunnel: "bg-sky-500/15 text-sky-800 dark:bg-sky-400/15 dark:text-sky-200",
  landing:
    "bg-green-500/15 text-green-800 dark:bg-green-400/15 dark:text-green-200",
  line: "bg-teal-500/15 text-teal-800 dark:bg-teal-400/15 dark:text-teal-200",
};
const wordClass: Record<Exclude<Tone, "device">, string> = {
  tunnel: "font-semibold text-sky-700 dark:text-sky-300",
  landing: "font-semibold text-green-700 dark:text-green-300",
  line: "font-semibold text-teal-700 dark:text-teal-300",
};

const FORWARD_STEPS: FlowStep[] = [
  { icon: Smartphone, label: "你的设备", tone: "device" },
  { icon: LogIn, label: "入口", sub: "隧道入口机", tone: "tunnel" },
  { icon: Waypoints, label: "隧道", sub: "中转 / 出口", tone: "tunnel" },
  { icon: Server, label: "落地", sub: "你的节点", tone: "landing" },
];
const TUNNEL_STEPS: FlowStep[] = [
  { icon: Smartphone, label: "用户设备", tone: "device" },
  { icon: LogIn, label: "入口", tone: "tunnel" },
  { icon: Waypoints, label: "中转", sub: "可选", tone: "tunnel" },
  { icon: LogOut, label: "出口", tone: "tunnel" },
  { icon: Server, label: "落地", sub: "用户的节点", tone: "landing" },
];
const LEIKWAN_STEPS: FlowStep[] = [
  { icon: Smartphone, label: "你的设备", tone: "device" },
  { icon: LogIn, label: "入口机", sub: "你的主入口", tone: "line" },
  { icon: Waypoints, label: "利群专线", sub: "端内", tone: "line" },
  { icon: Server, label: "落地", sub: "你的节点", tone: "landing" },
];
const LEIKWAN_ADMIN_STEPS: FlowStep[] = [
  { icon: Smartphone, label: "用户设备", tone: "device" },
  { icon: LogIn, label: "入口机", sub: "主入口", tone: "line" },
  { icon: Waypoints, label: "利群专线", sub: "端内", tone: "line" },
  { icon: Server, label: "落地", sub: "用户的节点", tone: "landing" },
];

const Word = ({
  tone,
  children,
}: {
  tone: Exclude<Tone, "device">;
  children: string;
}) => <span className={wordClass[tone]}>{children}</span>;

function sentence(page: Page, admin: boolean) {
  // Plan 346: the second half is the old header line of 利群汇聚, word for word.
  if (page === "leikwan")
    return admin ? (
      <>
        <Word tone="line">利群专线</Word> = 你建的线路，授权给用户；
        利群专线的转发、授权、入口机都在这一页，不进隧道页和转发页。
      </>
    ) : (
      <>
        <Word tone="line">利群专线</Word> =
        管理员给你的线路；利群专线的转发在这里添加，接你自己的
        <Word tone="landing">落地</Word>，跟「转发」页分开。
      </>
    );
  if (page === "tunnel")
    return (
      <>
        <Word tone="tunnel">隧道</Word> =
        你建的线路，授权给用户；用户在上面建转发、接自己的
        <Word tone="landing">落地</Word>。
      </>
    );
  if (admin)
    return (
      <>
        <Word tone="tunnel">隧道</Word> = 你建好、授权给用户的线路；转发 =
        在线路上接一个
        <Word tone="landing">落地</Word>。
      </>
    );

  return (
    <>
      <Word tone="tunnel">隧道</Word> = 管理员给你的线路；转发 =
      你在线路上接自己的
      <Word tone="landing">落地</Word>。
    </>
  );
}

export function FlowStrip({ page, admin }: { page: Page; admin: boolean }) {
  const steps =
    page === "leikwan"
      ? admin
        ? LEIKWAN_ADMIN_STEPS
        : LEIKWAN_STEPS
      : page === "tunnel"
        ? TUNNEL_STEPS
        : FORWARD_STEPS;

  // Plan 372: only the small 「ⓘ 问题」 line; the picture + sentence live in a
  // bubble (tap / click / hover, Esc) — never open by itself, nothing stored.
  return (
    <div className="mb-3 flex" data-flow-strip="">
      <HelpTip
        label={page === "leikwan" ? "利群汇聚" : "隧道和转发"}
        panelClassName="max-w-[min(21rem,calc(100vw-2rem))] p-3"
        text={page === "leikwan" ? "利群汇聚是什么？" : "隧道和转发是什么？"}
      >
        <div
          aria-label={page === "leikwan" ? "利群转发怎么走" : "转发怎么走"}
          className="flvx-flow-strip space-y-2"
          data-flow-strip-panel=""
          role="group"
        >
          <ol className="flex min-w-0 flex-wrap items-center gap-x-1 gap-y-1.5">
            {steps.map((step, index) => {
              const Icon = step.icon;

              return (
                <li key={step.label} className="flex items-center gap-1">
                  <span
                    className={`inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-semibold leading-5 ${toneClass[step.tone]}`}
                  >
                    <Icon aria-hidden className="shrink-0" size={13} />
                    {step.label}
                    {step.sub && (
                      <span className="ml-0.5 font-normal opacity-90">
                        {step.sub}
                      </span>
                    )}
                  </span>
                  {/* The arrow ends its pill, so a wrapped line starts with a pill. */}
                  {index < steps.length - 1 && (
                    <ArrowRight
                      aria-hidden
                      className="shrink-0 text-default-400"
                      size={13}
                    />
                  )}
                </li>
              );
            })}
          </ol>
          <p className="text-[13px] leading-5 text-default-700">
            {sentence(page, admin)}
          </p>
        </div>
      </HelpTip>
    </div>
  );
}
