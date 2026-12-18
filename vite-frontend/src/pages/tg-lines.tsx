// Plan 419 round 3: 「线路状态」 (/tg/lines), the Telegram Mini App's second
// page — does my line work right now, how busy are my servers. Top → bottom:
// each of the user's lines as a chain 入口 → 中转 → 落地 (+ 「诊断」 = the
// existing per-forward diagnose, on demand only), then the entry / landing
// servers (负载 · 内存 · 速率). Data: POST /api/v1/tg/lines (the panel's own
// state; nothing is probed) — asked again every refreshMs ONLY while this
// page is visible (stops when hidden, in the background or closed).
// Round 4: each line folds like 我的节点 (utils/lk-accordion: one open, the
// tapped row never moves, another open line closes once it has scrolled off,
// page-bottom filler; tinted header + chevron + 「收起」), the first line
// open; a 诊断 (running or answered) stays across fold / reopen until × or
// reload (the page keeps it, not the row).
// Round 4b: lines sorted 不通 → 注意 → 正常 → 已暂停 when the page loads (or
// the account changes) and the first one opens; later answers (5 s refresh,
// 诊断) never move a row (tg-order.ts). New section 「我的节点」 between the
// lines and the servers (tg-my-nodes.tsx), same sort-once rule.
// Round 4c: all lines in ONE 「线路」 card (title + ⓘ, divided rows) like
// 我的节点 / 服务器; the 线路 ⓘ moved from the page header into it.
// Plan 428: the 线路 / 我的节点 / 服务器 section titles sit centred (title +
// ⓘ together) and one step bigger (TitlePill size "lg").
// Plan 427 (方案 B): each section card is the muted outer surface
// (data-tg-section) and every line / node / server is its own inner card
// with a small gap (the 主页 「服务器流量」 layering) instead of divided rows.

import type { TgLine, TgLines } from "@/api/tgpanel";
import type { CSSProperties } from "react";

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import toast from "react-hot-toast";
import { Route, Satellite, Server, Stethoscope } from "lucide-react";

import { diagnoseTgLine, getTgLines } from "@/api/tgpanel";
import { HelpTip } from "@/components/help-tip";
import {
  TreeGroupChevron,
  TreeGroupFooter,
  TreeGroupHeader,
} from "@/components/tree-group";
import {
  ChainVertical,
  LinePill,
  NoteBox,
  ServerRow,
} from "@/components/tg/tg-lines-ui";
import { MyNodesCard } from "@/components/tg/tg-my-nodes";
import { byOrder, nextOrder, type TgOrder } from "@/components/tg/tg-order";
import { TgTabBar } from "@/components/tg/tg-tabbar";
import {
  CARD_CLASS,
  INNER_CARD_CLASS,
  Tag,
  TitlePill,
} from "@/components/tg/tg-ui";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import {
  lkFillerRef,
  trimLkFiller,
  useLkAccordion,
  type LkAccItem,
} from "@/utils/lk-accordion";
import { getSessionName } from "@/utils/session";
import { tgApp } from "@/utils/tg-webapp";

const DIAG_GAP_MS = 10_000; // the panel allows one 诊断 per line per 10 s

/** Call `run` now and every `ms` while the page is visible; stop at once
 *  when it is hidden (tab / app in the background, Telegram minimised) and
 *  on unmount. One request at a time; a hidden page aborts its request. */
