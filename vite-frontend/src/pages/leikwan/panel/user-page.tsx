import type {
  LeiKwanEntryNode,
  LeiKwanGrant,
  LeiKwanRule,
  LeiKwanRuleList,
} from "@/api/leikwan-line";

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useNavigate } from "react-router-dom";
import { Link2, Plus, RefreshCw } from "lucide-react";
import toast from "react-hot-toast";

import {
  getLeiKwanRules,
  markLeiKwanNavSeen,
  refreshLeiKwanNav,
} from "@/api/leikwan-line";
import { FlowStrip } from "@/components/flow-strip";
import { HelpTip, TipLines } from "@/components/help-tip";
import { useH5Mode } from "@/hooks/useH5Mode";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import { Pill } from "@/pages/landing/pill";
import { LkCard, LkCardTitle } from "@/pages/leikwan/panel/layout-parts";
import { trimLkFiller, useLkAccordion } from "@/utils/lk-accordion";
import { useLeiKwanRuleActions } from "@/pages/leikwan/panel/rule-actions";
import { LK, OnOff, fmtBytes } from "@/pages/leikwan/panel/shared";
import {
  EntryDomainLine,
  GraceNotice,
  GrantLimitPills,
  MainEntryPill,
} from "@/pages/leikwan/panel/entry-state";
import { LeiKwanGrantDialog } from "@/pages/leikwan/panel/grant-dialog";
import { LeiKwanSubDialog } from "@/pages/leikwan/panel/sub-dialog";
import { useLkLiveRefresh } from "@/pages/leikwan/panel/live-state";
import { TrafficPill } from "@/pages/leikwan/panel/live-switch";
import {
  LineGroupBlock,
  PhoneLineBlock,
  type LineGroup,
} from "@/pages/leikwan/panel/rule-tree";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";

// Plan 270: the user view of 利群汇聚. Only for users with an active 利群
// grant (others are sent back to 主页). Users see their entry, the 备线
// switch, the 专线 they can use and their own 利群 rules — never the
// 利群转发号, owner, 预热 or the 备线 forward ids.
// Plan 376 r3 (user 12-03 night): the admin's layout — the same 「专线 ·
// 转发」 tree (desktop) / 专线 accordion + rule cards (H5) from rule-tree.tsx,
// minus admin-only parts; the header carries the grant (主入口 + 换入口 when
// the admin allowed more than one entry, 备线, 入口域名, 「»»» X」, 利群流量,
// 到期) and never an entry IP; 换入口 = the admin's 换主入口 dialog in its
// user mode (same grace → open → drain → close).

/** r3: the user's allowed entries as dialog options (names, no address). */
const allowedNodes = (g?: LeiKwanGrant | null): LeiKwanEntryNode[] =>
  (g?.allowedEntries || []).map((e) => ({
    id: e.id,
    name: e.name,
    host: "",
    online: e.online,
    leikwanStatus: "running",
    leikwanForwards: 0,
    offlineSince: e.offlineSince,
    entryLabel: e.entryLabel,
    drain: e.drain,
  }));

