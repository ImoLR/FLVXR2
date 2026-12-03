// Plan 378 设置 → 公开探针页 → 探针分组 「机器排序」: the members of one group
// in their probe order — drag the ⋮⋮ handle (mouse / touch) or tap ↑ ↓.
// Probe only: the 节点 page group tabs keep their own order. Changes stay
// local until 「保存探针设置」.
import {
  DndContext,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  closestCenter,
  type DragEndEvent,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";

import { regionFlag } from "@/utils/region";

export interface OrderNode {
  id: number;
  name: string;
  region: string;
  hidden: boolean;
}

/** Members in probe order: the stored order first, then the rest in the
 *  default (node list) order; only machines the list knows. */
export function effectiveOrder(
  members: number[],
  order: number[] | undefined,
  all: OrderNode[],
): number[] {
  const inGroup = new Set(members);
  const out: number[] = [];
  const seen = new Set<number>();

  const known = new Set(all.map((n) => n.id));

  for (const id of order ?? []) {
    if (inGroup.has(id) && known.has(id) && !seen.has(id)) {
      seen.add(id);
      out.push(id);
    }
  }
  for (const n of all) {
    if (inGroup.has(n.id) && !seen.has(n.id)) {
      seen.add(n.id);
      out.push(n.id);
    }
  }
  // Members the list does not know (e.g. a 救命版 machine that is the same
  // machine as an FLVX node, so never shown on its own) are left out.

  return out;
}

const STEP =
  "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-500/10 text-sm font-semibold text-default-600 hover:bg-slate-500/20 disabled:pointer-events-none disabled:opacity-30 dark:bg-slate-400/15";

function Row({
  id,
  index,
  count,
  node,
  onStep,
}: {
  id: number;
  index: number;
  count: number;
  node?: OrderNode;
  onStep: (from: number, to: number) => void;
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id });
  const name = node?.name ?? `#${id}`;

  return (
    <div
      ref={setNodeRef}
      className={`flex items-center gap-2 rounded-xl border border-divider bg-content1 py-1.5 pl-1.5 pr-2 ${isDragging ? "relative z-10 shadow-lg ring-2 ring-teal-500/60" : ""}`}
      data-order-row={name}
      style={{
        transform: CSS.Translate.toString(transform),
        transition,
      }}
    >
      <button
        ref={setActivatorNodeRef}
        data-drag-handle
        aria-label={`拖动 ${name}`}
        className="flex h-8 w-7 shrink-0 cursor-grab touch-none items-center justify-center rounded-md text-default-400 hover:bg-slate-500/10 active:cursor-grabbing"
        type="button"
        {...attributes}
        {...listeners}
      >
        <svg
          aria-hidden
          className="h-4 w-4"
          fill="currentColor"
          viewBox="0 0 16 16"
        >
          <circle cx="5.5" cy="3.5" r="1.3" />
          <circle cx="10.5" cy="3.5" r="1.3" />
          <circle cx="5.5" cy="8" r="1.3" />
          <circle cx="10.5" cy="8" r="1.3" />
          <circle cx="5.5" cy="12.5" r="1.3" />
          <circle cx="10.5" cy="12.5" r="1.3" />
        </svg>
      </button>
      <span className="w-5 shrink-0 text-center text-xs tabular-nums text-default-400">
        {index + 1}
      </span>
      <span
        className={`flex min-w-0 flex-1 items-center gap-1.5 text-sm ${node?.hidden ? "opacity-50" : ""}`}
      >
        {node && regionFlag(node.region) && (
          <span className="shrink-0">{regionFlag(node.region)}</span>
        )}
        <span className="truncate">{name}</span>
        {node?.hidden && (
          <span className="shrink-0 text-[11px] text-default-400">已隐藏</span>
        )}
      </span>
      <button
        aria-label={`上移 ${name}`}
        className={STEP}
        disabled={index === 0}
        type="button"
        onClick={() => onStep(index, index - 1)}
      >
        ↑
      </button>
      <button
        aria-label={`下移 ${name}`}
        className={STEP}
        disabled={index === count - 1}
        type="button"
        onClick={() => onStep(index, index + 1)}
      >
        ↓
      </button>
    </div>
  );
}

export function ProbeGroupOrderList({
  members,
  order,
  nodes,
  onOrder,
}: {
  members: number[];
  order?: number[];
  nodes: OrderNode[];
  onOrder: (next: number[]) => void;
}) {
  const list = effectiveOrder(members, order, nodes);
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 4 } }),
    // The handle is touch-action: none, so a short press is enough and the
    // page still scrolls everywhere else.
    useSensor(TouchSensor, {
      activationConstraint: { delay: 120, tolerance: 6 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );
  const move = (from: number, to: number) => {
    if (to < 0 || to >= list.length || from === to) return;
    onOrder(arrayMove(list, from, to));
  };
  const onDragEnd = (e: DragEndEvent) => {
    if (!e.over || e.active.id === e.over.id) return;
    move(list.indexOf(Number(e.active.id)), list.indexOf(Number(e.over.id)));
  };

  if (list.length === 0)
    return (
      <div className="px-3 py-2 text-xs text-default-400">
        这个分组还没有服务器
      </div>
    );

  return (
    <DndContext
      collisionDetection={closestCenter}
      sensors={sensors}
      onDragEnd={onDragEnd}
    >
      <SortableContext items={list} strategy={verticalListSortingStrategy}>
        <div data-order-list className="flex flex-col gap-1.5">
          {list.map((id, i) => (
            <Row
              key={id}
              count={list.length}
              id={id}
              index={i}
              node={byId.get(id)}
              onStep={move}
            />
          ))}
        </div>
      </SortableContext>
    </DndContext>
  );
}
