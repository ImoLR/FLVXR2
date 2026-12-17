// Plan 422: a VLESS Reality connection first fetches the camouflage site's
// handshake through the node's own guard; those bytes are real traffic and
// are counted into every total. This ⓘ says how much of a total is
// handshake — rendered only when there is any (no Reality / no handshake =
// nothing, so SS2022 / AnyTLS / mieru items never get it).
import { HelpTip } from "@/components/help-tip";
import { cn } from "@/lib/utils";

/** B / KB / MB / GB, 2 decimals (same units as 已用流量). */
export function formatHandshakeBytes(value: number): string {
  if (!value || value <= 0) return "0 B";
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(2)} KB`;
  if (value < 1024 * 1024 * 1024)
    return `${(value / (1024 * 1024)).toFixed(2)} MB`;

  return `${(value / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function hasHandshake(up?: number, down?: number): boolean {
  return Math.max(0, up ?? 0) + Math.max(0, down ?? 0) > 0;
}

export function RealityHandshakeTip({
  up,
  down,
  className,
}: {
  /** Handshake part of the upload (↑ / inFlow / billedIn). */
  up?: number;
  /** Handshake part of the download (↓ / outFlow / billedOut). */
  down?: number;
  className?: string;
}) {
  if (!hasHandshake(up, down)) return null;

  return (
    <HelpTip className={cn("-my-1 ml-1", className)} label="Reality 握手">
      <div className="space-y-1.5">
        <p>
          其中 Reality 握手 ↑{formatHandshakeBytes(Math.max(0, up ?? 0))} ↓
          {formatHandshakeBytes(Math.max(0, down ?? 0))}（已计入）
        </p>
        <p className="text-default-500">
          每条 Reality 连接会先向伪装站取一次握手，这部分也是实际流量。
        </p>
      </div>
    </HelpTip>
  );
}
