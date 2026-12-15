// Plan 417 「TG 面板」: one user's Telegram binding — 已绑定 @name · 时间 +
// 解除绑定, or 生成绑定链接 (t.me/<bot>?start=u_<code>, 7 days, one use) with
// copy buttons and a ready-to-paste text. Used by the admin 用户 page dialog
// (userId set) and the 个人中心 card (own account).

import type { TgBindLink, TgLinkView } from "@/api/tgpanel";

import { useCallback, useEffect, useState } from "react";
import toast from "react-hot-toast";

import { getTgLink, newTgBindLink, unbindTg } from "@/api/tgpanel";
import { Button } from "@/shadcn-bridge/heroui/button";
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

  return (
    <div className="space-y-3" data-tg-bind={link ? "link" : "none"}>
      <div className="text-sm text-default-600">
        {self
          ? "还没有绑定 Telegram。生成链接后在 Telegram 里打开，按「开始」就绑定好了，以后可以直接在 Telegram 里打开面板。"
          : "还没有绑定 Telegram。生成链接发给用户，他在 Telegram 里按「开始」就绑定好了。"}
      </div>
      {link ? (
        <div className="space-y-2 rounded-xl border border-sky-500/30 bg-sky-500/5 p-3">
          <div
            data-tg-bind-link
            className="break-all font-mono text-xs leading-5"
          >
            {link.link}
          </div>
          <div className="text-xs text-default-500">
            7 天内有效（到 {tgTime(link.expiresAt)}
            ），只能用一次；重新生成后旧链接失效。
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              color="primary"
              size="sm"
              variant="flat"
              onPress={() => void copy(link.link, "链接")}
            >
              复制链接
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
            ) : (
              <Button
                color="secondary"
                size="sm"
                variant="flat"
                onPress={() => void copy(link.text, "给用户的话")}
              >
                复制给用户的话
              </Button>
            )}
          </div>
          {!self ? (
            <div className="whitespace-pre-wrap rounded-lg bg-default-100 px-2.5 py-2 text-xs text-default-600">
              {link.text}
            </div>
          ) : null}
          <div className="flex items-center gap-1.5 text-xs text-default-400">
            <Spinner size="sm" /> 等待在 Telegram 里按「开始」…
          </div>
        </div>
      ) : view.codeExpiresAt ? (
        <div className="text-xs text-default-500">
          之前生成过一个链接（{tgTime(view.codeExpiresAt)}{" "}
          前有效）。链接只显示一次，找不到了就重新生成。
        </div>
      ) : null}
      <div className="flex justify-end">
        <Button
          color="primary"
          isLoading={busy === "gen"}
          size="sm"
          onPress={() => void generate()}
        >
          {link || view.codeExpiresAt ? "重新生成链接" : "生成绑定链接"}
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
