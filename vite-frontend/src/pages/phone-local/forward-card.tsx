import { Smartphone } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import toast from "react-hot-toast";

import { subLinkURL } from "@/api/sub-link";
import { copyToClipboard } from "@/pages/landing/link-card";
import { Button } from "@/shadcn-bridge/heroui/button";
import { appStateCall, isAppMode } from "@/utils/app-bridge";
import {
  bootPhoneLocal,
  phoneLocalSub,
  reportPortBusy,
  useLocalState,
  usePhoneLocalPlan,
  type PhoneLocalSub,
} from "@/utils/phone-local";

// Plan 396: the 转发 page inside the App — 手机本地 status (entries connected,
// pool, last error), the 手机本地订阅, and the 「请刷新订阅」 notice after a
// phone port moved. Renders nothing in a browser or with the module off.
export function PhoneLocalForwardCard() {
  const app = isAppMode();

  useEffect(() => {
    if (app) void bootPhoneLocal(true);
  }, [app]);
  if (!app) return null;

  return <PhoneLocalForwardCardInner />;
}

function PhoneLocalForwardCardInner() {
  const plan = usePhoneLocalPlan();
  const local = useLocalState();
  const [sub, setSub] = useState<PhoneLocalSub | null>(null);
  const [busyMsg, setBusyMsg] = useState("");
  const [loading, setLoading] = useState(false);
  const reported = useRef(new Set<string>());

  useEffect(() => {
    if (!plan) return;
    void phoneLocalSub(false).then((r) => setSub(r.sub));
  }, [plan]);

  // The pool numbers / 预热 tags: a local bridge call now and every 15 s
  // while this page is visible (the App pauses the WebView in the background).
  useEffect(() => {
    if (!plan) return;
    void appStateCall("getState").catch(() => {});
    const t = window.setInterval(() => {
      if (document.visibilityState === "visible") {
        void appStateCall("getState").catch(() => {});
      }
    }, 15000);

    return () => window.clearInterval(t);
  }, [plan]);

  // A port another app holds on this phone → the panel moves it (once per
  // forward and port in this page's life).
  useEffect(() => {
    if (!plan || !local) return;
    for (const f of local.forwards ?? []) {
      const key = `${f.forwardId}:${f.localPort}`;

      if (!f.busy || reported.current.has(key)) continue;
      reported.current.add(key);
      void reportPortBusy(f.forwardId, f.localPort).then((r) => {
        if (r?.moved) {
          setBusyMsg(
            `手机端口 ${f.localPort} 被手机上的其他 App 占用，已换成 ${r.port}，请在代理客户端里刷新订阅`,
          );
        }
      });
    }
  }, [plan, local]);

  if (!plan) return null;
  const entries = local?.entries ?? [];
  const connected = entries.filter((e) => e.connected).length;
  const pool = entries.reduce((a, e) => a + (e.pool || 0), 0);
  const lastErr = entries.find((e) => e.lastError)?.lastError;
  const n = plan.forwards?.length ?? 0;

  const makeSub = async () => {
    setLoading(true);
    const r = await phoneLocalSub(true);

    setLoading(false);
    if (r.error || !r.sub) {
      toast.error(r.error || "生成失败");

      return;
    }
    setSub(r.sub);
    if (await copyToClipboard(subLinkURL(r.sub.token)))
      toast.success("手机本地订阅链接已复制，在代理客户端里导入");
    else toast.error("复制失败");
  };

  return (
    <div
      data-phone-local-card
      className="mb-4 rounded-xl border border-divider bg-content1 p-3 text-sm"
    >
      <div className="flex flex-wrap items-center gap-2">
        <Smartphone aria-hidden className="h-4 w-4 text-default-500" />
        <span className="font-semibold text-foreground">手机本地</span>
        <span className="text-xs text-default-500">
          {n} 条转发走本机 127.0.0.1
        </span>
        <span
          className={`rounded-lg px-2 py-px text-[11px] font-semibold ${
            local?.on === false
              ? "bg-slate-500/10 text-slate-500"
              : "bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
          }`}
        >
          转发预热 {local?.on === false ? "关" : "开"}
        </span>
      </div>
      <p className="mt-1 text-xs text-default-500">
        {local
          ? `已连入口 ${connected}/${entries.length} · 预热 ${pool} 条`
          : "手机本地转发还没启动"}
        {lastErr ? ` · 最近错误：${lastErr}` : ""}
      </p>
      {busyMsg ? (
        <p className="mt-1 text-xs font-medium text-amber-700 dark:text-amber-300">
          {busyMsg}
        </p>
      ) : null}
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <Button
          color="primary"
          isLoading={loading}
          size="sm"
          variant="flat"
          onPress={makeSub}
        >
          {sub ? "复制手机本地订阅" : "生成手机本地订阅"}
        </Button>
        {sub ? (
          <span className="text-xs text-default-500">
            「{sub.name}」 · {sub.nodes} 个节点 · 节点地址 127.0.0.1
          </span>
        ) : null}
      </div>
    </div>
  );
}
