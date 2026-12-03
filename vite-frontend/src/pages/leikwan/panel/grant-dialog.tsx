import type {
  LeiKwanEntryCaps,
  LeiKwanEntryNode,
  LeiKwanGrant,
  LeiKwanGrantPreview,
  LeiKwanQuota,
} from "@/api/leikwan-line";

import { useEffect, useState } from "react";
import toast from "react-hot-toast";

import {
  previewLeiKwanGrant,
  saveLeiKwanGrant,
  switchLeiKwanEntry,
} from "@/api/leikwan-line";
import { HelpTip, TipLabel, TipLines } from "@/components/help-tip";
import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { DatePicker } from "@/shadcn-bridge/heroui/date-picker";
import { DatePresets } from "@/shadcn-bridge/heroui/date-presets";
import { Input } from "@/shadcn-bridge/heroui/input";
import { calendarDateToTimestamp, timestampToCalendarDate } from "@/utils/date";
import { EntryLabelPills } from "@/components/entry-label";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { Pill } from "@/pages/landing/pill";
import {
  CapPills,
  CapSummary,
  ClientPill,
  EntryDomainLine,
  OfflinePill,
} from "@/pages/leikwan/panel/entry-state";
import {
  PHONE_KEY,
  PHONE_NAME,
  phoneCaps,
  phoneKeep,
  phoneRunning,
  phoneSummary,
  usePhoneCtx,
} from "@/pages/leikwan/panel/phone-entry";
import { LabeledSwitch, LK, QuotaPill } from "@/pages/leikwan/panel/shared";
import { SwitchPills, TrafficPill } from "@/pages/leikwan/panel/live-switch";
import { setPhoneEntry } from "@/utils/app-bridge";

// Plan 266: grant the tunnel group 「利群汇聚」 to one user. The 主入口 is picked
// here once for every 利群 line; changing it moves all of the user's 利群 rule
// addresses (the LeiKwan ports are the same on every entry machine).
// 备用入口 is parked (user 11-16), so there is no field for it.
// Plan 268 (user 11-17): the grant is only 主入口 + 备线. 利群 rules count
// toward the user's 总规则数 and follow the user's 到期; traffic is not shown
// until step 2 measures it.
// Plan 295: 换主入口 opens this dialog too (grant row button / 主入口 chip /
// host drawer 「设为主入口…」). Each entry option shows 在线 / 离线, the
// LeiKwan client and what it can run; offline entries cannot be picked; a
// different entry shows the backend preview of what each forward keeps / loses.
// Plan 297 (im.gamer App only, the caller's own grant): one more option
// 「手机本地」. Picking it is stored in the App (setEntry), never on the
// server — the server 主入口 stays for the user's other devices. Picking the
// server 主入口 again only clears the phone choice; another server entry is
// the normal flow above (and clears the phone choice too).
// Plan 344 (user 11-29): this dialog is the ONLY entry picker (the 授权
// 「我的入口」 card is gone); 手机本地 is one ordinary option. Picked while not
// connected: one line + 「去连接」 (save, then 入口机 → 手机本地), or 「保存后
// 自动连接」 with 自动连接 on. Leaving 手机本地 never disconnects it (App
// 1.0.11-panel "keep") — the notes / toasts say so while it is connected.
// Plan 350 (user 11-30: on the phone 手机本地 filled the whole list, 「我不往
// 上翻，我甚至都不知道下面还有其他选项」): every option is two short lines —
// name · address, then status + 当前 + ONE capability chip (the status left
// the right edge so the name keeps one line at 390 px / 125 %); the full
// client / capability chips stay under the select for the picked entry; the
// list opens inside the dialog (taller) and a bottom fade says how many
// entries are still below. 「修改」 is gone: this
// dialog (换主入口) is the only way to change a grant (主入口 + 备线).

// Plan 376 r3 (user 12-03 night): the admin picks the entries the user may
// switch to himself (multi-select, the 主入口 always in it) and the grant's
// own 利群流量 / 到期; `self` = the same dialog on the user's page — his
// allowed entries by name (never an address), no 备线 / preview / host
// details, saved through the user's own entry-switch.

export type LeiKwanGrantDialogMode = "grant" | "entry";

/** Plan 350: line 2 of a server option — status, 当前, what it can run. */
function EntryOptionDetail({
  entry,
  caps,
  current,
  currentLabel = "当前主入口",
}: {
  entry: LeiKwanEntryNode;
  caps?: LeiKwanEntryCaps;
  current: boolean;
  /** Plan 297: 「其他设备在用」 while this phone uses 手机本地 */
  currentLabel?: string;
}) {
  return (
    <span className="mt-1 flex flex-wrap gap-1">
      {entry.online ? (
        <Pill tone={LK.ok}>在线</Pill>
      ) : (
        <OfflinePill since={entry.offlineSince} />
      )}
      {current && <Pill tone={LK.place}>{currentLabel}</Pill>}
      {entry.online && entry.leikwanStatus !== "running" && (
        <Pill title="节点在线，但没检测到利群客户端在跑" tone={LK.off}>
          客户端未检测到
        </Pill>
      )}
      <CapSummary caps={caps} />
    </span>
  );
}

