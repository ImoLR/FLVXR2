// Plan 417: 「TG 面板（Mini App）」 section at the end of the Telegram card —
// the master switch, the panel address the Mini App opens, the Telegram sync
// state and 「发送通知」. Off by default; off = the bot as before.

import type { TgBotView } from "@/api/tgbot";

import { useEffect, useState } from "react";
import toast from "react-hot-toast";

import { saveTgWebApp } from "@/api/tgbot";
import { HelpTip } from "@/components/help-tip";
import { TgBroadcastDialog } from "@/components/tg/tg-broadcast-dialog";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Switch } from "@/shadcn-bridge/heroui/switch";

const defaultURL = () => `${window.location.origin}/?tgapp=1`;

export function TgWebAppSection({
  view,
  onSaved,
}: {
  view: TgBotView | null;
  onSaved: (v: TgBotView) => void;
}) {
  const wa = view?.webApp;
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [broadcastOpen, setBroadcastOpen] = useState(false);

  useEffect(() => {
    setUrl(wa?.url || defaultURL());
  }, [wa?.url]);

  const tokenSet = view?.tokenSet ?? false;
  const enabled = wa?.enabled ?? false;
  const urlDirty = (wa?.url || defaultURL()) !== url.trim();

  const save = async (on: boolean) => {
    setBusy(true);
    try {
      const res = await saveTgWebApp({ enabled: on, url: url.trim() });

      if (res.code !== 0 || !res.data) {
        toast.error(res.msg || "保存失败");

        return;
      }
      onSaved(res.data);
      const s = res.data.webApp;

      if (s?.syncError) toast.error(s.syncError + "（会自动重试）");
      else toast.success(on ? "TG 面板已打开" : "TG 面板已关闭");
    } catch {
      toast.error("网络错误，请重试");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section data-tg-webapp-section className="space-y-3">
      <div className="flex items-center justify-between gap-4">
        <div className="flex flex-col">
          <span className="flex items-center text-sm font-semibold text-gray-700 dark:text-gray-300">
            TG 面板（Mini App）
            <HelpTip className="-my-1 ml-1" label="TG 面板">
              <div className="space-y-1.5">
                <p>
                  打开后，机器人私聊里出现「打开面板」按钮，用户在 Telegram
                  里直接用面板，按 Telegram 身份自动登录。
                </p>
                <p>
                  用户要先绑定：用户页每个用户的「TG」按钮生成绑定链接发给他，他在
                  Telegram 里按「开始」就好。
                </p>
                <p>
                  绑定的用户可以发 /me 看流量和到期、/sub
                  拿订阅链接；直接发给机器人的消息会转到上面绑定的聊天，在
                  Telegram 里「回复」那条消息就能回给他。
                </p>
                <p>关闭后机器人恢复成现在的样子（菜单按钮和命令一起撤掉）。</p>
              </div>
            </HelpTip>
          </span>
          <span className="text-xs text-gray-400 dark:text-gray-500">
            {!tokenSet
              ? "先在上面设置 bot token"
              : enabled
                ? wa?.synced
                  ? "已打开：Telegram 菜单按钮「打开面板」已设置"
                  : `已打开，Telegram 还没设置好${wa?.syncError ? `：${wa.syncError}` : ""}（会自动重试）`
                : "关闭（默认）"}
          </span>
        </div>
        <Switch
          aria-label="TG 面板"
          color="primary"
          isDisabled={!tokenSet || busy}
          isSelected={enabled}
          size="sm"
          onValueChange={(on) => void save(on)}
        />
      </div>
      <div className="flex items-end gap-2">
        <Input
          className="flex-1"
          description="Mini App 打开的面板网址，要 https（默认用现在这个网址）"
          isDisabled={!tokenSet || busy}
          label="面板网址"
          placeholder="https://panel.example.com/?tgapp=1"
          value={url}
          onChange={(e) => setUrl(e.target.value)}
        />
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        {urlDirty && enabled ? (
          <Button
            color="success"
            isLoading={busy}
            size="sm"
            variant="flat"
            onPress={() => void save(true)}
          >
            保存网址
          </Button>
        ) : null}
        <Button
          data-tg-broadcast-open
          color="primary"
          isDisabled={!enabled}
          size="sm"
          variant="flat"
          onPress={() => setBroadcastOpen(true)}
        >
          发送通知
        </Button>
      </div>
      <TgBroadcastDialog
        isOpen={broadcastOpen}
        onClose={() => setBroadcastOpen(false)}
      />
    </section>
  );
}
