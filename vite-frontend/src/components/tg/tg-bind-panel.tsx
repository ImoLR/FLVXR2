// Plan 417 「TG 面板」: one user's Telegram binding — 已绑定 @name · 时间 +
// 接收通知 + 解除绑定, or 生成授权码: the 授权码 ABCD-2345 and the link
// t.me/<bot>?start=u_<code> (the same code; 7 days, one use) with copy
// buttons and a ready-to-paste text naming both ways. Used by the admin 用户
// page dialog (userId set: 接收通知 read-only) and the 个人中心 card (own
// account: 接收通知 switch).

import type { TgBindLink, TgLinkView } from "@/api/tgpanel";

import { useCallback, useEffect, useState } from "react";
import toast from "react-hot-toast";

import { getTgLink, newTgBindLink, setTgNotify, unbindTg } from "@/api/tgpanel";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Switch } from "@/shadcn-bridge/heroui/switch";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { copyToClipboard } from "@/pages/landing/link-card";
import { openExternal } from "@/utils/tg-webapp";

export const tgTime = (ms?: number) => {
  if (!ms) return "";
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Taipei",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(new Date(ms));
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "";

  return `${get("year")}-${get("month")}-${get("day")} ${get("hour")}:${get("minute")}`;
};

export const tgWho = (username?: string, name?: string) =>
  username ? `@${username}` : name || "Telegram 用户";

/** One line under the 接收通知 switch (status page, 个人中心). */
export const tgNotifyHint = (on: boolean) =>
  on
    ? "管理员群发的通知（维护、续费提醒等）会发到你的 Telegram"
    : "收不到管理员群发的通知；你发给机器人的消息、管理员的回复照常收发";