function PreviewBlock({
  preview,
  loading,
  ruleCount,
}: {
  preview: LeiKwanGrantPreview | null;
  loading: boolean;
  ruleCount: number;
}) {
  if (loading)
    return (
      <div className="flex items-center gap-2 rounded-xl border border-divider px-3 py-2.5 text-xs text-default-500">
        <Spinner size="sm" /> 正在按新入口核对这个用户的利群转发…
      </div>
    );
  if (!preview) return null;
  const to = preview.to.name;
  const changed = preview.rules.filter((r) => r.changes.length > 0);

  return (
    <div
      className="space-y-2 rounded-xl border border-divider p-3"
      data-leikwan-switch-preview=""
    >
      <div className="flex flex-wrap items-center gap-1.5 text-sm font-semibold">
        换到 {to} 后
        {preview.lostRules > 0 ? (
          <Pill tone="amber">{preview.lostRules} 条转发会少功能</Pill>
        ) : (
          <Pill tone="green">功能不变</Pill>
        )}
        {preview.gainRules > 0 && (
          <Pill tone={LK.ok}>{preview.gainRules} 条多了功能</Pill>
        )}
        {changed.length > 0 && (
          <HelpTip label="换到新入口后">
            按新入口的利群客户端和面板接管的设置算（跟主机同步用的是同一套规则）。
          </HelpTip>
        )}
      </div>
      {preview.notes.map((n) => (
        <p
          key={n}
          className="rounded-lg bg-amber-500/10 px-2.5 py-1.5 text-xs text-amber-700 dark:bg-amber-400/10 dark:text-amber-300"
        >
          {n}
        </p>
      ))}
      {preview.rules.length === 0 && (
        <p className="text-xs text-default-500">
          {ruleCount > 0
            ? "读不到这个用户的利群转发"
            : "这个用户还没有利群转发"}
        </p>
      )}
      <ul className="divide-y divide-divider/60">
        {preview.rules.map((r) => (
          <li
            key={r.id}
            className="space-y-1 py-1.5"
            data-leikwan-preview-rule={r.forwardId}
          >
            <div className="flex flex-wrap items-center gap-1.5 text-xs">
              <span className="font-semibold text-foreground">{r.name}</span>
              {r.lineName && (
                <span className="text-default-400">
                  {r.lineName.replace(/^利群·/, "")}
                </span>
              )}
              {r.changes.length === 0 && <Pill tone="green">不变</Pill>}
            </div>
            {r.changes.map((c) => (
              <div
                key={c.key}
                className={`rounded-md px-2 py-1 text-xs ${
                  c.lost
                    ? "bg-red-500/10 text-red-700 dark:bg-red-400/10 dark:text-red-300"
                    : c.gain
                      ? "bg-green-500/10 text-green-700 dark:bg-green-400/10 dark:text-green-300"
                      : "bg-amber-500/10 text-amber-700 dark:bg-amber-400/10 dark:text-amber-300"
                }`}
              >
                <span className="font-medium">
                  {c.from} → {c.to}
                </span>
                {c.why && <span className="block opacity-90">{c.why}</span>}
              </div>
            ))}
            {r.kept.length > 0 && (
              <div className="text-[11px] text-default-500">
                保留：{r.kept.join(" · ")}
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

export function LeiKwanGrantDialog({
  isOpen,
  onClose,
  onSaved,
  user,
  users,
  grant,
  grants,
  entries,
  caps,
  quota,
  lineNames,
  entryLock = false,
  mode = "grant",
  presetEntry,
  phone = false,
  presetPhone = false,
  onGoConnect,
  liveGrants,
  self = false,
}: {
  isOpen: boolean;
  onClose: () => void;
  onSaved: () => void;
  user?: { id: number; name: string } | null;
  users?: { id: number; name: string }[];
  grant?: LeiKwanGrant | null;
  /** Plan 295: 「设为主入口…」 from a host — pick one of these grants */
  grants?: LeiKwanGrant[];
  entries: LeiKwanEntryNode[];
  /** Plan 295: what each entry can run (host list), by node id */
  caps?: Record<number, LeiKwanEntryCaps>;
  quota?: LeiKwanQuota;
  lineNames: string[];
  /** Plan 272: global 「只开主入口」 (the grace note depends on it) */
  entryLock?: boolean;
  /** Plan 295: 「entry」 = opened as 换主入口 */
  mode?: LeiKwanGrantDialogMode;
  /** Plan 295: entry to preselect (host drawer 「设为主入口…」) */
  presetEntry?: number;
  /** Plan 297 (im.gamer App, the caller's own grant): offer 「手机本地」 */
  phone?: boolean;
  /** Plan 297: 手机本地 drawer 「设为入口…」 preselects it */
  presetPhone?: boolean;
  /** Plan 374: the page's live grants — the 入口域名 line follows them (the
   *  form is not reset) */
  liveGrants?: LeiKwanGrant[];
  /** Plan 344: 「去连接」 → 入口机 → 手机本地 (App) */
  onGoConnect?: () => void;
  /** r3: the user switches his own 主入口 (entries = his allowed ones) */
  self?: boolean;
}) {
  const [userId, setUserId] = useState("");
  const [entry, setEntry] = useState("");
  const [backupLine, setBackupLine] = useState(true);
  // r3: entries the user may switch to himself besides the picked 主入口
  // (when the stored set is more than the 主入口 it keeps the old one too).
  const [extras, setExtras] = useState<number[]>([]);
  const [flowGb, setFlowGb] = useState("0");
  const [expireAt, setExpireAt] = useState(0);
  const [saving, setSaving] = useState(false);
  const [preview, setPreview] = useState<LeiKwanGrantPreview | null>(null);
  const [previewing, setPreviewing] = useState(false);
  // Plan 295: the grant picked inside the dialog (from a host drawer).
  const [picked, setPicked] = useState<LeiKwanGrant | null>(null);
  const pickGrant = !grant && !!grants && presetEntry !== undefined;
  const g = grant || picked;
  // Plan 374: the same grant as the page re-reads it (入口域名 state).
  const liveG = (g && liveGrants?.find((x) => x.userId === g.userId)) || g;
  // Plan 297: 手机本地 (App only).
  const phoneCtx = usePhoneCtx();
  const phoneOn = phone && !!phoneCtx;
  const phoneLocal = phoneOn && !!phoneCtx?.local;
  // Plan 344: 手机本地 up (or coming up) on this phone; the App keeps it.
  const phoneUp = phoneOn && phoneRunning(phoneCtx?.state || null);
  const keep = phoneOn && phoneKeep(phoneCtx?.info);
  const keepNote = "手机本地保持连接，要断开去 入口机 → 手机本地";

  useEffect(() => {
    if (!isOpen) return;
    setPicked(null);
    setPreview(null);
    setUserId(user ? String(user.id) : grant ? String(grant.userId) : "");
    // Plan 315: a preset server entry (我的入口 dropdown) wins over 手机本地.
    setEntry(
      phoneOn && presetPhone
        ? PHONE_KEY
        : presetEntry !== undefined
          ? String(presetEntry)
          : phoneOn && phoneLocal
            ? PHONE_KEY
            : grant
              ? String(grant.mainEntryNodeId)
              : "",
    );
    setBackupLine(grant ? grant.backupLine : true);
    const limitsOf = (x?: LeiKwanGrant | null) => {
      const ids = x?.allowedEntryNodeIds || [];

      setExtras(ids.length > 1 ? ids : []);
      setFlowGb(String(x?.flowLimitGb || 0));
      setExpireAt(x?.expireAt || 0);
    };

    limitsOf(grant);
    // Plan 295: 「设为主入口…」 with one granted user picks that user.
    if (!grant && presetEntry !== undefined && grants?.length === 1) {
      setPicked(grants[0]);
      setUserId(String(grants[0].userId));
      setBackupLine(grants[0].backupLine);
      limitsOf(grants[0]);
    }
  }, [
    isOpen,
    user,
    grant,
    presetEntry,
    grants,
    phoneOn,
    presetPhone,
    phoneLocal,
  ]);

  const entryNode = entries.find((e) => String(e.id) === entry);
  // Plan 376: the current 主入口's agent winds it down by traffic.
  const oldDrains = !!entries.find((e) => e.id === g?.mainEntryNodeId)?.drain;
  const pickedPhone = phoneOn && entry === PHONE_KEY;
  const changedEntry =
    !!g && entry !== "" && String(g.mainEntryNodeId) !== entry && !pickedPhone;
  // Plan 370: the user's clients dial his fixed entry name.
  const named = liveG?.entryDomain?.state === "ready";
  // Plan 297: the phone-only choice changes (nothing written for the entry).
  const phoneSwitch = phoneOn && pickedPhone !== phoneLocal && !changedEntry;
  const title =
    user?.name ||
    g?.userName ||
    users?.find((u) => String(u.id) === userId)?.name;
  // Offline entries cannot be picked; the current one stays listed.
  const disabledKeys = entries
    .filter((e) => !e.online && String(e.id) !== String(g?.mainEntryNodeId))
    .map((e) => String(e.id));
  const entryOffline = !!entryNode && !entryNode.online;

  // Plan 295: the backend preview of the forwards on the picked entry.
  // Plan 297: also for 手机本地 (the App's capability data).
  const phoneReq = phoneCtx?.req;
  const previewPhone = pickedPhone && !phoneLocal;

  useEffect(() => {
    if (self || !isOpen || !(changedEntry || previewPhone) || !g) {
      setPreview(null);

      return;
    }
    let live = true;

    setPreviewing(true);
    void previewLeiKwanGrant(
      previewPhone
        ? { userId: g.userId, mainEntryNodeId: 0, local: true, phone: phoneReq }
        : { userId: g.userId, mainEntryNodeId: parseInt(entry, 10) },
    ).then((res) => {
      if (!live) return;
      setPreviewing(false);
      if (res.code === 0) setPreview(res.data);
      else {
        setPreview(null);
        toast.error(res.msg || "核对失败");
      }
    });

    return () => {
      live = false;
    };
  }, [isOpen, changedEntry, entry, g, previewPhone, phoneReq?.warm, self]);

  const pickUser = (id: string) => {
    const next = (grants || []).find((x) => String(x.userId) === id) || null;

    setPicked(next);
    setUserId(id);
    if (next) {
      setBackupLine(next.backupLine);
      const ids = next.allowedEntryNodeIds || [];

      setExtras(ids.length > 1 ? ids : []);
      setFlowGb(String(next.flowLimitGb || 0));
      setExpireAt(next.expireAt || 0);
    }
  };

  // Plan 297: 手机本地 picked, or back from it to the server 主入口 — the
  // App keeps the choice; the grant is written only for a 备线 change.
  const savePhone = async (go = false) => {
    if (!g) return;
    setSaving(true);
    if (backupLine !== g.backupLine) {
      const res = await saveLeiKwanGrant({
        userId: g.userId,
        mainEntryNodeId: g.mainEntryNodeId,
        backupLine,
      });

      if (res.code !== 0) {
        setSaving(false);
        toast.error(res.msg || "保存失败");

        return;
      }
    }
    try {
      await setPhoneEntry(pickedPhone ? "local" : "server");
    } catch (e) {
      setSaving(false);
      toast.error((e as Error).message || "App 没有完成这个操作");

      return;
    }
    setSaving(false);
    if (!phoneSwitch) {
      if (!go || backupLine !== g.backupLine) toast.success("授权已保存");
    } else if (pickedPhone)
      toast.success("这台手机的入口换成手机本地（面板里的主入口不变）");
    else
      toast.success(
        `这台手机换回 ${g.mainEntryName || "主入口"}（面板不用改）${keep && phoneUp ? `；${keepNote}` : ""}`,
      );
    onSaved();
    onClose();
    if (go) onGoConnect?.();
  };

  // r3: the set sent with the grant — the picked 主入口 always in it; an
  // entry that left the 利群入口 group (not listed, cannot be unticked) drops.
  const allowedIds = Array.from(
    new Set(
      [
        parseInt(entry, 10),
        ...extras.filter((x) => entries.some((e) => e.id === x)),
      ].filter((x) => x > 0),
    ),
  ).sort((a, b) => a - b);
  const flowNum = Math.max(0, Math.floor(Number(flowGb) || 0));

  // r3: the user's own switch (allowed entries only; same flow as the admin's).
  const saveSelf = async () => {
    const eid = parseInt(entry, 10);

    if (!eid || !changedEntry) return;
    setSaving(true);
    const res = await switchLeiKwanEntry(eid);

    setSaving(false);
    if (res.code !== 0) {
      toast.error(res.msg || "换主入口失败");

      return;
    }
    toast.success(`主入口换到 ${entryNode?.name || ""}`);
    onSaved();
    onClose();
  };

  const save = async () => {
    if (self) {
      await saveSelf();

      return;
    }
    if (phoneOn && (pickedPhone || (phoneLocal && !changedEntry))) {
      await savePhone();

      return;
    }
    const uid = parseInt(userId, 10);
    const eid = parseInt(entry, 10);

    if (!uid || !eid) {
      toast.error(pickGrant ? "请选择用户" : "请选择用户和主入口");

      return;
    }
    setSaving(true);
    const res = await saveLeiKwanGrant({
      userId: uid,
      mainEntryNodeId: eid,
      backupLine,
      allowedEntryNodeIds: allowedIds,
      flowLimitGb: flowNum,
      expireAt,
    });

    setSaving(false);
    if (res.code !== 0) {
      toast.error(res.msg || "保存失败");

      return;
    }
    // Plan 344: leaving 手机本地 keeps it connected (App "keep").
    const kept = phoneLocal && keep && phoneUp ? `；${keepNote}` : "";

    if (res.data?.movedRules)
      toast.success(
        `已保存：${res.data.movedRules} 条利群转发的地址改到 ${entryNode?.name}${kept}`,
      );
    else toast.success(`授权已保存${kept}`);
    (res.data?.warnings || []).forEach((w) => toast.error(w));
    // Plan 297: another server entry from 手机本地 also clears the phone choice.
    if (phoneLocal) await setPhoneEntry("server").catch(() => undefined);
    onSaved();
    onClose();
  };

  const entryTitle = mode === "entry" || pickGrant;
  // Plan 297: the 「手机本地」 option (App only, first).
  const phoneOption = () => {
    const sum = phoneSummary(phoneCtx?.state || null);

    return (
      <SelectItem
        key={PHONE_KEY}
        description={
          // Plan 350: line 2 = status, 当前, 只在这台手机, one capability chip.
          <span className="mt-1 flex flex-wrap gap-1">
            <Pill tone={sum.tone}>{sum.text}</Pill>
            {phoneLocal && <Pill tone={LK.place}>当前入口</Pill>}
            <Pill tone={LK.phone}>只在这台手机</Pill>
            <CapSummary phone caps={phoneCaps(phoneCtx?.info || null)} />
          </span>
        }
        textValue={`${PHONE_NAME} · 127.0.0.1`}
      >
        {`${PHONE_NAME} · 127.0.0.1`}
      </SelectItem>
    );
  };

  return (
    <Modal
      classNames={{ base: "!w-[calc(100%-24px)] sm:max-w-xl rounded-2xl" }}
      isOpen={isOpen}
      placement="center"
      scrollBehavior="inside"
      size="xl"
      onClose={onClose}
    >
      <ModalContent>
        <ModalHeader>
          {entryTitle ? "换主入口" : "分配隧道组"}
          {title ? ` · 用户 ${title}` : ""}
        </ModalHeader>
        <ModalBody className="space-y-4">
          {pickGrant && (
            <Select
              label="用户"
              listboxVariant="grouped"
              placeholder="选择已授权的用户"
              selectedKeys={userId ? [userId] : []}
              variant="bordered"
              onSelectionChange={(keys) =>
                pickUser(String(Array.from(keys)[0] || ""))
              }
            >
              {(grants || []).map((x) => (
                <SelectItem
                  key={String(x.userId)}
                  description={`现在的主入口：${x.mainEntryName || "—"}`}
                >
                  {x.userName || `#${x.userId}`}
                </SelectItem>
              ))}
            </Select>
          )}
          {!user && !grant && !pickGrant && users && (
            <Select
              isSearchable
              label="用户"
              placeholder="选择用户"
              selectedKeys={userId ? [userId] : []}
              variant="bordered"
              onSelectionChange={(keys) =>
                setUserId(String(Array.from(keys)[0] || ""))
              }
            >
              {users.map((u) => (
                <SelectItem key={String(u.id)}>{u.name}</SelectItem>
              ))}
            </Select>
          )}
          {!entryTitle && (
            <div className="flex flex-wrap items-center gap-2 rounded-xl bg-teal-500/10 px-3 py-2 dark:bg-teal-400/10">
              <span className="text-sm font-medium">隧道组</span>
              <Pill tone={LK.place}>利群汇聚</Pill>
              <span className="text-xs text-default-500">
                {lineNames.length
                  ? lineNames.map((n) => n.replace(/^利群·/, "")).join(" · ")
                  : "利群专线"}
                ，全线
              </span>
            </div>
          )}
          {/* Plan 350: the list opens IN the dialog (it grows, up to ~62 vh)
              — as an overlay it was clipped to the short dialog (~180 px at
              390 px / 125 %: one 手机本地 option filled it). */}
          <Select
            classNames={{ listbox: "static !max-h-[min(62vh,30rem)]" }}
            disabledKeys={disabledKeys}
            label={
              <TipLabel
                text="主入口"
                tip={
                  self
                    ? "管理员给你开了这几个入口，可以自己换；离线的入口不能选"
                    : "从节点分组「利群入口」里选；离线的入口不能选"
                }
              />
            }
            listboxVariant="grouped"
            moreHint={(n) => `下面还有 ${n} 个入口 ↓`}
            placeholder="选择主入口"
            selectedKeys={entry ? [entry] : []}
            variant="bordered"
            onSelectionChange={(keys) =>
              setEntry(String(Array.from(keys)[0] || ""))
            }
          >
            {[
              ...(phoneOn ? [phoneOption()] : []),
              ...entries.map((e) => (
                <SelectItem
                  key={String(e.id)}
                  description={
                    <EntryOptionDetail
                      caps={caps?.[e.id]}
                      current={String(e.id) === String(g?.mainEntryNodeId)}
                      currentLabel={phoneLocal ? "其他设备在用" : undefined}
                      entry={e}
                    />
                  }
                  textValue={self ? e.name : `${e.name} · ${e.host}`}
                >
                  {/* The list shows textValue; 客户端未检测到 is on line 2 and
                      电信 / 联通 / IPv6 under the select (plan 350). r3: the
                      user's own dialog shows names only (no address). */}
                  {self ? e.name : `${e.name} · ${e.host}`}
                </SelectItem>
              )),
            ]}
          </Select>
          {entryNode && (
            <div
              className="-mt-2 flex flex-wrap items-center gap-1"
              data-leikwan-entry-picked={entryNode.id}
            >
              {entryNode.online ? (
                <Pill tone={LK.ok}>在线</Pill>
              ) : (
                <OfflinePill inline since={entryNode.offlineSince} />
              )}
              <ClientPill caps={caps?.[entryNode.id]} />
              <CapPills caps={caps?.[entryNode.id]} />
              <EntryLabelPills label={entryNode.entryLabel} />
            </div>
          )}
          {/* Plan 370: the user's fixed 利群 entry name (admin view). */}
          {liveG?.entryDomain && !pickedPhone && (
            <EntryDomainLine
              admin={!self}
              className="-mt-1"
              ed={liveG.entryDomain}
              mainNodeId={liveG.mainEntryNodeId}
            />
          )}
          {/* Plan 376: where the user's traffic goes now, old entries
              winding down, a client dialing a closed entry. */}
          {liveG &&
            !pickedPhone &&
            (!!liveG.live?.known ||
              !!liveG.live?.old?.length ||
              !!liveG.live?.attempts?.length) && (
              <div
                className="-mt-1 flex flex-wrap items-center gap-1"
                data-leikwan-dialog-live=""
              >
                {/* r3: variant B — one 「»»» X」 chip per entry with traffic. */}
                <TrafficPill live={liveG.live} />
                <SwitchPills withOpen g={liveG} />
              </div>
            )}
          {pickedPhone && (
            <div
              className="-mt-2 flex flex-wrap items-center gap-1"
              data-leikwan-entry-picked="phone"
            >
              <Pill tone={LK.phone}>只在这台手机</Pill>
              <Pill tone={phoneSummary(phoneCtx?.state || null).tone}>
                {phoneSummary(phoneCtx?.state || null).text}
              </Pill>
              <ClientPill caps={phoneCaps(phoneCtx?.info || null)} />
              <CapPills phone caps={phoneCaps(phoneCtx?.info || null)} />
              {/* Plan 346: the old violet note (the preview below repeats its
                  first half as the server's own note). */}
              {!phoneLocal && (
                <HelpTip label="手机本地">
                  只在这台手机上生效：面板里的主入口还是{" "}
                  {g?.mainEntryName || "—"}
                  ，电脑和别的设备照常走它。这台手机上的利群转发改走
                  127.0.0.1:端口（复制链接；这时生成的订阅也是手机本地的）。
                </HelpTip>
              )}
            </div>
          )}
          {/* Plan 344 (A3): 手机本地 not connected — one line + 「去连接」. */}
          {pickedPhone && !phoneUp && (
            <div
              className="-mt-2 flex items-center gap-2 rounded-lg bg-default-100 px-3 py-1.5 text-xs text-default-600 dark:bg-default-100/60"
              data-phone-connect-note={
                phoneCtx?.state?.autoConnect ? "auto" : "manual"
              }
            >
              <span className="min-w-0 flex-1">
                {phoneCtx?.state?.autoConnect
                  ? "手机本地还没连接：「打开 App 自动连接」开着，保存后马上连接。"
                  : "手机本地还没连接。"}
              </span>
              {!phoneCtx?.state?.autoConnect && onGoConnect && (
                <Button
                  className="h-7 shrink-0 rounded-full bg-teal-500/15 px-3 text-xs font-semibold text-teal-700 hover:bg-teal-500/25 dark:bg-teal-400/15 dark:text-teal-300"
                  color="success"
                  data-phone-go-connect=""
                  isDisabled={saving}
                  size="sm"
                  variant="flat"
                  onPress={() => void savePhone(true)}
                >
                  去连接
                </Button>
              )}
            </div>
          )}
          {phoneSwitch && !pickedPhone && (
            <p
              className="-mt-2 rounded-lg bg-amber-500/15 px-3 py-2 text-xs text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
              data-phone-switch-note="back"
            >
              这台手机换回 {g?.mainEntryName || "主入口"}：面板不用改。
              {!phoneUp ? "" : keep ? `${keepNote}。` : "手机本地会断开。"}
            </p>
          )}
          {phoneLocal && changedEntry && (
            <p
              className="-mt-2 rounded-lg bg-amber-500/15 px-3 py-2 text-xs text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
              data-phone-switch-note="server"
            >
              这台手机也换到这个服务器入口。
              {!phoneUp ? "" : keep ? `${keepNote}。` : "手机本地会断开。"}
            </p>
          )}
          {entryOffline && !changedEntry && (
            <p className="-mt-2 rounded-lg bg-red-500/10 px-3 py-2 text-xs text-red-700 dark:bg-red-400/15 dark:text-red-300">
              现在的主入口 {entryNode?.name}{" "}
              {self
                ? "离线：你的利群转发连不上，换到一台在线的入口即可。"
                : "离线：这个用户的利群转发连不上，换到一台在线的入口即可。"}
            </p>
          )}
          {changedEntry && named && (
            <p
              className="-mt-2 rounded-lg bg-amber-500/15 px-3 py-2 text-xs text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
              data-leikwan-entry-change="named"
            >
              入口域名会自动改指到新入口，客户端不用改；
              {!entryLock
                ? "旧入口暂时不会停用（设置里「只开主入口」没开）。"
                : oldDrains
                  ? "旧入口用完再关：5 分钟没有新连接后不再接新连接，已有连接用完就关（最长各 2 小时，到点一定关闭），正在用的不会断。"
                  : "旧入口 3 分钟后停用。"}
              <HelpTip className="-my-1 ml-0.5" label="换主入口">
                <TipLines
                  lines={[
                    `${self ? "你" : "这个用户"}的订阅和链接里，利群入口都是 ${liveG?.entryDomain?.domain || "入口域名"}。换主入口只把它改指到 ${entryNode?.name || "新入口"}（约 1 分钟生效），客户端和分流都不用动，也不用刷新订阅。`,
                    entryLock &&
                      (oldDrains
                        ? `域名改好后，旧入口 ${g?.mainEntryName || ""} 至少保留 3 分钟；5 分钟没有新连接后不再接新连接，已有连接都结束后停用（最长各 2 小时）。`
                        : `域名改好后，旧入口 ${g?.mainEntryName || ""} 再保留 3 分钟，然后停用。`),
                    entryLock &&
                      oldDrains &&
                      "运营商 DNS 和客户端会缓存旧地址，一般几分钟，有的客户端要断开重连才换。",
                  ]}
                />
              </HelpTip>
            </p>
          )}
          {changedEntry && !named && self && (
            <p
              className="-mt-2 rounded-lg bg-amber-500/15 px-3 py-2 text-xs text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
              data-leikwan-entry-change="ip-self"
            >
              你的 {g?.ruleCount || 0} 条利群转发会改走 {entryNode?.name}
              ，刷新订阅或重新复制链接即可。
              {!entryLock
                ? "旧入口暂时不会停用。"
                : `旧入口 ${g?.mainEntryName || ""} 保留到你刷新任一订阅（最多 3 分钟），然后停用。`}
            </p>
          )}
          {changedEntry && !named && !self && (
            <p className="-mt-2 rounded-lg bg-amber-500/15 px-3 py-2 text-xs text-amber-700 dark:bg-amber-400/15 dark:text-amber-300">
              {g?.ruleCount || 0} 条利群转发的地址改成 {entryNode?.host}
              :端口，用户刷新订阅或重新复制链接即可。
              {!entryLock
                ? "旧入口暂时不会停用（设置里「只开主入口」没开）。"
                : // r2 (user 12-03): IP-sub users never drain — cut as before.
                  `旧入口 ${g?.mainEntryName || ""} 保留到用户刷新任一订阅（最多 3 分钟），然后停用。`}
              <HelpTip className="-my-1 ml-0.5" label="换主入口">
                <TipLines
                  lines={[
                    `换主入口后，这个用户所有利群转发的地址都改成 ${entryNode?.host || ""}:端口 （共 ${g?.ruleCount || 0} 条）。利群那边不用改；用户刷新订阅或重新复制链接即可。`,
                    entryLock &&
                      `旧入口 ${g?.mainEntryName || ""} 会保留到这个用户刷新任一订阅（最多 3 分钟），然后停用（订阅里是 IP 的用户不按流量收尾）。`,
                  ]}
                />
              </HelpTip>
            </p>
          )}
          {(changedEntry || previewPhone) && (
            <PreviewBlock
              loading={previewing}
              preview={preview}
              ruleCount={g?.ruleCount || 0}
            />
          )}
          {!self && (
            <div className="rounded-xl border border-divider p-3">
              <div className="flex items-center gap-1">
                <LabeledSwitch
                  isSelected={backupLine}
                  onValueChange={setBackupLine}
                >
                  备线 {backupLine ? "开" : "关"}
                </LabeledSwitch>
                <HelpTip label="备线">
                  <TipLines
                    lines={[
                      "开：这个用户的每条利群转发都自动带一条备线（每条专线自己设的备线隧道，到同一落地）；日志快切时走它，经主入口转发，用户地址不变。",
                      "关：自动备线删掉（导入时链接的现有备线不动）。",
                    ]}
                  />
                </HelpTip>
              </div>
              {/* Plan 346: the consequence stays visible when it applies. */}
              {!!g?.backupLine && !backupLine && (
                <p className="mt-1 text-xs text-amber-700 dark:text-amber-300">
                  关掉后保存会删掉自动备线
                </p>
              )}
            </div>
          )}
          {/* r3 (user 12-03 night): the entries the user may switch to
              himself — the 主入口 is always one of them. */}
          {!self && !pickedPhone && entries.length > 1 && (
            <div
              className="space-y-2 rounded-xl border border-divider p-3"
              data-leikwan-allowed-pick=""
            >
              <div className="flex items-center gap-1 text-sm font-medium">
                用户可以自己换的入口
                <HelpTip label="可用入口">
                  <TipLines
                    lines={[
                      "勾上的入口，用户可以在自己的利群汇聚页里换主入口（同样的保留 → 收尾 → 关闭流程，用户看不到 IP）。",
                      "主入口一定在里面；只勾主入口 = 用户不能自己换。",
                    ]}
                  />
                </HelpTip>
              </div>
              <div className="flex flex-wrap gap-x-4 gap-y-2">
                {entries.map((e) => {
                  const isMain = String(e.id) === entry;

                  return (
                    <Checkbox
                      key={e.id}
                      data-leikwan-allowed-entry={e.id}
                      isDisabled={isMain}
                      isSelected={isMain || extras.includes(e.id)}
                      onValueChange={(on) =>
                        setExtras((cur) =>
                          on
                            ? Array.from(new Set([...cur, e.id]))
                            : cur.filter((x) => x !== e.id),
                        )
                      }
                    >
                      {e.name}
                      {isMain ? "（主入口）" : ""}
                      {!e.online ? " · 离线" : ""}
                    </Checkbox>
                  );
                })}
              </div>
            </div>
          )}
          {/* r3: the grant's own 利群流量 / 到期 (whichever limit comes first). */}
          {!self && !pickedPhone && (
            <div
              className="grid grid-cols-1 gap-3 sm:grid-cols-2"
              data-leikwan-grant-limits=""
            >
              <Input
                description="0 = 不限；用完后利群转发暂停，随用户流量重置"
                label="利群流量 (GB)"
                min="0"
                type="number"
                value={flowGb}
                variant="bordered"
                onChange={(e) =>
                  setFlowGb(e.target.value.replace(/[^0-9]/g, ""))
                }
              />
              <DatePicker
                showMonthAndYearPickers
                description="不填 = 跟账号；账号和授权谁先到期按谁"
                label="利群授权到期"
                permanentLabel="跟账号到期"
                value={timestampToCalendarDate(expireAt > 0 ? expireAt : null)}
                onChange={(d) =>
                  setExpireAt(calendarDateToTimestamp(d, true) || 0)
                }
              >
                <DatePresets
                  presets={[
                    { label: "1 月后", offsetDays: 30 },
                    { label: "3 月后", offsetDays: 90 },
                    { label: "6 月后", offsetDays: 180 },
                    { label: "1 年后", offsetDays: 365 },
                    { label: "跟账号", value: 0 },
                  ]}
                  onChange={(ts) => setExpireAt(ts)}
                />
              </DatePicker>
            </div>
          )}
          {!entryTitle && (
            <div className="flex flex-wrap items-center gap-1.5">
              <QuotaPill quota={quota} />
              <HelpTip label="利群名额">
                <TipLines
                  lines={[
                    "名额是整个利群账号共用的；授权时不扣，添加转发时才扣。",
                    "利群转发数和到期跟用户：利群转发数在用户编辑里设，不占总转发数；用户到期后不能再添加。",
                  ]}
                />
              </HelpTip>
            </div>
          )}
        </ModalBody>
        <ModalFooter>
          <Button color="danger" variant="flat" onPress={onClose}>
            取消
          </Button>
          <Button
            color="success"
            isDisabled={
              (entryOffline && changedEntry) || (self && !changedEntry)
            }
            isLoading={saving}
            variant="flat"
            onPress={() => void save()}
          >
            {self
              ? changedEntry
                ? `换到 ${entryNode?.name || ""}`
                : "选一个入口"
              : changedEntry
                ? "保存，换主入口"
                : phoneSwitch
                  ? pickedPhone
                    ? "保存，换到手机本地"
                    : `保存，换回 ${g?.mainEntryName || "主入口"}`
                  : "保存授权"}
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
