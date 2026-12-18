// Plan 435: card shells shared by the Telegram Mini App pages — the
// 线路状态 section card (plan 427 B + 428: muted outer card, centred
// one-step-bigger pill title + ⓘ) that 我的状态 now uses for 入口服务器 /
// 落地服务器 too, and the small tiles of the 我的状态 top rows (主页
// MetricCard look). Separate from tg-ui.tsx so the account picker
// (telegram-gate) does not pull in HelpTip.

import type { ReactNode } from "react";

import { HelpTip } from "@/components/help-tip";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import {
  CARD_CLASS,
  TitlePill,
  type DataAttrs,
  type TgTone,
} from "@/components/tg/tg-ui";

/** Plan 427 B + 428: a section card on the muted outer surface with its
 *  title centred (one-step-bigger pill + ⓘ). Used by 线路状态 (线路 / 我的节点
 *  / 服务器) and, plan 435, by 我的状态 (入口服务器 / 落地服务器). The body
 *  (inner cards) is the caller's. */
export function TgSectionCard({
  section,
  tone,
  icon,
  title,
  tip,
  children,
  ...rest
}: {
  /** data-tg-section (lines / nodes / servers / entries / landings) */
  section: string;
  tone: TgTone;
  icon: ReactNode;
  title: string;
  tip: ReactNode;
  children: ReactNode;
} & DataAttrs) {
  return (
    <Card className={CARD_CLASS} data-tg-section={section} {...rest}>
      <CardBody className="p-3">
        <div
          className="flex items-center justify-center gap-1"
          data-tg-section-title=""
        >
          <TitlePill icon={icon} size="lg" tone={tone}>
            {title}
          </TitlePill>
          <HelpTip label={title}>{tip}</HelpTip>
        </div>
        {children}
      </CardBody>
    </Card>
  );
}

/** Plan 435: a small tile of the 我的状态 top rows — the 主页 MetricCard
 *  look (same card, p-3); fills its grid cell so the two tiles of a row are
 *  equally tall. */
export function Tile({
  name,
  children,
}: {
  name: string;
  children: ReactNode;
}) {
  return (
    <Card className={`${CARD_CLASS} h-full`} data-tg-status-card={name}>
      <CardBody className="flex h-full min-w-0 flex-col p-3">
        {children}
      </CardBody>
    </Card>
  );
}

/** Plan 435: a tile's title row — small grey title (+ ⓘ) on the left, the
 *  corner (icon tile or a round button) on the right, like MetricCard. */
export function TileHead({
  title,
  tip,
  corner,
}: {
  title: string;
  tip?: ReactNode;
  corner?: ReactNode;
}) {
  return (
    <div className="flex min-h-8 items-center gap-0.5">
      <span className="min-w-0 truncate text-sm text-default-600">{title}</span>
      {tip ? <HelpTip label={title}>{tip}</HelpTip> : null}
      <span className="flex-1" />
      {corner}
    </div>
  );
}