function useVisibleRefresh(
  run: (signal: AbortSignal) => Promise<void>,
  ms: number,
) {
  useEffect(() => {
    let timer: number | undefined;
    let ctrl: AbortController | null = null;
    let busy = false;
    const tick = async () => {
      if (busy || document.visibilityState !== "visible") return;
      busy = true;
      ctrl = new AbortController();
      try {
        await run(ctrl.signal);
      } finally {
        busy = false;
        ctrl = null;
      }
    };
    const stop = () => {
      if (timer !== undefined) window.clearInterval(timer);
      timer = undefined;
      ctrl?.abort();
    };
    const start = () => {
      stop();
      void tick();
      timer = window.setInterval(() => void tick(), ms);
    };
    const onVisibility = () =>
      document.visibilityState === "visible" ? start() : stop();
    const app = tgApp();

    document.addEventListener("visibilitychange", onVisibility);
    // Telegram (Bot API 8.0): the Mini App minimised / back in front.
    app?.onEvent("deactivated", stop);
    app?.onEvent("activated", start);
    if (document.visibilityState === "visible") start();

    return () => {
      stop();
      document.removeEventListener("visibilitychange", onVisibility);
      app?.offEvent("deactivated", stop);
      app?.offEvent("activated", start);
    };
  }, [run, ms]);
}

interface DiagState {
  busy?: boolean;
  /** the 诊断 answer shown instead of the live line */
  line?: TgLine;
  /** next allowed run (ms) */
  next?: number;
}

/** One line as a foldable inner card inside the 「线路」 section (plan 427
 *  方案 B; round 4c had divided rows): header = chevron + name + status pill
 *  (open: the tinted sticky header); body = the chain, the 诊断 sentence and
 *  button; 「收起」 footer while open. */
function LineRow({
  line,
  acc,
  diag,
  now,
  onDiagnose,
  onClear,
}: {
  line: TgLine;
  acc: LkAccItem;
  diag?: DiagState;
  now: number;
  onDiagnose: () => void;
  onClear: () => void;
}) {
  const shown = diag?.line ?? line;
  const wait = diag?.next ? Math.ceil((diag.next - now) / 1000) : 0;
  const collapsed = !acc.open;
  const toggle = () => acc.onTap();
  const note = !diag?.busy && shown.note ? shown.note : "";

  return (
    <div
      className={`flvx-rule-group flvx-tg-line ${INNER_CARD_CLASS} px-2 py-1`}
      data-lk-acc={acc["data-lk-acc"]}
      data-lk-acc-key={acc["data-lk-acc-key"]}
      data-lk-acc-rest=""
      data-tg-line={line.id}
      data-tg-line-open={collapsed ? undefined : ""}
      // the chevron's centre (header -mx-1.5 px-1.5 → 0 + 28 / 2): the tree
      // line and the chain's dot column hang from it
      style={{ "--flvx-tree-x": "14px" } as CSSProperties}
    >
      <TreeGroupHeader
        guardTaps
        className={
          collapsed
            ? "-mx-1.5 flex items-center rounded-lg px-1.5 py-1.5 hover:bg-default-100/70"
            : "flvx-rule-group-head-open sticky z-20 -mx-1.5 flex items-center rounded-lg px-1.5 py-1.5"
        }
        collapsed={collapsed}
        onToggle={toggle}
      >
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <TreeGroupChevron collapsed={collapsed} />
          <span className="min-w-0 flex-1 truncate text-sm font-semibold">
            {line.name}
          </span>
          <LinePill busy={!!diag?.busy} line={shown} />
        </div>
      </TreeGroupHeader>
      {collapsed ? null : (
        <div
          className="relative pb-3 pl-[calc(var(--flvx-tree-x)_-_6px)] pt-2.5"
          data-group-body=""
        >
          {/* the open header's tree line runs on into the first hop's dot */}
          <span
            aria-hidden
            className="pointer-events-none absolute left-[calc(var(--flvx-tree-x)_-_1px)] top-0 h-3.5 w-0.5 bg-[var(--flvx-tree-line)]"
          />
          <ChainVertical className="mt-0" line={shown} running={!!diag?.busy} />
          {note || line.diag ? (
            <div className="mt-3 flex items-center gap-2">
              {note ? (
                <NoteBox
                  className="mt-0 min-w-0 flex-1"
                  status={shown.status}
                  text={note}
                  onClear={diag?.line ? onClear : undefined}
                />
              ) : (
                <span className="flex-1" />
              )}
              {line.diag ? (
                <Button
                  className="h-9 shrink-0 gap-1 px-3 font-semibold"
                  color="secondary"
                  data-tg-diagnose={line.id}
                  isDisabled={diag?.busy || wait > 0}
                  size="sm"
                  startContent={
                    diag?.busy ? (
                      <Spinner size="sm" />
                    ) : (
                      <Stethoscope className="h-4 w-4" />
                    )
                  }
                  variant="flat"
                  onPress={onDiagnose}
                >
                  {diag?.busy ? "诊断中" : wait > 0 ? `${wait} 秒` : "诊断"}
                </Button>
              ) : null}
            </div>
          ) : null}
        </div>
      )}
      {collapsed ? null : (
        <div className="-mx-1.5 mb-1 overflow-hidden rounded-lg">
          <TreeGroupFooter name={line.name} onToggle={toggle} />
        </div>
      )}
    </div>
  );
}

