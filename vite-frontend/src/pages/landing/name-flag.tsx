import { useId, useMemo, useState } from "react";
import { ChevronDown, Flag } from "lucide-react";
import toast from "react-hot-toast";

import { LandingNode, setLandingNodeFlag } from "@/api/landing";
import { Label } from "@/components/ui/label";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Input } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import {
  REGION_CODES,
  compareRegions,
  regionFlag,
  regionName,
} from "@/utils/region";

// Plan 406 「国旗」: a landing node may put its region's flag before its name
// in its links and subscription node names ('off' | 'auto' | ISO code). The
// stored name never changes; the panel adds the flag when it builds a link.
export const NAME_FLAG_OFF = "off";
export const NAME_FLAG_AUTO = "auto";

// The picker's quick row (the rest: search / full list).
const COMMON_FLAGS = [
  "HK",
  "TW",
  "JP",
  "SG",
  "KR",
  "US",
  "MO",
  "CN",
  "DE",
  "GB",
  "NL",
  "MY",
];

/** Two regional indicator symbols at the start: the name has a flag already. */
export const startsWithFlag = (name: string) =>
  /^[\u{1F1E6}-\u{1F1FF}]{2}/u.test(name);

/** The region whose flag a name gets (mirror of repo.LandingNodeFlagShown). */
export function nameFlagShown(
  mode: string,
  auto: string | undefined,
  name: string,
): string {
  const code =
    mode === NAME_FLAG_AUTO
      ? auto || ""
      : mode === NAME_FLAG_OFF || !mode
        ? ""
        : mode;
  const trimmed = name.trim();

  if (!code || !trimmed || startsWithFlag(trimmed)) return "";

  return code;
}

/** The node's name as its links / subscriptions show it. */
export function flaggedName(node: LandingNode): string {
  const flag = regionFlag(node.nameFlagRegion);

  return flag ? `${flag} ${node.name}` : node.name;
}