/** 接收通知: a switch for the owner, a read-only pill for the admin. */
export function TgNotifyRow({
  view,
  self,
  onChanged,
  className = "rounded-xl border border-divider px-3 py-2.5",
  hint = true,
}: {
  view: Pick<TgLinkView, "notify" | "blocked">;
  self: boolean;
  onChanged?: (v: TgLinkView) => void;
  className?: string;
  /** plan 435: false = no grey line under 接收通知 (the 我的状态 通知 tile
   *  puts it into its ⓘ); the blocked warning always shows */
  hint?: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const on = view.notify !== false;

  const change = async (next: boolean) => {
    setBusy(true);
    const res = await setTgNotify(next);

    setBusy(false);
    if (res.code !== 0 || !res.data) {
      toast.error(res.msg || "保存失败");

      return;
    }
    onChanged?.(res.data);
    toast.success(next ? "已开启接收通知" : "已关闭接收通知");
  };

  return (
    <div
      className={`flex items-start justify-between gap-3 ${className}`}
      data-tg-notify={on ? "on" : "off"}
    >
      <div className="min-w-0">
        <div className="text-sm font-medium">接收通知</div>
        {hint ? (
          <div className="mt-0.5 text-xs text-default-500">
            {self
              ? tgNotifyHint(on)
              : "用户自己在 TG 面板、个人中心或机器人 /notify 里开关"}
          </div>
        ) : null}
        {view.blocked ? (
          <div className="mt-1 text-xs text-warning-600 dark:text-warning-400">
            {self
              ? "你屏蔽了机器人，通知发不出去；在 Telegram 里给机器人发一条消息就恢复"
              : "已屏蔽机器人：通知会跳过，等他再给机器人发消息"}
          </div>
        ) : null}
      </div>
      {self ? (
        <Switch
          aria-label="接收通知"
          isDisabled={busy}
          isSelected={on}
          size="sm"
          onValueChange={(v) => void change(v)}
        />
      ) : (
        <span
          className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${
            on
              ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
              : "bg-default-200 text-default-600"
          }`}
        >
          {on ? "开" : "关"}
        </span>
      )}
    </div>
  );
}

export function TgBindPanel({
  userId,
  self = false,
  onChanged,
}: {
  userId?: number;
  self?: boolean;
  onChanged?: (v: TgLinkView) => void;
}) {
  const [view, setView] = useState<TgLinkView | null>(null);
  const [link, setLink] = useState<TgBindLink | null>(null);
  const [busy, setBusy] = useState("");
  const [confirmUnbind, setConfirmUnbind] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    const res = await getTgLink(userId);

    if (res.code === 0 && res.data) {
      setView(res.data);
      setError("");
      onChanged?.(res.data);
    } else {
      setError(res.msg || "读取失败");
    }
  }, [userId, onChanged]);

  useEffect(() => {
    void load();
  }, [load]);

  // While a fresh link waits: notice when the user pressed 「开始」.
  useEffect(() => {
    if (!link || view?.bound) return;
    const t = window.setInterval(() => void load(), 4000);

    return () => window.clearInterval(t);
  }, [link, view?.bound, load]);

  const generate = async () => {
    setBusy("gen");
    const res = await newTgBindLink(userId);

    setBusy("");
    if (res.code !== 0 || !res.data) {
      toast.error(res.msg || "生成失败");

      return;
    }
    setLink(res.data);
    void load();
  };

  const unbind = async () => {
    setBusy("unbind");
    const res = await unbindTg(userId);

    setBusy("");
    setConfirmUnbind(false);
    if (res.code !== 0 || !res.data) {
      toast.error(res.msg || "解除失败");

      return;
    }
    setLink(null);
    setView(res.data);
    onChanged?.(res.data);
    toast.success("已解除绑定");
  };

  const copy = async (text: string, what: string) => {
    if (await copyToClipboard(text)) toast.success(`已复制${what}`);
    else toast.error("复制失败，请长按手动复制");
  };

  if (error) {
    return <div className="py-4 text-sm text-danger">{error}</div>;
  }
  if (!view) {
    return (
      <div className="flex justify-center py-6">
        <Spinner size="sm" />
      </div>
    );
  }

  if (view.bound) {
    return (
      <div className="space-y-3" data-tg-bind="bound">
        <div className="flex items-center gap-3 rounded-xl border border-emerald-500/30 bg-emerald-500/5 px-3 py-2.5">
          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-sky-500/15 text-lg">
            ✈️
          </span>
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-semibold">
              已绑定 {tgWho(view.tgUsername, view.tgName)}
              {view.tgUsername && view.tgName ? (
                <span className="ml-1 font-normal text-default-500">
                  {view.tgName}
                </span>
              ) : null}
            </div>
            <div className="text-xs text-default-500">
              {tgTime(view.boundTime)} 绑定
              {view.lastSeen ? ` · 最近使用 ${tgTime(view.lastSeen)}` : ""}
            </div>
          </div>
        </div>
        <TgNotifyRow
          self={self}
          view={view}
          onChanged={(v) => {
            setView(v);
            onChanged?.(v);
          }}
        />
        <div className="flex justify-end gap-2">
          {confirmUnbind ? (
            <>
              <Button
                size="sm"
                variant="flat"
                onPress={() => setConfirmUnbind(false)}
              >
                取消
              </Button>
              <Button
                color="danger"
                isLoading={busy === "unbind"}
                size="sm"
                variant="flat"
                onPress={() => void unbind()}
              >
                确认解除
              </Button>
            </>
          ) : (
            <Button
              color="danger"
              size="sm"
              variant="flat"
              onPress={() => setConfirmUnbind(true)}
            >
              解除绑定
            </Button>
          )}
        </div>
      </div>
    );
  }

  if (!view.enabled) {
    return (
      <div className="py-2 text-sm text-default-500">
        TG 面板没有开启（设置 → Telegram 通知 → TG 面板）。
      </div>
    );
  }

  const bot = view.botUsername ? `@${view.botUsername}` : "机器人";

  return (
    <div className="space-y-3" data-tg-bind={link ? "link" : "none"}>
      <div className="text-sm text-default-600">
        {self
          ? `还没有绑定 Telegram。生成授权码后二选一：点链接按「开始」，或者在 Telegram 里把授权码发给 ${bot}。`
          : `还没有绑定 Telegram。生成授权码发给用户，他点链接按「开始」，或者把授权码发给 ${bot}，都能绑定。`}
      </div>
      {link ? (
        <div className="space-y-2.5 rounded-xl border border-sky-500/30 bg-sky-500/5 p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="text-xs text-default-500">授权码</div>
              <div
                data-tg-bind-code
                className="font-mono text-2xl font-semibold tracking-widest"
              >
                {link.code}
              </div>
            </div>
            <Button
              color="primary"
              size="sm"
              variant="flat"
              onPress={() => void copy(link.code, "授权码")}
            >
              复制授权码
            </Button>
          </div>
          <div className="flex items-center justify-between gap-2">
            <div
              data-tg-bind-link
              className="min-w-0 break-all font-mono text-xs leading-5"
            >
              {link.link}
            </div>
            <Button
              className="shrink-0"
              color="primary"
              size="sm"
              variant="flat"
              onPress={() => void copy(link.link, "链接")}
            >
              复制链接
            </Button>
          </div>
          <div className="text-xs text-default-500">
            7 天内有效（到 {tgTime(link.expiresAt)}
            ），只能用一次；重新生成后旧的作废。
          </div>
          <div className="whitespace-pre-wrap rounded-lg bg-default-100 px-2.5 py-2 text-xs text-default-600">
            {link.text}
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              color="secondary"
              size="sm"
              variant="flat"
              onPress={() =>
                void copy(link.text, self ? "整段说明" : "给用户的话")
              }
            >
              {self ? "复制整段说明" : "复制给用户的话"}
            </Button>
            {self ? (
              <Button
                color="secondary"
                size="sm"
                variant="flat"
                onPress={() => {
                  if (!openExternal(link.link))
                    window.open(link.link, "_blank", "noopener");
                }}
              >
                在 Telegram 打开
              </Button>
            ) : null}
          </div>
          <div className="flex items-center gap-1.5 text-xs text-default-400">
            <Spinner size="sm" /> 等待在 Telegram 里绑定…
          </div>
        </div>
      ) : view.codeExpiresAt ? (
        <div className="text-xs text-default-500">
          之前生成过一个授权码（{tgTime(view.codeExpiresAt)}{" "}
          前有效）。授权码只显示一次，找不到了就重新生成。
        </div>
      ) : null}
      <div className="flex justify-end">
        <Button
          color="primary"
          isLoading={busy === "gen"}
          size="sm"
          onPress={() => void generate()}
        >
          {link || view.codeExpiresAt ? "重新生成授权码" : "生成授权码"}
        </Button>
      </div>
    </div>
  );
}

export function TgBindDialog({
  user,
  isOpen,
  onClose,
}: {
  user: { id: number; user: string } | null;
  isOpen: boolean;
  onClose: () => void;
}) {
  return (
    <Modal
      backdrop="blur"
      classNames={{
        base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl",
      }}
      isOpen={isOpen && !!user}
      placement="center"
      scrollBehavior="outside"
      size="md"
      onClose={onClose}
    >
      <ModalContent>
        <ModalHeader className="flex flex-col gap-0.5">
          <span>TG 绑定</span>
          <span className="text-xs font-normal text-default-500">
            {user?.user}
          </span>
        </ModalHeader>
        <ModalBody className="pb-5">
          {user ? <TgBindPanel userId={user.id} /> : null}
        </ModalBody>
      </ModalContent>
    </Modal>
  );
}
