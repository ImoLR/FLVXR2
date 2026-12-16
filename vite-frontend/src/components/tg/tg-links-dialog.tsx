// Plan 417 round 2: 「用户 TG 绑定」 — every Telegram user bound to the panel
// (one row per person; usb + usb2 together), his accounts with 已过期 /
// 已停用, 接收通知 开 / 关 and 已屏蔽机器人 (the admin only sees these; users
// switch 接收通知 themselves), last use. Opened from the 我的状态 admin card.

import type { TgDirUser } from "@/api/tgpanel";

import { useEffect, useMemo, useState } from "react";

import { getTgDirectory } from "@/api/tgpanel";
import { Input } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { tgTime, tgWho } from "@/components/tg/tg-bind-panel";

const PILL =
  "inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] font-semibold leading-4";

interface Person {
  tgUserId: number;
  tgUsername?: string;
  tgName?: string;
  notify: boolean;
  blocked: boolean;
  lastSeen: number;
  users: TgDirUser[];
}

function accountTag(u: TgDirUser, now: number) {
  if (u.status === 0) return "已停用";
  if (u.expTime && u.expTime > 0 && u.expTime <= now) return "已过期";

  return "";
}

export default function TgLinksDialog({
  isOpen,
  onClose,
}: {
  isOpen: boolean;
  onClose: () => void;
}) {
  const [users, setUsers] = useState<TgDirUser[] | null>(null);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");

  useEffect(() => {
    if (!isOpen) return;
    void getTgDirectory().then((res) => {
      if (res.code === 0 && res.data) setUsers(res.data.users);
      else setError(res.msg || "读取失败");
    });
  }, [isOpen]);

  const people = useMemo(() => {
    const by = new Map<number, Person>();

    for (const u of users ?? []) {
      if (!u.bound || !u.tgUserId) continue;
      const p = by.get(u.tgUserId) ?? {
        tgUserId: u.tgUserId,
        tgUsername: u.tgUsername,
        tgName: u.tgName,
        notify: u.notify !== false,
        blocked: Boolean(u.blocked),
        lastSeen: 0,
        users: [],
      };

      p.users.push(u);
      p.lastSeen = Math.max(p.lastSeen, u.lastSeen ?? 0);
      by.set(u.tgUserId, p);
    }

    return [...by.values()].sort((a, b) => b.lastSeen - a.lastSeen);
  }, [users]);
  const q = query.trim().toLowerCase();
  const shown = q
    ? people.filter(
        (p) =>
          (p.tgUsername || "").toLowerCase().includes(q) ||
          (p.tgName || "").toLowerCase().includes(q) ||
          p.users.some((u) => u.name.toLowerCase().includes(q)),
      )
    : people;
  const now = Date.now();
  const off = people.filter((p) => !p.notify).length;

  return (
    <Modal
      backdrop="blur"
      classNames={{
        base: "!w-[calc(100%-24px)] !mx-auto sm:!w-full rounded-2xl",
      }}
      isOpen={isOpen}
      placement="center"
      scrollBehavior="inside"
      size="lg"
      onClose={onClose}
    >
      <ModalContent>
        <ModalHeader className="flex flex-col gap-0.5">
          <span>用户 TG 绑定</span>
          <span className="text-xs font-normal text-default-500">
            {users
              ? `${people.length} 人已绑定${off ? ` · ${off} 人关闭了通知` : ""}`
              : ""}
          </span>
        </ModalHeader>
        <ModalBody data-tg-links className="space-y-3 pb-5">
          {error ? (
            <div className="py-4 text-sm text-danger">{error}</div>
          ) : !users ? (
            <div className="flex justify-center py-8">
              <Spinner />
            </div>
          ) : people.length === 0 ? (
            <div className="py-6 text-center text-sm text-default-500">
              还没有用户绑定 Telegram
            </div>
          ) : (
            <>
              <Input
                placeholder="搜索用户名或 @TG"
                size="sm"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              <p className="text-[11px] text-default-400">
                「接收通知」由用户自己在 TG 面板、个人中心或机器人 /notify
                里开关，这里只能看。
              </p>
              <div className="overflow-hidden rounded-xl border border-divider">
                {shown.map((p) => (
                  <div
                    key={p.tgUserId}
                    className="border-b border-divider px-3 py-2.5 last:border-b-0"
                    data-tg-link-person={p.tgUserId}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="min-w-0 truncate text-sm font-medium">
                        {tgWho(p.tgUsername, p.tgName)}
                      </span>
                      <span className="flex shrink-0 gap-1">
                        {p.blocked ? (
                          <span
                            className={`${PILL} bg-amber-500/15 text-amber-700 dark:bg-amber-400/20 dark:text-amber-300`}
                          >
                            已屏蔽机器人
                          </span>
                        ) : null}
                        <span
                          className={`${PILL} ${
                            p.notify
                              ? "bg-emerald-500/15 text-emerald-700 dark:bg-emerald-400/20 dark:text-emerald-300"
                              : "bg-slate-500/10 text-slate-600 dark:bg-slate-400/15 dark:text-slate-300"
                          }`}
                        >
                          通知{p.notify ? "开" : "关"}
                        </span>
                      </span>
                    </div>
                    <div className="mt-0.5 truncate text-xs text-default-600">
                      {p.users
                        .map((u) => {
                          const tag = accountTag(u, now);

                          return tag ? `${u.name}（${tag}）` : u.name;
                        })
                        .join("、")}
                    </div>
                    {p.lastSeen ? (
                      <div className="text-[11px] text-default-400">
                        最近使用 {tgTime(p.lastSeen)}
                      </div>
                    ) : null}
                  </div>
                ))}
              </div>
            </>
          )}
        </ModalBody>
      </ModalContent>
    </Modal>
  );
}
