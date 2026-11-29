import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { ChevronDown, ChevronRight, QrCode, Rss } from "lucide-react";
import toast from "react-hot-toast";

import { copyToClipboard } from "./link-card";

import { OfflineQRCode } from "@/components/qr-code";
import {
  SubItem,
  SubListData,
  maskedSubLink,
  subLinkURL,
} from "@/api/sub-link";
import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Dropdown,
  DropdownItem,
  DropdownMenu,
  DropdownTrigger,
} from "@/shadcn-bridge/heroui/dropdown";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";

// Plan 339 (item 12): steer people to subscriptions instead of single links.
// Wording: a subscription holds the nodes picked in it (new panel nodes are
// NOT added by themselves), but a pick always renders the node's current
// address / entry — so the bar promises 「换 IP / 换入口后更新订阅就同步」.
// One bar under the 我的节点 title (users and admin 只看我的): the viewer's
// subscription → 复制订阅 + 二维码 (several → a small picker, default = the
// one a client pulled last); none → 「创建订阅 ›」 to the 订阅 page. After the
// first copy the bar keeps only the sub name + buttons (the 「推荐」 sentence
// has done its job), remembered per browser and account. Reuses /sub/list
// and the 订阅 page QR dialog; no backend change.

const COPIED_KEY = "flvx_mytree_sub_copied";

function readCopied(uid: number) {
  try {
    return localStorage.getItem(`${COPIED_KEY}.${uid}`) === "1";
  } catch {
    return false;
  }
}

/** The sub a client pulled last (else the first one). */
export function defaultSub(subs: SubItem[]): SubItem | undefined {
  return subs.reduce<SubItem | undefined>(
    (best, sub) =>
      !best || (sub.lastPullAt || 0) > (best.lastPullAt || 0) ? sub : best,
    undefined,
  );
}

export function SubBar({
  data,
  h5,
  userId,
}: {
  data: SubListData | null;
  h5: boolean;
  userId: number;
}) {
  const navigate = useNavigate();
  const [picked, setPicked] = useState(0);
  const [qr, setQR] = useState<SubItem | null>(null);
  const [copied, setCopied] = useState(() => readCopied(userId));

  if (!data || data.enabled === false) return null;
  const subs = data.subs || [];
  const sub = subs.find((item) => item.id === picked) || defaultSub(subs);
  const copy = async () => {
    if (!sub) return;
    if (await copyToClipboard(subLinkURL(sub.token))) {
      toast.success("订阅链接已复制");
      try {
        localStorage.setItem(`${COPIED_KEY}.${userId}`, "1");
      } catch {
        // ignore
      }
      setCopied(true);
    } else toast.error("复制失败，请点「二维码」后长按链接手动复制");
  };
  const icon = (
    <Rss
      aria-hidden
      className="h-4 w-4 shrink-0 text-emerald-700 dark:text-emerald-300"
    />
  );

  if (!sub)
    return (
      <div className="flvx-mytree-subbar" data-mytree-subbar="none">
        {icon}
        <p className="min-w-0 flex-1 truncate text-sm">
          <span className="font-semibold">推荐用订阅</span>
          <span className="text-default-600">
            {h5
              ? "，多节点一键导入"
              : "：多个节点一个链接导入，节点换 IP / 换入口后客户端更新订阅就同步"}
          </span>
        </p>
        <Button
          className="h-7 min-h-7 shrink-0 px-2.5 text-xs font-semibold"
          color="success"
          data-mytree-subbar-create=""
          size="sm"
          variant="flat"
          onPress={() => navigate("/sub")}
        >
          创建订阅
          <ChevronRight aria-hidden className="-mr-1 h-3.5 w-3.5" />
        </Button>
      </div>
    );

  const picker =
    subs.length > 1 ? (
      <Dropdown placement="bottom-start">
        <DropdownTrigger>
          <button
            aria-label={`选择订阅（共 ${subs.length} 条）`}
            className="inline-flex min-w-0 max-w-full items-center gap-0.5 rounded-full bg-emerald-600/10 px-2 text-xs font-semibold leading-[22px] text-emerald-800 hover:bg-emerald-600/20 dark:bg-emerald-400/15 dark:text-emerald-200"
            data-mytree-subbar-pick=""
            title={`共 ${subs.length} 条订阅，点选另一条`}
            type="button"
          >
            <span className="min-w-0 truncate">{sub.name}</span>
            <ChevronDown aria-hidden className="h-3 w-3 shrink-0" />
          </button>
        </DropdownTrigger>
        <DropdownMenu aria-label="订阅">
          {subs.map((item) => (
            <DropdownItem
              key={item.id}
              className={item.id === sub.id ? "font-semibold" : ""}
              onPress={() => setPicked(item.id)}
            >
              {item.name}
              <span className="ml-2 text-xs text-default-500">
                {item.counts.total} 个节点
              </span>
            </DropdownItem>
          ))}
        </DropdownMenu>
      </Dropdown>
    ) : (
      <span className="min-w-0 truncate text-xs font-semibold text-emerald-800 dark:text-emerald-200">
        {sub.name}
      </span>
    );

  return (
    <div
      className="flvx-mytree-subbar"
      data-mytree-subbar={copied ? "compact" : "full"}
    >
      {icon}
      <div className="flex min-w-0 flex-1 items-center gap-1.5">
        {!copied && (
          <p
            className={`min-w-0 truncate text-sm ${h5 ? "shrink-0" : "shrink"}`}
          >
            <span className="font-semibold">推荐用订阅</span>
            {!h5 && (
              <span className="text-default-600">
                ：多个节点一个链接导入，换 IP / 换入口后更新订阅就同步
              </span>
            )}
          </p>
        )}
        {copied && (
          <span className="shrink-0 text-sm font-semibold">我的订阅</span>
        )}
        <span className="flex min-w-0 shrink-[2]">{picker}</span>
      </div>
      <span className="inline-flex shrink-0 items-stretch">
        <Button
          className="h-7 min-h-7 rounded-r-none px-2.5 text-xs font-semibold"
          color="success"
          data-mytree-subbar-copy=""
          size="sm"
          variant="solid"
          onPress={() => void copy()}
        >
          复制订阅
        </Button>
        <Button
          isIconOnly
          aria-label={`订阅二维码：${sub.name}`}
          className="h-7 min-h-7 w-8 min-w-8 rounded-l-none border-l border-white/30"
          color="success"
          data-mytree-subbar-qr=""
          size="sm"
          title="二维码"
          variant="solid"
          onPress={() => setQR(sub)}
        >
          <QrCode aria-hidden size={15} />
        </Button>
      </span>
      <Modal isOpen={!!qr} size="sm" onOpenChange={(o) => !o && setQR(null)}>
        <ModalContent>
          <ModalHeader>{qr?.name} · 二维码</ModalHeader>
          <ModalBody>
            {qr && (
              <div className="flex flex-col items-center gap-2">
                <OfflineQRCode value={subLinkURL(qr.token)} />
                <p className="break-all text-center font-mono text-xs text-default-500">
                  {maskedSubLink(qr.token)}
                </p>
                <p className="text-center text-xs text-default-500">
                  用手机客户端扫码导入（Shadowrocket、Clash、sing-box、v2rayNG、Surge、Loon、Quantumult
                  X 都能识别）；节点换 IP / 换入口后，客户端更新订阅就会同步
                </p>
              </div>
            )}
          </ModalBody>
          <ModalFooter>
            <Button color="danger" variant="flat" onPress={() => setQR(null)}>
              关闭
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
    </div>
  );
}
