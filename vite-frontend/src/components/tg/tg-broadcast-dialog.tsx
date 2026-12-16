// Plan 417 「发送通知」: the panel bot messages bound users (all bound / users
// on chosen 落地服务器 / picked by hand), text + optional image, one message
// per Telegram user, sent one by one in the background with a per-recipient
// result list; the last 20 sends stay listed.
//
// Round 2: who gets it follows ONE server rule (tgbot.CheckSend), checked in
// the preview and again right before every single send — 已关闭通知 / 已过期
// (unless 「也发给已过期的用户」) / 已停用 / 已删除 / 未绑定 / 已屏蔽机器人 are
// skipped, each with its reason; totals 将发送 n · 跳过 m.

import type {
  TgBroadcastLog,
  TgDirectory,
  TgRecipientMode,
  TgRecipients,
} from "@/api/tgpanel";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import toast from "react-hot-toast";

import {
  getTgBroadcasts,
  getTgDirectory,
  getTgRecipients,
  sendTgBroadcast,
} from "@/api/tgpanel";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Input, Textarea } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { tgTime, tgWho } from "@/components/tg/tg-bind-panel";

const MAX_TEXT = 3500;
const MAX_IMAGE = 5 * 1024 * 1024;

const PILL =
  "inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] font-semibold leading-4";

const MODES: { key: TgRecipientMode; label: string }[] = [
  { key: "all", label: "所有已绑定" },
  { key: "servers", label: "按落地服务器" },
  { key: "manual", label: "手动选择" },
];

const MODE_LABEL: Record<string, string> = {
  all: "所有已绑定",
  servers: "按落地服务器",
  manual: "手动选择",
};

type View = "compose" | "result" | "history";

function StatePill({ state, error }: { state: string; error?: string }) {
  if (state === "skipped") {
    return (
      <span
        className={`${PILL} bg-amber-500/15 text-amber-700 dark:bg-amber-400/20 dark:text-amber-300`}
        data-tg-skip={error}
      >
        跳过：{error || "不符合条件"}
      </span>
    );
  }
  if (state === "send") {
    return (
      <span
        className={`${PILL} bg-sky-500/15 text-sky-700 dark:bg-sky-400/20 dark:text-sky-300`}
      >
        将发送
      </span>
    );
  }
  if (state === "sent") {
    return (
      <span
        className={`${PILL} bg-green-500/15 text-green-700 dark:bg-green-400/20 dark:text-green-300`}
      >
        已发送
      </span>
    );
  }
  if (state === "failed") {
    return (
      <span
        className={`${PILL} bg-red-500/15 text-red-700 dark:bg-red-400/20 dark:text-red-300`}
        title={error}
      >
        发送失败{error ? `（${error}）` : ""}
      </span>
    );
  }

  return (
    <span
      className={`${PILL} bg-slate-500/10 text-slate-600 dark:bg-slate-400/15 dark:text-slate-300`}
    >
      等待中
    </span>
  );
}

function ResultList({ log }: { log: TgBroadcastLog }) {
  const skipped = log.skipped ?? 0;
  const done = log.sent + log.failed + skipped;
  const pct = log.total ? Math.round((done / log.total) * 100) : 0;

  return (
    <div className="space-y-3" data-tg-broadcast-result={log.status}>
      <div className="rounded-xl border border-divider p-3">
        <div className="flex items-center justify-between gap-2 text-sm">
          <span className="font-semibold">
            {log.status === "sending"
              ? "正在发送…"
              : log.status === "done"
                ? "发送完成"
                : "已中断"}
          </span>
          <span className="text-default-500">
            已发送 {log.sent} / {log.total}
            {skipped ? ` · 跳过 ${skipped}` : ""}
            {log.failed ? ` · 失败 ${log.failed}` : ""}
          </span>
        </div>
        <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-default-100">
          <div
            className="h-full rounded-full bg-primary transition-all"
            style={{ width: `${pct}%` }}
          />
        </div>
        <div className="mt-2 line-clamp-2 whitespace-pre-wrap text-xs text-default-500">
          {log.hasImage ? "🖼 " : ""}
          {log.text}
        </div>
        {log.includeExpired ? (
          <div className="mt-1 text-[11px] text-default-400">
            已勾选「也发给已过期的用户」
          </div>
        ) : null}
      </div>
      <div className="max-h-72 overflow-auto rounded-xl border border-divider">
        {log.results.map((r, i) => (
          <div
            key={r.tgUserId || `u${i}`}
            className="flex items-center gap-2 border-b border-divider px-3 py-2 last:border-b-0"
            data-tg-result={r.state}
          >
            <div className="w-0 min-w-0 flex-1">
              <div className="truncate text-sm">{r.users.join("、")}</div>
              <div className="truncate text-[11px] text-default-400">
                {r.tgUserId ? tgWho(r.tgUsername, r.tgName) : "没有 Telegram"}
              </div>
            </div>
            <StatePill error={r.error} state={r.state} />
          </div>
        ))}
      </div>
    </div>
  );
}