function FlagPicker({
  value,
  auto,
  onPick,
}: {
  value: string;
  auto?: string;
  onPick: (mode: string) => void;
}) {
  const [query, setQuery] = useState("");
  const all = useMemo(() => [...REGION_CODES].sort(compareRegions), []);
  const q = query.trim().toLowerCase();
  const list = q
    ? all.filter(
        (code) =>
          code.toLowerCase().includes(q) ||
          regionName(code).toLowerCase().includes(q),
      )
    : all;
  const item = (selected: boolean) =>
    `flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm ${selected ? "bg-primary/10 font-medium text-primary" : "hover:bg-default-100"}`;

  return (
    <div
      className="space-y-2 rounded-lg border border-divider bg-content1 p-2"
      data-name-flag-picker=""
    >
      <button
        aria-pressed={value === NAME_FLAG_AUTO}
        className={`w-full ${item(value === NAME_FLAG_AUTO)}`}
        data-name-flag-option="auto"
        type="button"
        onClick={() => onPick(NAME_FLAG_AUTO)}
      >
        <span className="w-6 shrink-0 text-center text-base leading-none">
          {auto ? (
            regionFlag(auto)
          ) : (
            <Flag className="mx-auto text-default-400" size={14} />
          )}
        </span>
        <span>
          自动（
          {auto ? `服务器：${regionName(auto)}` : "服务器没有地区，不加国旗"}）
        </span>
      </button>
      <div className="flex flex-wrap gap-1" data-name-flag-common="">
        {COMMON_FLAGS.map((code) => (
          <button
            key={code}
            aria-pressed={value === code}
            className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs ${value === code ? "border-primary bg-primary/10 font-medium text-primary" : "border-divider hover:bg-default-100"}`}
            data-name-flag-option={code}
            type="button"
            onClick={() => onPick(code)}
          >
            <span className="text-sm leading-none">{regionFlag(code)}</span>
            {regionName(code)}
          </button>
        ))}
      </div>
      <Input
        aria-label="搜索国家或地区"
        placeholder="搜索国家或地区（中文或代码）"
        value={query}
        variant="bordered"
        onChange={(event) => setQuery(event.target.value)}
      />
      <div
        className="max-h-48 overflow-y-auto"
        data-name-flag-list=""
        role="listbox"
      >
        {list.map((code) => (
          <button
            key={code}
            aria-selected={value === code}
            className={`w-full ${item(value === code)}`}
            data-name-flag-option={code}
            role="option"
            type="button"
            onClick={() => onPick(code)}
          >
            <span className="w-6 shrink-0 text-center text-base leading-none">
              {regionFlag(code)}
            </span>
            <span className="min-w-0 flex-1 truncate">{regionName(code)}</span>
            <span className="text-xs text-default-400">{code}</span>
          </button>
        ))}
        {!list.length && (
          <p className="px-2 py-1.5 text-sm text-default-500">没有匹配的地区</p>
        )}
      </div>
    </div>
  );
}

/**
 * The node name input with 「☑ 🇹🇼▾」 on its left (plan 406): the checkbox turns
 * the flag on / off, the flag opens the picker (自动 first, common regions,
 * then the searchable full list). Used by 创建落地节点 and 节点国旗.
 */
export function NameFlagField({
  mode,
  auto,
  name,
  onModeChange,
  onNameChange,
  readOnly = false,
  label = "节点名称",
  placeholder,
  errorMessage,
  isInvalid,
}: {
  mode: string;
  auto?: string;
  name: string;
  onModeChange: (mode: string) => void;
  onNameChange?: (name: string) => void;
  readOnly?: boolean;
  label?: string;
  placeholder?: string;
  errorMessage?: string;
  isInvalid?: boolean;
}) {
  const [open, setOpen] = useState(false);
  // Re-ticking brings back the last choice (自动 the first time).
  const [last, setLast] = useState(
    mode === NAME_FLAG_OFF ? NAME_FLAG_AUTO : mode,
  );
  const on = mode !== NAME_FLAG_OFF;
  const code = on ? (mode === NAME_FLAG_AUTO ? auto || "" : mode) : "";
  const shown = nameFlagShown(mode, auto, name);
  const trimmed = name.trim();
  const hint = !on
    ? "不加国旗"
    : trimmed && startsWithFlag(trimmed)
      ? "名字已经以国旗开头，不会再加"
      : !code
        ? "这台服务器没有地区，自动不加国旗；可以点国旗手动选一个"
        : `链接和订阅里显示「${regionFlag(shown || code)} ${trimmed || "节点名称"}」${mode === NAME_FLAG_AUTO ? `（自动：服务器在${regionName(code)}）` : ""}`;
  const id = useId();
  const control = (
    <span
      className="flex h-11 shrink-0 items-center gap-1 rounded-xl border border-divider px-2"
      data-name-flag-control={on ? mode : NAME_FLAG_OFF}
    >
      <Checkbox
        aria-label="名字前加国旗"
        isSelected={on}
        onValueChange={(value) => {
          if (value) {
            onModeChange(last);
          } else {
            setLast(mode);
            setOpen(false);
            onModeChange(NAME_FLAG_OFF);
          }
        }}
      />
      <button
        aria-expanded={open}
        aria-label="选择国旗"
        className={`flex h-7 items-center gap-0.5 rounded-md px-1 ${on ? "hover:bg-default-100" : "cursor-not-allowed opacity-40 grayscale"}`}
        data-name-flag-button=""
        disabled={!on}
        title={on ? "选择国旗" : "勾选后才加国旗"}
        type="button"
        onClick={() => setOpen(!open)}
      >
        {code ? (
          <span className="text-base leading-none">{regionFlag(code)}</span>
        ) : (
          <Flag className="text-default-400" size={14} />
        )}
        <ChevronDown className="text-default-400" size={12} />
      </button>
    </span>
  );

  return (
    <div className="w-full space-y-1.5" data-name-flag-field="">
      <Label htmlFor={id}>{label}</Label>
      {/* The control sits left of the unchanged name input. */}
      <div className="flex items-center gap-2">
        {control}
        <div className="min-w-0 flex-1">
          <Input
            id={id}
            isInvalid={isInvalid}
            placeholder={placeholder}
            readOnly={readOnly}
            title={readOnly ? "这里只改国旗，名字不变" : undefined}
            value={name}
            variant="bordered"
            onChange={(event) => onNameChange?.(event.target.value)}
          />
        </div>
      </div>
      {isInvalid && errorMessage ? (
        <p className="text-xs text-danger">{errorMessage}</p>
      ) : null}
      {open && on && (
        <FlagPicker
          auto={auto}
          value={mode}
          onPick={(next) => {
            setLast(next);
            setOpen(false);
            onModeChange(next);
          }}
        />
      )}
      <p className="text-xs text-default-500" data-name-flag-hint="">
        {hint}
      </p>
    </div>
  );
}

/** 「节点国旗」: change the flag of an existing node (owner or admin). */
export function NodeFlagDialog({
  node,
  onClose,
  onSaved,
}: {
  node: LandingNode;
  onClose: () => void;
  onSaved: (node: LandingNode) => void;
}) {
  const initial = node.nameFlag || NAME_FLAG_OFF;
  const [mode, setMode] = useState(initial);
  const [saving, setSaving] = useState(false);
  const before = nameFlagShown(initial, node.nameFlagAuto, node.name);
  const after = nameFlagShown(mode, node.nameFlagAuto, node.name);
  const named = (code: string) =>
    code ? `${regionFlag(code)} ${node.name}` : node.name;
  const save = async () => {
    setSaving(true);
    try {
      const res = await setLandingNodeFlag(node.id, mode);

      if (res.code !== 0) {
        toast.error(res.msg || "保存失败");

        return;
      }
      toast.success("国旗已保存");
      onSaved(res.data);
      onClose();
    } catch {
      toast.error("保存失败，请重试");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal isOpen scrollBehavior="inside" onClose={onClose}>
      <ModalContent className="flvx-landing" data-node-flag-dialog="">
        <ModalHeader>节点国旗</ModalHeader>
        <ModalBody className="space-y-3">
          <NameFlagField
            readOnly
            auto={node.nameFlagAuto}
            mode={mode}
            name={node.name}
            onModeChange={setMode}
          />
          {before !== after && (
            <p className="text-xs text-warning-600 dark:text-warning-400">
              保存后，直连链接、经这个节点的转发链接和订阅里的名字会从「
              {named(before)}」变成「{named(after)}」；Clash
              等客户端可能要重新选一次节点。
            </p>
          )}
        </ModalBody>
        <ModalFooter>
          <Button color="danger" variant="flat" onPress={onClose}>
            取消
          </Button>
          <Button
            color="success"
            isDisabled={mode === initial}
            isLoading={saving}
            variant="flat"
            onPress={() => void save()}
          >
            保存
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
