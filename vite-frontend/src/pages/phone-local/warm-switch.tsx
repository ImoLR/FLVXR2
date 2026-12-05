import { useState } from "react";
import toast from "react-hot-toast";

import { LabeledSwitch } from "@/pages/leikwan/panel/shared";
import { appCall, appStateCall } from "@/utils/app-bridge";
import { useLocalState, usePhoneLocalPlan } from "@/utils/phone-local";

// Plan 396: this phone's 「转发预热」 (FLVX forwards; separate from the 利群
// 「预热池」 above it, both default on). Only while the App runs a 手机本地
// plan; off = no pre-opened connections, every new one goes straight to the
// entry as today. App only (the bridge call), never in a browser.
export function PhoneLocalWarmSwitch({
  compact = false,
}: {
  compact?: boolean;
}) {
  const plan = usePhoneLocalPlan();
  const local = useLocalState();
  const [busy, setBusy] = useState(false);

  if (!plan || !local) return null;
  const entries = local.entries ?? [];
  const connected = entries.filter((e) => e.connected).length;
  const pool = entries.reduce((a, e) => a + (e.pool || 0), 0);
  const lastErr = entries.find((e) => e.lastError)?.lastError;

  return (
    <div className={compact ? "" : "py-3"} data-phone-local-warm="">
      <LabeledSwitch
        isDisabled={busy}
        isSelected={local.on}
        onValueChange={async (on) => {
          setBusy(true);
          try {
            await appCall("setLocalWarm", { on });
            await appStateCall("getState");
          } catch {
            toast.error("App 没有回应");
          }
          setBusy(false);
        }}
      >
        转发预热
      </LabeledSwitch>
      <p className="pl-11 text-xs leading-5 text-default-500">
        {local.on
          ? `已连入口 ${connected}/${entries.length} · 预热 ${pool} 条`
          : "关闭：转发直连入口，不预先连接"}
        {lastErr ? ` · 最近错误：${lastErr}` : ""}
      </p>
    </div>
  );
}
