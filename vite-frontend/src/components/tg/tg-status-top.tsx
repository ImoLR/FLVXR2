// Plan 435: the top of 「我的状态」 (/tg) — the 账号 tile (next to the 总流量
// tile, see tg-traffic.tsx FlowTile) and one slim 订阅 strip under both.
//   账号 tile: avatar + login name, 正常 (+ 管理员) tag, 「还有 x 天」 tag + ⓘ
//     (date); 切换账号 = a small round PURPLE ⇄ in the corner, only when this
//     Telegram has ≥ 2 linked accounts (same action as before).
//   订阅 strip: icon + 「订阅」 + client select + 复制订阅 on one line (wraps
//     under the title only when the screen is too narrow); ≥ 2 subscriptions:
//     a count tag and one compact row per subscription (name + select + copy).

import type { TgStatus } from "@/api/tgpanel";

import { useState } from "react";
import toast from "react-hot-toast";
import { ArrowLeftRight, CalendarDays, Copy, Link2 } from "lucide-react";

import { subLinkURL } from "@/api/sub-link";
import { HelpTip } from "@/components/help-tip";
import { Tile } from "@/components/tg/tg-cards";
import {
  Avatar,
  CARD_CLASS,
  Tag,
  accountState,
  expiryInfo,
} from "@/components/tg/tg-ui";
import { copyToClipboard } from "@/pages/landing/link-card";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import { requestAccountSwitch } from "@/utils/tg-webapp";

/** Client formats of a subscription link (?t=, as the panel serves them). */
const CLIENTS: { t: string; label: string }[] = [
  { t: "clash", label: "Clash / Mihomo / Stash" },
  { t: "singbox", label: "sing-box" },
  { t: "base64", label: "Shadowrocket / v2rayN / v2rayNG" },
  { t: "surge", label: "Surge" },
  { t: "surfboard", label: "Surfboard" },
  { t: "loon", label: "Loon" },
  { t: "qx", label: "Quantumult X" },
];

/** 账号 tile (left of 总流量). */
export function AccountTile({ st, multi }: { st: TgStatus; multi: boolean }) {
  const u = st.user;
  const state = accountState(u.status, u.expTime);
  const exp = expiryInfo(u.expTime);
  const admin = u.roleId === 0;
  // round 3: 「已过期 3 天」 already says it — no 2nd red tag
  const showState = !(exp.expired && u.status !== 0);

  return (
    <Tile name="account">
      <div className="flex min-h-8 items-center gap-2">
        <Avatar id={u.id} name={u.name} size={32} />
        {/* a long login name may take 2 lines (half a phone is narrow) */}
        <span className="line-clamp-2 min-w-0 flex-1 text-base font-semibold leading-5 [overflow-wrap:anywhere]">
          {u.name}
        </span>
        {multi ? (
          <button
            aria-label="切换账号"
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-purple-500/20 text-purple-700 ring-1 ring-purple-500/50 transition-opacity active:opacity-70 dark:bg-purple-400/25 dark:text-purple-200 dark:ring-purple-400/50"
            data-tg-switch=""
            title="切换账号"
            type="button"
            onClick={requestAccountSwitch}
          >
            <ArrowLeftRight className="h-4 w-4" />
          </button>
        ) : null}
      </div>
      {/* the tags sit at the bottom, level with the 总流量 tile's last row */}
      <div className="mt-auto flex min-w-0 flex-col items-start gap-1.5 pt-2.5">
        {admin || showState ? (
          <div className="flex flex-wrap gap-1.5">
            {admin ? <Tag tone="blue">管理员</Tag> : null}
            {showState ? <Tag tone={state.tone}>{state.text}</Tag> : null}
          </div>
        ) : null}
        <span
          data-tg-expiry
          className="inline-flex max-w-full items-center gap-0.5"
        >
          <Tag icon={<CalendarDays />} tone={exp.tone}>
            {exp.text}
          </Tag>
          {exp.tip ? <HelpTip label="到期日期">{exp.tip}</HelpTip> : null}
        </span>
      </div>
    </Tile>
  );
}

/** Client select + 复制订阅 of one subscription. */
function SubControls({
  sub,
  className = "",
}: {
  sub: TgStatus["subs"][number];
  className?: string;
}) {
  const [t, setT] = useState("");
  const copy = async () => {
    const url = subLinkURL(sub.token) + (t ? `?t=${t}` : "");

    if (await copyToClipboard(url)) toast.success("订阅链接已复制");
    else toast.error("复制失败，请到完整面板「订阅」页复制");
  };

  return (
    <div className={`flex gap-2 ${className}`} data-tg-status-sub={sub.id}>
      <select
        aria-label="客户端"
        className="h-9 min-w-0 flex-1 rounded-lg border-0 bg-violet-500/10 px-2.5 text-sm font-medium text-violet-800 outline-none focus:ring-2 focus:ring-violet-400/50 dark:bg-violet-400/15 dark:text-violet-200"
        value={t}
        onChange={(e) => setT(e.target.value)}
      >
        <option value="">自动识别客户端</option>
        {CLIENTS.map((c) => (
          <option key={c.t} value={c.t}>
            {c.label}
          </option>
        ))}
      </select>
      <Button
        className="h-9 shrink-0 gap-1.5 px-3 font-semibold"
        color="primary"
        size="sm"
        startContent={<Copy className="h-4 w-4" />}
        onPress={() => void copy()}
      >
        复制订阅
      </Button>
    </div>
  );
}

// The controls stay on the title's line while the select keeps ≥ ~8 em;
// narrower screens put them on their own line under 「订阅」.
const CONTROLS = "min-w-[15.5rem] flex-1";

/** The slim 订阅 strip (only when the panel's 订阅 is on). */
export function SubStrip({ st }: { st: TgStatus }) {
  const subs = st.subs;
  const label = (
    <span className="flex shrink-0 items-center gap-1.5">
      <Link2
        aria-hidden
        className="h-4 w-4 text-violet-600 dark:text-violet-400"
      />
      <span className="text-sm font-semibold">订阅</span>
    </span>
  );

  return (
    <Card className={CARD_CLASS} data-tg-status-card="subs">
      <CardBody className="p-3">
        {subs.length <= 1 ? (
          <div className="flex flex-wrap items-center gap-x-2.5 gap-y-2">
            {label}
            {subs.length === 1 ? (
              <SubControls className={CONTROLS} sub={subs[0]} />
            ) : (
              <span className="min-w-0 flex-1 text-sm text-default-500">
                还没有订阅链接，可在完整面板「订阅」页生成
              </span>
            )}
          </div>
        ) : (
          <>
            <div className="flex items-center gap-2">
              {label}
              <Tag tone="violet">{subs.length} 条</Tag>
            </div>
            <div className="mt-1 divide-y divide-divider">
              {subs.map((s) => (
                <div
                  key={s.id}
                  className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5 py-2 last:pb-0"
                >
                  <span className="min-w-0 max-w-full truncate text-sm font-medium text-default-700">
                    {s.name || "订阅"}
                  </span>
                  <SubControls className={CONTROLS} sub={s} />
                </div>
              ))}
            </div>
          </>
        )}
      </CardBody>
    </Card>
  );
}
