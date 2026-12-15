// Plan 417 「TG 面板」: one small header button 「全屏」 for Telegram's desktop
// apps (tdesktop / macOS / Web / Unigram, Bot API 8.0+). Phones only
// expand; browsers never render it.

import { useEffect, useState } from "react";

import { Button } from "@/shadcn-bridge/heroui/button";
import { canTelegramFullscreen, tgApp } from "@/utils/tg-webapp";

export function TelegramFullscreenButton({
  className,
}: {
  className?: string;
}) {
  const app = tgApp();
  const available = canTelegramFullscreen(app);
  const [full, setFull] = useState(!!app?.isFullscreen);

  useEffect(() => {
    if (!available || !app) return;
    const onChange = () => setFull(!!app.isFullscreen);

    app.onEvent("fullscreenChanged", onChange);

    return () => app.offEvent("fullscreenChanged", onChange);
  }, [available, app]);

  if (!available || !app) return null;

  return (
    <Button
      data-tg-fullscreen
      className={className}
      size="sm"
      variant="light"
      onPress={() => {
        try {
          if (full) app.exitFullscreen?.();
          else app.requestFullscreen?.();
        } catch {
          /* fullscreenFailed */
        }
      }}
    >
      {full ? "退出全屏" : "全屏"}
    </Button>
  );
}
