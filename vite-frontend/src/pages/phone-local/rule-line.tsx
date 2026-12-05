import type { WarmPoolState } from "@/pages/tunnel/warm-pool-tag";

import { WarmPoolTag } from "@/pages/tunnel/warm-pool-tag";
import {
  mergePhoneWarm,
  type PhoneLocalForwardView,
} from "@/utils/phone-local";

// Plan 396: a forward row inside the App with 手机本地 on — the plan 395 tag
// with the phone hop first (「📱 预热 −N ms ▾」), and 「手机端口 xxxx」 only when
// the phone port differs from the entry port. Same line / size as the
// rules-page 预热 line (layout B).
export function PhoneLocalRuleLine({
  phone,
  server,
  className = "",
}: {
  phone: PhoneLocalForwardView;
  server?: WarmPoolState | null;
  className?: string;
}) {
  const state = phone.view ? mergePhoneWarm(server, phone.view) : server;

  if (!state && !phone.remapped) return null;

  return (
    <div
      className={`mt-1 flex min-w-0 max-w-full flex-wrap items-center gap-1 ${className}`}
      data-phone-local-line={phone.forwardId}
      data-warm-pool-placement="rule-line"
    >
      {state ? (
        <WarmPoolTag phone={!!phone.view} size="pick" state={state} />
      ) : null}
      {phone.remapped ? (
        <span
          className="whitespace-nowrap rounded-lg bg-default-100 px-2 py-px text-[11px] font-medium leading-[17px] text-default-600 dark:bg-default-100/40 dark:text-default-500"
          data-phone-port={phone.localPort}
          title={`入口端口 ${phone.entryPort} 在手机上已被占用，手机本地用 ${phone.localPort}`}
        >
          手机端口 {phone.localPort}
        </span>
      ) : null}
    </div>
  );
}