export default function TgLinesPage() {
  const [data, setData] = useState<TgLines | null>(null);
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);
  const [diag, setDiag] = useState<Record<number, DiagState>>({});
  const [now, setNow] = useState(() => Date.now());
  const mounted = useRef(true);
  // Round 4b: the row order, fixed on the first answer (per account).
  const [order, setOrder] = useState<TgOrder | null>(null);
  const lines = useMemo(
    () => (data && order ? byOrder(data.lines, order.lines) : []),
    [data, order],
  );
  const nodes = useMemo(
    () => (data && order ? byOrder(data.nodes ?? [], order.nodes) : []),
    [data, order],
  );
  // Round 4: one open line at a time (the 我的节点 / 利群汇聚 list).
  const lineIds = useMemo(() => lines.map((l) => l.id), [lines]);
  const acc = useLkAccordion<number>(data ? lineIds : undefined);
  const showLine = acc.show;
  const openedFor = useRef<string | null>(null);

  // The first line in that order starts open (a broken one opens by itself);
  // once per account — later refreshes keep the user's pick.
  useLayoutEffect(() => {
    if (!order || openedFor.current === order.who || !lines.length) return;
    openedFor.current = order.who;
    showLine(lines[0].id);
  }, [order, lines, showLine]);
  // Plan 355 filler (page end): shrink it after every render.
  useLayoutEffect(() => trimLkFiller());

  useEffect(() => {
    mounted.current = true;

    return () => {
      mounted.current = false;
    };
  }, []);

  const load = useCallback(async (signal: AbortSignal) => {
    const res = await getTgLines(signal);

    if (!mounted.current || signal.aborted) return;
    if (res.code === 0 && res.data) {
      const answer = res.data;

      setData(answer);
      setOrder((prev) => nextOrder(prev, answer, getSessionName() || ""));
      setError("");
      setStale(false);
    } else {
      setStale(true);
      setError(res.msg || "读取失败");
    }
  }, []);

  useVisibleRefresh(load, data?.refreshMs || 5000);

  // The 诊断 cool-down counter (only while one is cooling down).
  const cooling = Object.values(diag).some((d) => d.next && d.next > now);

  useEffect(() => {
    if (!cooling) return;
    const t = window.setInterval(() => setNow(Date.now()), 1000);

    return () => window.clearInterval(t);
  }, [cooling]);

  const runDiagnose = async (id: number) => {
    setDiag((d) => ({ ...d, [id]: { ...d[id], busy: true } }));
    const res = await diagnoseTgLine(id);

    if (!mounted.current) return;
    const next = Date.now() + DIAG_GAP_MS;

    setNow(Date.now());
    if (res.code === 0 && res.data) {
      setDiag((d) => ({ ...d, [id]: { line: res.data, next } }));
    } else {
      toast.error(res.msg || "诊断失败，请稍后再试");
      setDiag((d) => ({ ...d, [id]: { line: d[id]?.line, next } }));
    }
  };

  if (!data) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background px-6 text-foreground">
        {error ? (
          <div className="text-center">
            <p className="text-sm text-danger">{error}</p>
            <Button
              className="mt-4"
              color="primary"
              size="sm"
              variant="flat"
              onPress={() => void load(new AbortController().signal)}
            >
              重试
            </Button>
          </div>
        ) : (
          <Spinner size="lg" />
        )}
        <TgTabBar />
      </div>
    );
  }

  return (
    <div
      data-tg-lines-page
      className="min-h-screen bg-background text-foreground"
    >
      <div className="mx-auto max-w-md space-y-3 px-3 pb-28 pt-3">
        <div className="flex items-center gap-2 px-0.5">
          <TitlePill icon={<Satellite />} tone="sky">
            线路状态
          </TitlePill>
          <span className="min-w-0 truncate text-sm font-medium text-default-600">
            {getSessionName() || ""}
          </span>
          <span className="ml-auto flex shrink-0 items-center gap-1">
            {stale ? (
              <Tag tone="amber">更新失败</Tag>
            ) : (
              <Tag
                icon={
                  <span className="block h-1.5 w-1.5 animate-pulse rounded-full bg-current" />
                }
                tone="green"
              >
                实时
              </Tag>
            )}
          </span>
        </div>

        <Card data-tg-lines-card className={CARD_CLASS} data-tg-section="lines">
          <CardBody className="p-3">
            <div
              className="flex items-center justify-center gap-1"
              data-tg-section-title=""
            >
              <TitlePill icon={<Route />} size="lg" tone="blue">
                线路
              </TitlePill>
              <HelpTip label="线路">
                🟢 正常 · 🟡 慢或丢包 · 🔴 不通 · ⚪
                未知。延迟是面板最近一次测到的数值；点「诊断」会现场测一次（每条线路
                10 秒一次）。页面打开时每{" "}
                {Math.round((data.refreshMs || 5000) / 1000)} 秒刷新，切走就停。
              </HelpTip>
            </div>
            {lines.length === 0 ? (
              <div
                data-tg-lines-empty
                className="flex flex-col items-center px-4 py-6 text-center"
              >
                <Satellite aria-hidden className="h-8 w-8 text-sky-500" />
                <p className="mt-3 text-base font-semibold">还没有线路</p>
                <p className="mt-1 text-sm text-default-500">
                  有了转发规则后，这里会显示每条线路通不通。
                </p>
              </div>
            ) : (
              <div className="mt-2.5 space-y-2">
                {lines.map((l) => (
                  <LineRow
                    key={l.id}
                    acc={acc.item(l.id)}
                    diag={diag[l.id]}
                    line={l}
                    now={now}
                    onClear={() =>
                      setDiag((d) => ({
                        ...d,
                        [l.id]: { next: d[l.id]?.next },
                      }))
                    }
                    onDiagnose={() => void runDiagnose(l.id)}
                  />
                ))}
              </div>
            )}
          </CardBody>
        </Card>

        {nodes.length > 0 ? <MyNodesCard data={data} nodes={nodes} /> : null}

        {data.servers.length > 0 ? (
          <Card
            data-tg-servers
            className={CARD_CLASS}
            data-tg-section="servers"
          >
            <CardBody className="p-3">
              <div
                className="flex items-center justify-center gap-1"
                data-tg-section-title=""
              >
                <TitlePill icon={<Server />} size="lg" tone="teal">
                  服务器
                </TitlePill>
                <HelpTip label="服务器">
                  你的线路和节点用到的入口和落地服务器。负载 = CPU 占用，内存 =
                  内存占用，速率 = 整台服务器当前的网速（↑ 发出 ↓ 收到）。
                </HelpTip>
              </div>
              <div className="mt-2.5 space-y-2">
                {data.servers.map((s) => (
                  <ServerRow key={s.key} s={s} />
                ))}
              </div>
            </CardBody>
          </Card>
        ) : null}
      </div>
      <div ref={lkFillerRef} aria-hidden="true" data-lk-filler="" />
      <TgTabBar />
    </div>
  );
}