export function LeiKwanUserView() {
  const h5 = useH5Mode();
  const navigate = useNavigate();
  const [data, setData] = useState<LeiKwanRuleList | null>(null);
  const [loading, setLoading] = useState(false);
  // Plan 272: 「生成订阅」 dialog.
  const [subOpen, setSubOpen] = useState(false);
  // r3: 换入口 (the user's own 主入口 among his allowed entries) — the grant
  // as it was when the dialog opened (the live re-reads below only feed the
  // dialog's live chips; a new object would reset the user's pick).
  const [switchGrant, setSwitchGrant] = useState<LeiKwanGrant | null>(null);
  // Plan 374: bumped by every read; an older reply is dropped.
  const readSeq = useRef(0);

  const load = useCallback(async () => {
    const seq = ++readSeq.current;

    setLoading(true);
    const res = await getLeiKwanRules();

    if (seq !== readSeq.current) return;
    setLoading(false);

    if (res.code !== 0) {
      toast.error(res.msg || "读取利群转发失败");

      return;
    }
    if (res.data.granted === false) {
      // No (active) grant: the page is not for this user.
      void refreshLeiKwanNav();
      toast.error("没有利群汇聚授权");
      navigate("/dashboard", { replace: true });

      return;
    }
    setData(res.data);
  }, [navigate]);

  useEffect(() => {
    markLeiKwanNavSeen();
    void load();
  }, [load]);
  usePullToRefresh(load);
  // Plan 374: 「正在改指 / 正在就绪」 and the grace notice follow the backend
  // without a reload — a silent re-read of the own list (the only call that
  // carries the grant; panel DB) while the grant is in transition. r3: the
  // user's own 换入口 kicks it like the admin's grant save.
  const liveKick = useLkLiveRefresh(
    data?.grant ? [data.grant] : [],
    async () => {
      const seq = ++readSeq.current;
      const res = await getLeiKwanRules();

      if (
        seq !== readSeq.current ||
        res.code !== 0 ||
        res.data.granted === false
      )
        return null;
      setData(res.data);

      return res.data.grant ? [res.data.grant] : [];
    },
  );

  // Plan 355: after a re-render (data reload) the bottom filler keeps only
  // its part on screen.
  useLayoutEffect(() => trimLkFiller());

  const actions = useLeiKwanRuleActions({
    admin: false,
    reload: () => void load(),
    entryLock: !!data?.entryLock,
  });
  // Plan 280: 利群转发数 — 已用 x / N next to 添加转发, greyed at the limit.
  const ruleLimit = data?.ruleLimit;
  const limitFull = !!ruleLimit?.full;
  const limitText = ruleLimit
    ? ruleLimit.unlimited
      ? `已用 ${ruleLimit.used}（不限）`
      : `已用 ${ruleLimit.used} / ${ruleLimit.limit}`
    : "";
  const rules = useMemo(() => data?.rules || [], [data]);
  // r3: every 专线 the user can use is a group (like the admin's tree); a
  // rule on a line no longer listed still gets its group.
  const groups = useMemo<LineGroup[]>(() => {
    const byLine = new Map<number, LeiKwanRule[]>();

    rules.forEach((r) => {
      byLine.set(r.lineId, [...(byLine.get(r.lineId) || []), r]);
    });
    const out: LineGroup[] = (data?.lines || []).map((l) => ({
      id: l.id,
      name: l.name,
      route: l.routeLabel,
      transport: l.transport,
      rules: byLine.get(l.id) || [],
    }));

    byLine.forEach((list, id) => {
      if (!out.some((g) => g.id === id))
        out.push({
          id,
          name: list[0].lineName,
          route: list[0].routeLabel,
          transport: list[0].transport,
          rules: list,
        });
    });

    return out;
  }, [data, rules]);
  // Plan 353: one open 专线 / card; the tapped row never moves (lk-accordion).
  const lineAcc = useLkAccordion<number>();
  const ruleAcc = useLkAccordion(rules.map((r) => r.id));
  const g = data?.grant;
  const canSwitch = !!g?.canSwitch;

  if (!data)
    return (
      <div className="flex justify-center py-16">
        <Spinner />
      </div>
    );

  const subNote = "推荐用订阅：换入口时刷新订阅即可，不用改地址";
  // Plan 346: the account note + the 订阅 tip behind one ⓘ after the chips.
  const chipsTip = (
    <HelpTip label="利群汇聚">
      <TipLines
        lines={[
          "利群转发数跟账号走；利群流量和到期：账号和利群授权谁先用完 / 先到期按谁。",
          canSwitch
            ? "管理员给你开了几个入口：点「换入口」可以自己换主入口，旧入口不会马上断。"
            : "",
          subNote,
        ].filter(Boolean)}
      />
    </HelpTip>
  );
  const openSwitch = () => setSwitchGrant(g || null);
  const grantChips = g && (
    <>
      {canSwitch ? (
        <button
          className="inline-flex max-w-full rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          data-leikwan-entry-chip="self"
          type="button"
          onClick={openSwitch}
        >
          <MainEntryPill
            g={g}
            hint={
              g.mainEntryOnline === false
                ? "：你的利群转发现在连不上，点一下换入口"
                : " · 点一下换入口"
            }
          />
        </button>
      ) : (
        <MainEntryPill
          g={g}
          hint={
            g.mainEntryOnline === false
              ? "：你的利群转发现在连不上，请联系管理员"
              : ""
          }
        />
      )}
      {canSwitch && (
        <Button
          className="h-6 min-w-0 rounded-full px-2.5 text-xs"
          color="secondary"
          data-leikwan-self-switch=""
          size="sm"
          variant="flat"
          onPress={openSwitch}
        >
          换入口
        </Button>
      )}
      <OnOff label="备线" on={g.backupLine} />
      {/* Plan 370: the user's own fixed entry name; r3: + where it points
          (entry names only, amber while re-pointing). */}
      <EntryDomainLine ed={g.entryDomain} mainNodeId={g.mainEntryNodeId} />
      {/* Plan 376 r3 (variant B): one 「»»» X」 chip per entry with traffic. */}
      <TrafficPill live={g.live} />
      {/* r3: 利群流量 used / granted, 到期 (跟账号 / 跟授权). */}
      <GrantLimitPills always g={g} />
      {(g.backupFlow || 0) > 0 && (
        <Pill
          title="你的利群转发走备线用掉的流量，从上次重置算起，也算进总流量（共用的备线只算一次）"
          tone={LK.count}
        >
          备线流量 {fmtBytes(g.backupFlow)}
        </Pill>
      )}
    </>
  );
  const dialogs = (
    <>
      {actions.modals}
      <LeiKwanSubDialog
        admin={false}
        open={subOpen}
        onClose={() => setSubOpen(false)}
      />
      {switchGrant && (
        <LeiKwanGrantDialog
          self
          entries={allowedNodes(switchGrant)}
          entryLock={!!data.entryLock}
          grant={switchGrant}
          isOpen={!!switchGrant}
          lineNames={[]}
          liveGrants={g ? [g] : []}
          mode="entry"
          onClose={() => setSwitchGrant(null)}
          onSaved={() => {
            void load();
            liveKick();
          }}
        />
      )}
    </>
  );
  const addButton = (cls: string, size: "sm" | "md" = "sm") => (
    <Button
      className={cls}
      color="success"
      isDisabled={limitFull}
      size={size}
      startContent={<Plus size={size === "sm" ? 14 : 16} />}
      variant="flat"
      onPress={() => actions.openCreate(lineAcc.open ?? undefined)}
    >
      添加转发
    </Button>
  );
  const limitLine = ruleLimit && (
    <p
      className={`px-1 text-xs ${limitFull ? "text-warning-600 dark:text-warning-400" : "text-default-500"}`}
      data-leikwan-limit=""
    >
      {limitFull ? ruleLimit.error : `利群转发${limitText}`}
    </p>
  );
  const noLines = (
    <div className="px-4 py-8 text-center text-sm text-default-500">
      还没有可用的利群专线
    </div>
  );

  if (h5)
    return (
      <div className="space-y-3" data-leikwan-user="h5">
        <FlowStrip admin={false} page="leikwan" />
        <div
          className="flex flex-wrap items-center gap-1.5"
          data-leikwan-grant-chips=""
        >
          {grantChips}
          {chipsTip}
        </div>
        <GraceNotice entryLock={!!data.entryLock} grant={data.grant} />
        <Button
          className="h-10 w-full"
          color="primary"
          startContent={<Link2 size={16} />}
          onPress={() => setSubOpen(true)}
        >
          生成订阅
        </Button>
        <div className="space-y-1">
          {addButton("h-11 w-full", "md")}
          {limitLine}
        </div>
        {groups.map((x) => (
          <PhoneLineBlock
            key={x.id}
            actions={actions}
            admin={false}
            createDisabled={limitFull}
            data={null}
            group={x}
            item={lineAcc.item(x.id)}
            ruleItem={ruleAcc.item}
          />
        ))}
        {groups.length === 0 && noLines}
        {dialogs}
      </div>
    );

  return (
    <div className="space-y-5" data-leikwan-user="">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 space-y-2.5">
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <h1 className="text-2xl font-bold">利群汇聚</h1>
          </div>
          <div
            className="flex flex-wrap items-center gap-1.5"
            data-leikwan-grant-chips=""
          >
            {grantChips}
            {chipsTip}
          </div>
        </div>
        <div className="flex gap-2">
          <Button
            color="primary"
            startContent={<Link2 size={15} />}
            title="一条订阅链接带上你全部的利群转发"
            onPress={() => setSubOpen(true)}
          >
            生成订阅
          </Button>
          <Button
            color="primary"
            isLoading={loading}
            startContent={!loading && <RefreshCw size={15} />}
            variant="flat"
            onPress={() => void load()}
          >
            刷新
          </Button>
        </div>
      </header>
      {/* Plan 346: one picture instead of the header line (341's strip). */}
      <FlowStrip admin={false} page="leikwan" />
      <GraceNotice entryLock={!!data.entryLock} grant={data.grant} />
      <LkCard className="min-w-0 overflow-hidden" data-leikwan-tree="">
        <div className="border-b border-divider px-4 py-3.5">
          <LkCardTitle
            chip={
              <Pill tone="purple">
                {groups.length} 条专线 · {rules.length} 条转发
              </Pill>
            }
            right={
              <div className="flex flex-wrap items-center gap-2">
                {ruleLimit && (
                  <span
                    className={`text-xs ${limitFull ? "text-warning-600 dark:text-warning-400" : "text-default-500"}`}
                    data-leikwan-limit=""
                    title="利群转发数：只算利群汇聚里的转发，不占总转发数"
                  >
                    {limitFull ? ruleLimit.error : limitText}
                  </span>
                )}
                {addButton("")}
              </div>
            }
            tip="点一条专线看你在上面的转发；入口 = 你的入口域名 : 利群端口，断线时自动走备线，地址不变"
            title="专线 · 转发"
          />
        </div>
        {groups.map((x) => (
          <LineGroupBlock
            key={x.id}
            actions={actions}
            admin={false}
            createDisabled={limitFull}
            data={null}
            group={x}
            item={lineAcc.item(x.id)}
            onChanged={() => void load()}
          />
        ))}
        {groups.length === 0 && noLines}
      </LkCard>
      {dialogs}
    </div>
  );
}
