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
import { useH5Mode } from "@/hooks/useH5Mode";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import { Pill } from "@/pages/landing/pill";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { LkCard, LkCardTitle, LkTab } from "@/pages/leikwan/panel/layout-parts";
import {
  dropLkFiller,
  trimLkFiller,
  useLkAccordion,
} from "@/utils/lk-accordion";
import { useLeiKwanRuleActions } from "@/pages/leikwan/panel/rule-actions";
import { GraceNotice } from "@/pages/leikwan/panel/entry-state";
import {
  UserEntryCard,
  UserFlowCard,
  userEntryAttention,
} from "@/pages/leikwan/panel/grant-card";
import { LeiKwanGrantDialog } from "@/pages/leikwan/panel/grant-dialog";
import { LeiKwanSubDialog } from "@/pages/leikwan/panel/sub-dialog";
import { useLkLiveRefresh } from "@/pages/leikwan/panel/live-state";
import {
  LineGroupBlock,
  PhoneLineBlock,
  RULE_TREE_CONTAINER,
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
// minus admin-only parts; never an entry IP; 换入口 = the admin's 换主入口
// dialog in its user mode (same grace → open → drain → close).
// r4 (user, r3 gallery): no chip heap on top — the admin page's structure:
// a 「流量」 card (closed: 已用 / 总量) and an 「入口」 card with the admin
// grant card's rows (主入口 + 换入口, 域名, 备线, 旧入口, 流量 »»»); H5 =
// tabs 转发 / 入口 under the 流量 card, desktop = the admin's grid (专线 ·
// 转发 left, 流量 + 入口 right). The live banners stay on top.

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
  // r4 (user 12-03 night): H5 tabs 转发 / 入口 (like the admin's) and the
  // 「流量」 card (closed by default, like the admin's 套餐流量 block).
  const [tab, setTab] = useState<"rules" | "entry">("rules");
  const [flowOpen, setFlowOpen] = useState(false);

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

  // Plan 355: the bottom filler does not follow a tab switch; after a
  // re-render (data reload) it keeps only its part on screen.
  useLayoutEffect(() => dropLkFiller(), [tab]);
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

  const openSwitch = () => setSwitchGrant(g || null);
  // r4: the admin's 「套餐流量 x / y ＋」 block → the user's 「流量」 card;
  // his grant → the 入口 card (both: desktop right column, H5 top / tab).
  const flowCard = (cls = "") =>
    g && (
      <UserFlowCard
        className={cls}
        g={g}
        open={flowOpen}
        onToggle={() => setFlowOpen((o) => !o)}
      />
    );
  const entryCard = g && (
    <UserEntryCard g={g} onSwitch={canSwitch ? openSwitch : undefined} />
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
    <span
      className={`shrink-0 text-xs ${limitFull ? "text-warning-600 dark:text-warning-400" : "text-default-500"}`}
      data-leikwan-limit=""
      title={
        limitFull
          ? ruleLimit.error
          : "利群转发数：只算利群汇聚里的转发，不占总转发数"
      }
    >
      {limitFull ? "已满" : limitText}
    </span>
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
        <GraceNotice entryLock={!!data.entryLock} grant={data.grant} />
        {flowCard()}
        <Button
          className="h-10 w-full"
          color="primary"
          startContent={<Link2 size={16} />}
          onPress={() => setSubOpen(true)}
        >
          生成订阅
        </Button>
        {/* r4: tabs like the admin's 转发 / 授权 / 入口机. */}
        <div className="flex min-w-0 gap-2 overflow-x-auto">
          <LkTab active={tab === "rules"} onPress={() => setTab("rules")}>
            转发 {rules.length}
          </LkTab>
          <LkTab active={tab === "entry"} onPress={() => setTab("entry")}>
            <span className="inline-flex items-center gap-1">
              入口
              {userEntryAttention(g) && <AttentionIcon level="error" />}
            </span>
          </LkTab>
        </div>
        {tab === "rules" && (
          <div className="space-y-3" data-leikwan-user-tab="rules">
            <div className="flex items-center gap-2">
              {addButton("h-11 min-w-0 flex-1", "md")}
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
          </div>
        )}
        {tab === "entry" && (
          <div className="space-y-3" data-leikwan-user-tab="entry">
            {entryCard}
          </div>
        )}
        {dialogs}
      </div>
    );

  return (
    <div className="space-y-5" data-leikwan-user="">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <h1 className="text-2xl font-bold">利群汇聚</h1>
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
      {/* r4: the admin's grid — left 专线 · 转发, right 流量 + 入口. */}
      <div className="grid grid-cols-1 items-start gap-5 xl:grid-cols-[minmax(0,1fr)_288px]">
        <LkCard
          className={`min-w-0 overflow-hidden ${RULE_TREE_CONTAINER}`}
          data-leikwan-tree=""
        >
          <div className="border-b border-divider px-4 py-3.5">
            <LkCardTitle
              chip={
                <Pill tone="purple">
                  {groups.length} 条专线 · {rules.length} 条转发
                </Pill>
              }
              right={
                <div className="flex flex-wrap items-center gap-2">
                  {limitLine}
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
        <div className="flex min-w-0 flex-col gap-4" data-leikwan-user-side="">
          {flowCard("rounded-2xl")}
          {entryCard}
        </div>
      </div>
      {dialogs}
    </div>
  );
}