export function TgBroadcastDialog({
  isOpen,
  onClose,
}: {
  isOpen: boolean;
  onClose: () => void;
}) {
  const [view, setView] = useState<View>("compose");
  const [dir, setDir] = useState<TgDirectory | null>(null);
  const [mode, setMode] = useState<TgRecipientMode>("all");
  const [servers, setServers] = useState<Set<number>>(new Set());
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [query, setQuery] = useState("");
  const [rc, setRc] = useState<TgRecipients | null>(null);
  const [rcLoading, setRcLoading] = useState(false);
  // 「也发给已过期的用户」 (renewal-type notices); 停用 / deleted never.
  const [includeExpired, setIncludeExpired] = useState(false);
  const [text, setText] = useState("");
  const [image, setImage] = useState<File | null>(null);
  const [imageURL, setImageURL] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [sending, setSending] = useState(false);
  const [logs, setLogs] = useState<TgBroadcastLog[]>([]);
  const [current, setCurrent] = useState<number | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const loadLogs = useCallback(async () => {
    const res = await getTgBroadcasts();

    if (res.code === 0 && res.data) setLogs(res.data.logs);
  }, []);

  useEffect(() => {
    if (!isOpen) return;
    setView("compose");
    setConfirm(false);
    void getTgDirectory().then((res) => {
      if (res.code === 0 && res.data) setDir(res.data);
      else toast.error(res.msg || "读取用户失败");
    });
    void loadLogs();
  }, [isOpen, loadLogs]);

  // Recipients preview (debounced).
  useEffect(() => {
    if (!isOpen) return;
    const t = window.setTimeout(() => {
      if (mode === "servers" && servers.size === 0) {
        setRc({ targets: [], unbound: [], send: 0, skip: 0 });

        return;
      }
      if (mode === "manual" && picked.size === 0) {
        setRc({ targets: [], unbound: [], send: 0, skip: 0 });

        return;
      }
      setRcLoading(true);
      void getTgRecipients({
        mode,
        serverIds: [...servers],
        userIds: [...picked],
        includeExpired,
      }).then((res) => {
        setRcLoading(false);
        if (res.code === 0 && res.data) setRc(res.data);
      });
    }, 250);

    return () => window.clearTimeout(t);
  }, [isOpen, mode, servers, picked, includeExpired]);

  // Result view: follow the running send.
  const currentLog = logs.find((l) => l.id === current) ?? null;

  useEffect(() => {
    if (
      !isOpen ||
      view !== "result" ||
      !currentLog ||
      currentLog.status !== "sending"
    )
      return;
    const t = window.setInterval(() => void loadLogs(), 1500);

    return () => window.clearInterval(t);
  }, [isOpen, view, currentLog, loadLogs]);

  useEffect(() => {
    if (!image) {
      setImageURL("");

      return;
    }
    const u = URL.createObjectURL(image);

    setImageURL(u);

    return () => URL.revokeObjectURL(u);
  }, [image]);

  const users = dir?.users ?? [];
  const bound = users.filter((u) => u.bound);
  const unboundAll = users.filter((u) => !u.bound);
  const q = query.trim().toLowerCase();
  const shownBound = useMemo(
    () =>
      q
        ? bound.filter(
            (u) =>
              u.name.toLowerCase().includes(q) ||
              (u.tgUsername || "").toLowerCase().includes(q),
          )
        : bound,
    [bound, q],
  );
  const targets = rc?.targets ?? [];
  const sendCount = rc?.send ?? 0;
  const skipCount = rc?.skip ?? 0;
  const accountCount = targets.reduce((n, t) => n + t.users.length, 0);
  const unboundList = mode === "manual" ? unboundAll : (rc?.unbound ?? []);
  const textLen = [...text].length;
  const canSend =
    !!dir?.enabled &&
    sendCount > 0 &&
    text.trim().length > 0 &&
    textLen <= MAX_TEXT &&
    !sending;

  const pickImage = (f?: File) => {
    if (!f) return;
    if (f.size > MAX_IMAGE) {
      toast.error("图片不能超过 5 MB");

      return;
    }
    if (f.type !== "image/jpeg" && f.type !== "image/png") {
      toast.error("图片只支持 jpg / png");

      return;
    }
    setImage(f);
  };

  const send = async () => {
    const form = new FormData();

    form.append("text", text.trim());
    form.append("mode", mode);
    form.append("serverIds", [...servers].join(","));
    form.append("userIds", [...picked].join(","));
    form.append("includeExpired", includeExpired ? "1" : "0");
    if (image) form.append("image", image);
    setSending(true);
    const res = await sendTgBroadcast(form);

    setSending(false);
    setConfirm(false);
    if (res.code !== 0 || !res.data) {
      toast.error(res.msg || "发送失败");

      return;
    }
    setCurrent(res.data.id);
    setView("result");
    setText("");
    setImage(null);
    await loadLogs();
  };

  const toggle = (set: Set<number>, id: number) => {
    const next = new Set(set);

    if (next.has(id)) next.delete(id);
    else next.add(id);

    return next;
  };

  return (
    <Modal
      backdrop="blur"
      classNames={{
        base: "!w-[calc(100%-24px)] !mx-auto sm:!w-full rounded-2xl",
      }}
      isOpen={isOpen}
      placement="center"
      scrollBehavior="inside"
      size="2xl"
      onClose={onClose}
    >
      <ModalContent>
        <ModalHeader className="flex items-center justify-between gap-3 pr-10">
          <span>
            {view === "history"
              ? "最近发送"
              : view === "result"
                ? "发送结果"
                : "发送通知"}
          </span>
          {view === "compose" ? (
            <Button
              size="sm"
              variant="light"
              onPress={() => setView("history")}
            >
              最近发送{logs.length ? `（${logs.length}）` : ""}
            </Button>
          ) : (
            <Button
              size="sm"
              variant="light"
              onPress={() => setView("compose")}
            >
              写新通知
            </Button>
          )}
        </ModalHeader>
        <ModalBody className="space-y-4 pb-2" data-tg-broadcast={view}>
          {!dir ? (
            <div className="flex justify-center py-8">
              <Spinner />
            </div>
          ) : view === "result" ? (
            currentLog ? (
              <ResultList log={currentLog} />
            ) : (
              <div className="py-6 text-center text-sm text-default-500">
                找不到这条记录
              </div>
            )
          ) : view === "history" ? (
            logs.length === 0 ? (
              <div className="py-6 text-center text-sm text-default-500">
                还没有发过通知
              </div>
            ) : (
              <div className="overflow-hidden rounded-xl border border-divider">
                {logs.map((l) => (
                  <button
                    key={l.id}
                    className="flex w-full items-center gap-2 border-b border-divider px-3 py-2.5 text-left last:border-b-0 hover:bg-default-50"
                    type="button"
                    onClick={() => {
                      setCurrent(l.id);
                      setView("result");
                    }}
                  >
                    <div className="w-0 min-w-0 flex-1">
                      <div className="truncate text-sm">
                        {l.hasImage ? "🖼 " : ""}
                        {l.text}
                      </div>
                      <div className="text-[11px] text-default-400">
                        {tgTime(l.createdTime)} · {l.createdBy || "管理员"} ·{" "}
                        {MODE_LABEL[l.mode] || l.mode}
                      </div>
                    </div>
                    <span className="shrink-0 text-xs text-default-500">
                      {l.sent}/{l.total}
                      {l.skipped ? (
                        <span className="ml-1 text-amber-600 dark:text-amber-300">
                          跳过 {l.skipped}
                        </span>
                      ) : null}
                      {l.failed ? (
                        <span className="ml-1 text-red-600 dark:text-red-300">
                          失败 {l.failed}
                        </span>
                      ) : null}
                    </span>
                  </button>
                ))}
              </div>
            )
          ) : (
            <>
              {!dir.enabled ? (
                <div className="rounded-lg bg-amber-500/10 px-3 py-2 text-sm text-amber-700 dark:text-amber-300">
                  TG 面板没有开启，先在 设置 → Telegram 通知 打开。
                </div>
              ) : null}
              <section className="space-y-2">
                <div className="text-sm font-semibold">收件人</div>
                <div className="flex flex-wrap gap-1.5" role="radiogroup">
                  {MODES.map((m) => (
                    <button
                      key={m.key}
                      aria-checked={mode === m.key}
                      className={`rounded-full px-3 py-1 text-xs font-semibold transition-colors ${
                        mode === m.key
                          ? "bg-primary text-primary-foreground"
                          : "bg-default-100 text-default-600 hover:bg-default-200"
                      }`}
                      role="radio"
                      type="button"
                      onClick={() => setMode(m.key)}
                    >
                      {m.label}
                    </button>
                  ))}
                </div>
                {mode === "servers" ? (
                  <div data-tg-servers className="flex flex-wrap gap-1.5">
                    {dir.servers.length === 0 ? (
                      <span className="text-xs text-default-400">
                        还没有落地服务器
                      </span>
                    ) : (
                      dir.servers.map((s) => (
                        <button
                          key={s.id}
                          className={`rounded-full border px-2.5 py-1 text-xs transition-colors ${
                            servers.has(s.id)
                              ? "border-primary bg-primary/10 text-primary"
                              : "border-default-200 text-default-600 hover:bg-default-100"
                          }`}
                          type="button"
                          onClick={() => setServers((cur) => toggle(cur, s.id))}
                        >
                          {servers.has(s.id) ? "✓ " : ""}
                          {s.name}
                        </button>
                      ))
                    )}
                  </div>
                ) : null}
                {mode === "manual" ? (
                  <div className="space-y-2">
                    <Input
                      placeholder="搜索用户名或 @TG"
                      size="sm"
                      value={query}
                      onChange={(e) => setQuery(e.target.value)}
                    />
                    <div className="max-h-48 overflow-auto rounded-xl border border-divider">
                      {shownBound.length === 0 ? (
                        <div className="px-3 py-4 text-center text-xs text-default-400">
                          {bound.length === 0
                            ? "还没有用户绑定 Telegram"
                            : "没有找到"}
                        </div>
                      ) : (
                        shownBound.map((u) => (
                          <label
                            key={u.id}
                            className="flex cursor-pointer items-center gap-2 border-b border-divider px-3 py-1.5 last:border-b-0"
                          >
                            <Checkbox
                              isSelected={picked.has(u.id)}
                              size="sm"
                              onValueChange={() =>
                                setPicked((cur) => toggle(cur, u.id))
                              }
                            />
                            <span className="w-0 min-w-0 flex-1 truncate text-sm">
                              {u.name}
                              {u.notify === false ? (
                                <span className="ml-1.5 text-[11px] text-amber-600 dark:text-amber-300">
                                  已关闭通知
                                </span>
                              ) : null}
                            </span>
                            <span className="truncate text-[11px] text-default-400">
                              {tgWho(u.tgUsername, u.tgName)}
                            </span>
                          </label>
                        ))
                      )}
                    </div>
                  </div>
                ) : null}
                <div className="flex items-start gap-2 text-sm">
                  <Checkbox
                    data-tg-include-expired
                    aria-label="也发给已过期的用户"
                    id="tg-include-expired"
                    isSelected={includeExpired}
                    size="sm"
                    onValueChange={setIncludeExpired}
                  />
                  <label
                    className="cursor-pointer"
                    htmlFor="tg-include-expired"
                  >
                    也发给已过期的用户
                    <span className="block text-[11px] text-default-400">
                      续费提醒这类通知用；停用、已删除的账号永远不发
                    </span>
                  </label>
                </div>
                <div
                  className="text-xs text-default-600"
                  data-tg-recipients={sendCount}
                  data-tg-skips={skipCount}
                >
                  {rcLoading ? (
                    "计算收件人…"
                  ) : (
                    <>
                      将发送 <b>{sendCount}</b> 人 · 跳过 <b>{skipCount}</b> 人
                      {accountCount > targets.length
                        ? `（${accountCount} 个账号，同一个人只收一条）`
                        : ""}
                      <span className="block text-[11px] text-default-400">
                        发送时每一条前面都会再检查一次（这期间被删除、停用、关闭通知的会跳过）
                      </span>
                    </>
                  )}
                </div>
                {!rcLoading &&
                targets.length + (rc?.unbound.length ?? 0) > 0 ? (
                  <div
                    data-tg-recipient-list
                    className="max-h-56 overflow-auto rounded-xl border border-divider"
                  >
                    {targets.map((tg) => (
                      <div
                        key={tg.tgUserId}
                        className="flex items-center gap-2 border-b border-divider px-3 py-1.5 last:border-b-0"
                      >
                        <div className="w-0 min-w-0 flex-1">
                          <div className="truncate text-sm">
                            {tg.users.map((u) => u.name).join("、")}
                          </div>
                          <div className="truncate text-[11px] text-default-400">
                            {tgWho(tg.tgUsername, tg.tgName)}
                          </div>
                        </div>
                        <StatePill
                          error={tg.skip}
                          state={tg.skip ? "skipped" : "send"}
                        />
                      </div>
                    ))}
                    {(rc?.unbound ?? []).map((u) => (
                      <div
                        key={`u${u.id}`}
                        className="flex items-center gap-2 border-b border-divider px-3 py-1.5 last:border-b-0"
                      >
                        <div className="w-0 min-w-0 flex-1">
                          <div className="truncate text-sm">{u.name}</div>
                          <div className="truncate text-[11px] text-default-400">
                            没有 Telegram
                          </div>
                        </div>
                        <StatePill error="未绑定" state="skipped" />
                      </div>
                    ))}
                  </div>
                ) : null}
                {mode === "manual" && unboundList.length > 0 ? (
                  <div
                    className="rounded-lg bg-default-100 px-3 py-2 text-xs text-default-600"
                    data-tg-unbound={unboundList.length}
                  >
                    <span className="font-semibold">
                      未绑定 Telegram（收不到，需要你单独联系）：
                    </span>
                    {unboundList.map((u) => u.name).join("、")}
                  </div>
                ) : null}
              </section>
              <section className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-sm font-semibold">内容</span>
                  <span
                    className={`text-[11px] ${textLen > MAX_TEXT ? "text-danger" : "text-default-400"}`}
                  >
                    {textLen} / {MAX_TEXT}
                  </span>
                </div>
                <Textarea
                  maxRows={10}
                  minRows={4}
                  placeholder="纯文字，例如：12/17 凌晨 2 点到 4 点维护，期间转发会断开几分钟。"
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                />
                <input
                  ref={fileRef}
                  accept="image/jpeg,image/png"
                  className="hidden"
                  type="file"
                  onChange={(e) => {
                    pickImage(e.target.files?.[0]);
                    e.target.value = "";
                  }}
                />
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    size="sm"
                    variant="flat"
                    onPress={() => fileRef.current?.click()}
                  >
                    {image ? "换一张图片" : "添加图片"}
                  </Button>
                  {image ? (
                    <>
                      <span className="max-w-[12rem] truncate text-xs text-default-500">
                        {image.name}
                      </span>
                      <Button
                        color="danger"
                        size="sm"
                        variant="light"
                        onPress={() => setImage(null)}
                      >
                        移除
                      </Button>
                    </>
                  ) : (
                    <span className="text-[11px] text-default-400">
                      可选，jpg / png，最大 5 MB
                    </span>
                  )}
                </div>
              </section>
              {text.trim() || image ? (
                <section className="space-y-1.5">
                  <div className="text-sm font-semibold">预览</div>
                  <div
                    data-tg-preview
                    className="rounded-2xl bg-[#c9d9e7] p-3 dark:bg-[#0e1621]"
                  >
                    <div className="max-w-[300px] overflow-hidden rounded-2xl rounded-bl-md bg-white text-[13px] text-black shadow-sm dark:bg-[#182533] dark:text-white">
                      {imageURL ? (
                        <img
                          alt=""
                          className="max-h-56 w-full object-cover"
                          src={imageURL}
                        />
                      ) : null}
                      {text.trim() ? (
                        <div className="whitespace-pre-wrap px-3 py-2 leading-5">
                          {text.trim()}
                        </div>
                      ) : null}
                    </div>
                    <div className="mt-1 max-w-[300px] rounded-xl bg-white/60 py-1.5 text-center text-[13px] font-medium text-[#3a76b0] dark:bg-[#182533]/80 dark:text-[#6ab2f2]">
                      打开面板
                    </div>
                  </div>
                </section>
              ) : null}
            </>
          )}
        </ModalBody>
        <ModalFooter>
          {view === "compose" ? (
            confirm ? (
              <>
                <span className="mr-auto self-center text-xs text-default-600">
                  确定发给 {sendCount} 个 Telegram？
                  {skipCount ? `（跳过 ${skipCount} 人）` : ""}
                </span>
                <Button
                  size="sm"
                  variant="flat"
                  onPress={() => setConfirm(false)}
                >
                  再看看
                </Button>
                <Button
                  color="primary"
                  isLoading={sending}
                  size="sm"
                  onPress={() => void send()}
                >
                  确定发送
                </Button>
              </>
            ) : (
              <>
                <Button size="sm" variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="primary"
                  isDisabled={!canSend}
                  size="sm"
                  onPress={() => setConfirm(true)}
                >
                  发送
                </Button>
              </>
            )
          ) : (
            <Button size="sm" variant="flat" onPress={onClose}>
              关闭
            </Button>
          )}
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
