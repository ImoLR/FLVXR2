import * as React from "react";
import { CheckIcon, ChevronDownIcon } from "lucide-react";

import { FieldContainer, extractText, type FieldMetaProps } from "./shared";

import { Checkbox as BaseCheckbox } from "@/components/ui/checkbox";
import { cn } from "@/lib/utils";

type SelectionMode = "single" | "multiple";

type SelectionValue = Iterable<React.Key> | Set<React.Key> | Array<React.Key>;

interface OptionItem {
  disabled?: boolean;
  key: string;
  label: string;
  description?: React.ReactNode;
  endContent?: React.ReactNode;
  latency?: Array<{ latencyMs: number; status: "ok" | "timeout"; entryName?: string }>;
  section?: string;
  sectionDescription?: string;
  sectionTooltip?: string;
}

interface ClassNameMap {
  base?: string;
  trigger?: string;
  [key: string]: string | undefined;
}

export interface SelectProps<T = unknown> extends FieldMetaProps {
  "aria-label"?: string;
  children?: React.ReactNode | ((item: T) => React.ReactNode);
  className?: string;
  classNames?: ClassNameMap;
  disabledKeys?: SelectionValue;
  isDisabled?: boolean;
  items?: Iterable<T>;
  onChange?: (event: React.ChangeEvent<HTMLSelectElement>) => void;
  onClick?: (event: React.MouseEvent<HTMLSelectElement>) => void;
  onSelectionChange?: (keys: Set<React.Key>) => void;
  placeholder?: string;
  selectedKeys?: SelectionValue;
  selectionMode?: SelectionMode;
  size?: "sm" | "md" | "lg";
  variant?: string;
  dropdownPlacement?: "bottom" | "top";
  isSearchable?: boolean;
  searchPlaceholder?: string;
  listboxVariant?: "grouped";
  // Plan 350 (grouped list only, opt-in): while options sit below the visible part of the list, a
  // bottom fade with this text (e.g. 「下面还有 3 个入口 ↓」) so nobody misses them. Other pickers
  // pass nothing and look as before.
  moreHint?: (count: number) => React.ReactNode;
  // Decoration drawn over the trigger (plan 146 onboarding ring). When set (even to null) the native
  // select gets a `relative` wrapper so the overlay can hug its border.
  triggerOverlay?: React.ReactNode;
}

export interface SelectItemProps {
  children?: React.ReactNode;
  description?: React.ReactNode;
  endContent?: React.ReactNode;
  latency?: Array<{ latencyMs: number; status: "ok" | "timeout"; entryName?: string }>;
  textValue?: string;
}

function OptionLatency({ entries, muted = false }: { entries?: SelectItemProps["latency"]; muted?: boolean }) {
  if (!entries?.length) return null;

  return (
    <span className={cn("inline-flex max-w-[55%] shrink-0 flex-wrap items-center justify-end gap-x-1 text-xs font-normal tabular-nums", muted ? "text-default-500" : "text-foreground")}>
      {entries.map((entry, index) => (
        <React.Fragment key={index}>
          {index > 0 && <span className="text-default-400">/</span>}
          <span className="inline-flex items-center gap-1 whitespace-nowrap" title={entry.entryName}>
            {entry.status === "timeout" ? (
              <span className="text-default-400">○ 超时</span>
            ) : (
              <>
                <span aria-hidden="true" className={entry.latencyMs <= 80 ? "text-success-600 dark:text-success-400" : entry.latencyMs <= 180 ? "text-warning-600 dark:text-warning-400" : "text-danger-600 dark:text-danger-400"}>●</span>
                <span>{entry.latencyMs < 1 ? "<1" : Math.round(entry.latencyMs)}ms</span>
              </>
            )}
          </span>
        </React.Fragment>
      ))}
    </span>
  );
}

export function SelectItem(_props: SelectItemProps) {
  return null;
}

SelectItem.displayName = "HeroSelectItem";

export interface SelectSectionProps {
  title: string;
  description?: string;
  tooltip?: string;
  children?: React.ReactNode;
}

export function SelectSection(_props: SelectSectionProps) {
  return null;
}

SelectSection.displayName = "HeroSelectSection";

function toSet(value?: SelectionValue) {
  if (!value) {
    return new Set<string>();
  }

  return new Set(Array.from(value).map((item) => String(item)));
}

function flattenOptionsFromNode(
  node: React.ReactNode,
  options: OptionItem[],
  section?: SelectSectionProps,
) {
  React.Children.forEach(node, (child, index) => {
    if (child === null || child === undefined || typeof child === "boolean") {
      return;
    }
    if (Array.isArray(child)) {
      flattenOptionsFromNode(child, options, section);

      return;
    }
    if (React.isValidElement(child)) {
      if (child.type === React.Fragment) {
        flattenOptionsFromNode(child.props.children, options, section);

        return;
      }

      if (child.type === SelectSection) {
        const props = child.props as SelectSectionProps;

        flattenOptionsFromNode(props.children, options, props);

        return;
      }

      if (child.type === SelectItem) {
        const key = child.key ? String(child.key) : String(index);
        const props = child.props as SelectItemProps;

        options.push({
          key,
          section: section?.title,
          sectionDescription: section?.description,
          sectionTooltip: section?.tooltip,
          label: props.textValue ?? extractText(props.children) ?? key,
          description: props.description,
          endContent: props.endContent,
          latency: props.latency,
        });

        return;
      }
    }
  });
}

function getOptions<T>(
  children: React.ReactNode | ((item: T) => React.ReactNode) | undefined,
  items: Iterable<T> | undefined,
) {
  const options: OptionItem[] = [];

  if (typeof children === "function" && items) {
    Array.from(items).forEach((item, index) => {
      const rendered = children(item);

      if (React.isValidElement(rendered) && rendered.type === SelectItem) {
        const key = rendered.key ? String(rendered.key) : String(index);
        const props = rendered.props as SelectItemProps;

        options.push({
          key,
          label: props.textValue ?? extractText(props.children) ?? key,
          description: props.description,
          endContent: props.endContent,
          latency: props.latency,
        });
      }
    });

    return options;
  }

  if (typeof children !== "function") {
    flattenOptionsFromNode(children, options);
  }

  return options;
}

function sizeClass(size: SelectProps["size"]) {
  if (size === "sm") {
    return "h-8 text-xs";
  }
  if (size === "lg") {
    return "h-10 text-base";
  }

  return "h-9 text-sm";
}

function textSizeClass(size: SelectProps["size"]) {
  if (size === "sm") {
    return "text-xs";
  }
  if (size === "lg") {
    return "text-base";
  }

  return "text-sm";
}

/**
 * Plan 323: the vertical band (viewport ∩ `from` and every clipping ancestor of it) that content
 * positioned inside `from` can actually show. A fixed-position box ends the chain (nothing above
 * it clips its content). `null` = the viewport.
 */
function visibleBand(from: HTMLElement | null) {
  let top = 0;
  let bottom = window.innerHeight;

  for (
    let node = from;
    node && node !== document.body && node !== document.documentElement;
    node = node.parentElement
  ) {
    const style = window.getComputedStyle(node);

    if (style.overflowY !== "visible") {
      const box = node.getBoundingClientRect();

      top = Math.max(top, box.top + node.clientTop);
      bottom = Math.min(bottom, box.top + node.clientTop + node.clientHeight);
    }
    if (style.position === "fixed") break;
  }

  return { top, bottom };
}

/** The box a `position: fixed` element inside `el` is placed in (null = the viewport). */
function fixedContainingBlock(el: HTMLElement) {
  for (
    let node = el.parentElement;
    node && node !== document.body && node !== document.documentElement;
    node = node.parentElement
  ) {
    const s = window.getComputedStyle(node);

    if (
      s.transform !== "none" ||
      s.translate !== "none" ||
      s.scale !== "none" ||
      s.rotate !== "none" ||
      s.perspective !== "none" ||
      s.filter !== "none" ||
      s.backdropFilter !== "none" ||
      /paint|layout|strict|content/.test(s.contain) ||
      /transform|perspective|filter/.test(s.willChange) ||
      (s.containerType && s.containerType !== "normal")
    )
      return node;
  }

  return null;
}

function focusGroupedOption(
  listbox: HTMLDivElement | null,
  option?: HTMLButtonElement | null,
) {
  if (!listbox || !option) return;
  option.focus({ preventScroll: true });
  const heading = option.closest('[role="group"]')?.firstElementChild;
  const headingHeight = heading?.getBoundingClientRect().height ?? 0;
  const bounds = listbox.getBoundingClientRect();
  const row = option.getBoundingClientRect();

  if (row.top < bounds.top + headingHeight) {
    listbox.scrollTop += row.top - bounds.top - headingHeight;
  } else if (row.bottom > bounds.bottom) {
    listbox.scrollTop += row.bottom - bounds.bottom;
  }
}

export function Select<T>({
  children,
  className,
  classNames,
  description,
  disabledKeys,
  errorMessage,
  isDisabled,
  isInvalid,
  isRequired,
  items,
  label,
  onChange,
  onClick,
  onSelectionChange,
  placeholder,
  selectedKeys,
  selectionMode = "single",
  size,
  dropdownPlacement = "bottom",
  isSearchable = false,
  searchPlaceholder = "搜索…",
  listboxVariant,
  moreHint,
  triggerOverlay,
  "aria-label": ariaLabel,
}: SelectProps<T>) {
  const isGrouped = listboxVariant === "grouped" && selectionMode === "single";
  const showSearch = isSearchable && !isGrouped;
  const generatedId = React.useId();
  const options = React.useMemo(
    () => getOptions(children, items),
    [children, items],
  );
  const containerRef = React.useRef<HTMLDivElement | null>(null);
  const listboxRef = React.useRef<HTMLDivElement | null>(null);
  const [isExpanded, setIsExpanded] = React.useState(false);
  const [search, setSearch] = React.useState("");
  const searchRef = React.useRef<HTMLInputElement | null>(null);
  const triggerRef = React.useRef<HTMLButtonElement | null>(null);
  const groupedFocusLast = React.useRef(false);
  // Plan 323: the grouped listbox opened on the other side of the trigger (more room there).
  const [groupedFlipped, setGroupedFlipped] = React.useState(false);
  // Plan 350: options (partly) below the visible part of the grouped list (moreHint only).
  const [moreBelow, setMoreBelow] = React.useState(0);
  const countMoreBelow = React.useCallback(() => {
    const listbox = listboxRef.current;

    if (!moreHint || !listbox) return;
    const bottom = listbox.getBoundingClientRect().bottom;
    let below = 0;

    listbox.querySelectorAll('[role="option"]').forEach((option) => {
      if (option.getBoundingClientRect().bottom > bottom + 1) below += 1;
    });
    setMoreBelow(below);
  }, [moreHint]);
  const visibleOptions = React.useMemo(() => {
    const keyword = search.trim().toLocaleLowerCase();

    return keyword
      ? options.filter((option) =>
          `${option.section || ""} ${option.label}`
            .toLocaleLowerCase()
            .includes(keyword),
        )
      : options;
  }, [options, search]);

  React.useEffect(() => {
    if (isExpanded && showSearch) searchRef.current?.focus();
    if (!isExpanded) setSearch("");
  }, [isExpanded, showSearch]);
  React.useLayoutEffect(() => {
    if (!isExpanded || !isGrouped) {
      setGroupedFlipped(false);

      return;
    }
    const resizeListbox = () => {
      const trigger = triggerRef.current;
      const listbox = listboxRef.current;
      const container = containerRef.current;

      if (!trigger || !listbox || !container) return;
      const scrollTop = listbox.scrollTop;

      // back to the CSS layout (absolute under the trigger, or in flow) to measure it
      Object.assign(listbox.style, {
        position: "",
        margin: "",
        top: "",
        bottom: "",
        left: "",
        width: "",
      });
      // an in-flow list (classNames.listbox "static", landing pickers) has nothing to place
      if (window.getComputedStyle(listbox).position !== "absolute") return;
      const bounds = trigger.getBoundingClientRect();
      // Plan 323: inside a dialog the list is pinned with `position: fixed` where the CSS put it
      // (same left / width), so the dialog's scrolling body — which ends above the footer — no
      // longer clips it; it may cover the footer like any dropdown. Elsewhere it stays absolute.
      // Either way the room is measured to the clip that really applies, not to the dialog box.
      const inDialog = !!container.closest('[role="dialog"]');

      if (inDialog) {
        const own = visibleBand(container.parentElement);

        // the trigger was scrolled out of sight → close instead of floating over the header
        if (bounds.bottom <= own.top || bounds.top >= own.bottom) {
          setIsExpanded(false);

          return;
        }
      }
      const band = inDialog
        ? visibleBand(fixedContainingBlock(container))
        : visibleBand(container.parentElement);
      const below = band.bottom - bounds.bottom - 8;
      const above = bounds.top - band.top - 8;
      const cap = Math.min(window.innerHeight * 0.6, 384);
      const needed = Math.min(
        cap,
        listbox.scrollHeight + listbox.offsetHeight - listbox.clientHeight,
      );
      const preferred = dropdownPlacement === "top" ? above : below;
      const other = dropdownPlacement === "top" ? below : above;
      // Too short on the preferred side (less than the list and than ~3 rows) and more room on the
      // other → open there. Either way the side's room caps the height, so the list scrolls inside
      // itself instead of running under the clip; lists that fitted (or just scrolled) stay as is.
      const flip = preferred < Math.min(needed, 200) && other > preferred;

      listbox.style.maxHeight = `${Math.max(0, Math.min(cap, flip ? other : preferred))}px`;
      if (inDialog) {
        const css = listbox.getBoundingClientRect();
        const up = (dropdownPlacement === "top") !== flip;

        Object.assign(listbox.style, {
          position: "fixed",
          margin: "0",
          top: "0px",
          bottom: "auto",
          left: "0px",
          width: `${css.width}px`,
        });
        // place by measuring where top/left 0 lands (the dialog's transform makes it the origin)
        const origin = listbox.getBoundingClientRect();
        const top = up ? bounds.top - 4 - origin.height : bounds.bottom + 4;

        listbox.style.top = `${top - origin.top}px`;
        listbox.style.left = `${css.left - origin.left}px`;
      }
      listbox.scrollTop = scrollTop;
      setGroupedFlipped(flip);
    };
    // scrolling the list itself changes nothing outside it
    const onScroll = (event: Event) => {
      if (
        event.target instanceof Node &&
        listboxRef.current?.contains(event.target)
      )
        return;
      resizeListbox();
    };

    resizeListbox();
    countMoreBelow();
    window.addEventListener("resize", resizeListbox);
    window.addEventListener("scroll", onScroll, true);

    return () => {
      window.removeEventListener("resize", resizeListbox);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [isExpanded, isGrouped, dropdownPlacement]);
  React.useEffect(() => {
    if (!isExpanded || !isGrouped) return;
    const listbox = listboxRef.current;
    const buttons = listbox?.querySelectorAll<HTMLButtonElement>(
      'button[role="option"]:not(:disabled)',
    );
    const selectedOption = listbox?.querySelector<HTMLButtonElement>(
      'button[aria-selected="true"]:not(:disabled)',
    );
    const selectedGroup = selectedOption?.closest('[role="group"]');

    if (listbox && selectedGroup) {
      listbox.scrollTop += selectedGroup.getBoundingClientRect().top - listbox.getBoundingClientRect().top - 1;
    }

    focusGroupedOption(
      listbox,
      selectedOption || buttons?.[groupedFocusLast.current ? buttons.length - 1 : 0],
    );
    countMoreBelow();
  }, [isExpanded, isGrouped]);
  const selected = React.useMemo(() => toSet(selectedKeys), [selectedKeys]);
  const disabled = React.useMemo(() => toSet(disabledKeys), [disabledKeys]);

  React.useEffect(() => {
    if (!isExpanded) {
      return;
    }

    const handlePointerDown = (event: MouseEvent | TouchEvent) => {
      const container = containerRef.current;
      const listbox = listboxRef.current;

      if (!container) {
        return;
      }

      const target = event.target;

      if (!(target instanceof Node)) {
        return;
      }

      if (container.contains(target) || listbox?.contains(target)) {
        return;
      }

      setIsExpanded(false);
    };

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        if (isSearchable || isGrouped) {
          // Radix dialogs dismiss on document capture; consume this earlier.
          event.preventDefault();
          event.stopPropagation();
          triggerRef.current?.focus();
        }
        setIsExpanded(false);
      }
    };

    document.addEventListener("mousedown", handlePointerDown);
    document.addEventListener("touchstart", handlePointerDown);
    if (isSearchable || isGrouped) {
      window.addEventListener("keydown", handleKeyDown, true);
    } else {
      document.addEventListener("keydown", handleKeyDown);
    }

    return () => {
      document.removeEventListener("mousedown", handlePointerDown);
      document.removeEventListener("touchstart", handlePointerDown);
      window.removeEventListener("keydown", handleKeyDown, true);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [isExpanded, isSearchable, isGrouped]);

  React.useEffect(() => {
    if (isDisabled) {
      setIsExpanded(false);
    }
  }, [isDisabled]);

  const selectedArray = Array.from(selected);
  const singleValue = selectedArray[0] ?? "";
  const optionLabelMap = React.useMemo(() => {
    return new Map(options.map((option) => [option.key, option.label]));
  }, [options]);
  const resolvedSelectedValues = selectedArray.map((key) => {
    const keyText = String(key);

    return optionLabelMap.get(keyText) ?? keyText;
  });
  const selectedFullText = resolvedSelectedValues.join("、");
  const selectedText =
    selectedArray.length > 0 ? selectedFullText : (placeholder ?? "请选择");

  const updateMultipleSelection = (key: string, checked?: boolean) => {
    if (isDisabled || disabled.has(key)) {
      return;
    }

    const next = new Set(selected);
    const shouldSelect =
      typeof checked === "boolean" ? checked : !next.has(key);

    if (shouldSelect) {
      next.add(key);
    } else {
      next.delete(key);
    }

    onSelectionChange?.(next);
  };

  const handleChange = (event: React.ChangeEvent<HTMLSelectElement>) => {
    onChange?.(event);

    if (!onSelectionChange) {
      return;
    }

    if (selectionMode === "multiple") {
      const values = Array.from(event.target.selectedOptions).map(
        (option) => option.value,
      );

      onSelectionChange(new Set(values));

      return;
    }

    if (!event.target.value) {
      onSelectionChange(new Set());

      return;
    }

    onSelectionChange(new Set([event.target.value]));
  };

  const selectSingleOption = (key: string) => {
    onSelectionChange?.(new Set([key]));
    onChange?.({
      target: { value: key },
      currentTarget: { value: key },
    } as React.ChangeEvent<HTMLSelectElement>);
    setIsExpanded(false);
    triggerRef.current?.focus();
  };

  const renderMultipleListbox = () => {
    if (!isExpanded) {
      return null;
    }

    const openUp =
      (dropdownPlacement === "top") !== (isGrouped && groupedFlipped);
    const placementClasses = openUp ? "bottom-full mb-1" : "top-full mt-1";

    return (
      <div
        ref={listboxRef}
        className={cn(
          isGrouped
            ? "absolute left-0 z-50 w-full max-h-[min(60vh,24rem)] overflow-y-auto overscroll-contain whitespace-normal rounded-md border border-divider bg-background shadow-md"
            : "absolute left-0 z-50 w-full space-y-1 overflow-y-auto whitespace-normal rounded-md border border-divider bg-background p-2 shadow-md max-h-56",
          placementClasses,
          isGrouped && classNames?.listbox,
        )}
        id={`${generatedId}-listbox`}
        role="listbox"
        onScroll={isGrouped && moreHint ? countMoreBelow : undefined}
        aria-label={
          ariaLabel || (typeof label === "string" ? label : undefined)
        }
        aria-multiselectable={selectionMode === "multiple" || undefined}
        onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            setIsExpanded(false);
            triggerRef.current?.focus();
          }
          if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
          event.preventDefault();
          const buttons = Array.from(
            listboxRef.current?.querySelectorAll<HTMLButtonElement>(
              "button:not(:disabled)",
            ) || [],
          );
          const index = buttons.indexOf(
            document.activeElement as HTMLButtonElement,
          );
          const next =
            event.key === "ArrowDown"
              ? index + 1
              : index < 0
                ? buttons.length - 1
                : index - 1;

          const nextButton = buttons[(next + buttons.length) % buttons.length];

          if (isGrouped) {
            focusGroupedOption(listboxRef.current, nextButton);
          } else {
            nextButton?.focus();
          }
        }}
      >
        {showSearch && (
          <input
            ref={searchRef}
            aria-label={searchPlaceholder}
            className="sticky top-0 z-10 mb-1 h-8 w-full rounded border border-input bg-background px-2 text-sm font-normal text-foreground outline-none focus:ring-1 focus:ring-ring"
            placeholder={searchPlaceholder}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
        )}
        {visibleOptions.length === 0 ? (
          <div
            className={cn("px-2 py-1 text-default-500", textSizeClass(size))}
          >
            暂无可选项
          </div>
        ) : isGrouped ? (
          visibleOptions.map((option, index) => {
            if (index > 0 && visibleOptions[index - 1].section === option.section) {
              return null;
            }
            const sectionEnd = visibleOptions.findIndex(
              (item, next) => next > index && item.section !== option.section,
            );
            const sectionOptions = visibleOptions.slice(
              index,
              sectionEnd < 0 ? visibleOptions.length : sectionEnd,
            );
            const headingId = `${generatedId}-section-${index}`;

            return (
              <div
                key={option.key}
                aria-labelledby={option.section ? headingId : undefined}
                className={index > 0 ? "mt-3" : undefined}
                role="group"
              >
                {option.section && (
                  <div
                    className="sticky top-0 z-10 border-l-4 border-primary bg-default-100 px-3 py-2 text-sm text-foreground"
                    title={option.sectionTooltip}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <span className="min-w-0 break-words font-semibold" id={headingId}>
                        {option.section}
                      </span>
                      <span className="shrink-0 text-xs font-normal leading-5 text-default-500">
                        {sectionOptions.length} 条
                      </span>
                    </div>
                    {option.sectionDescription && (
                      <span className="mt-1 block text-xs font-normal text-default-500">
                        {option.sectionDescription}
                      </span>
                    )}
                  </div>
                )}
                {sectionOptions.map((item) => (
                  <button
                    key={item.key}
                    aria-selected={selected.has(item.key)}
                    className={cn(
                      "flex w-full items-start gap-2 py-2.5 pl-6 pr-3 text-left text-sm font-normal text-foreground outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary",
                      selected.has(item.key) && "bg-primary/10",
                      isDisabled || disabled.has(item.key)
                        ? "cursor-not-allowed opacity-60"
                        : "cursor-pointer hover:bg-primary/10",
                    )}
                    disabled={isDisabled || disabled.has(item.key)}
                    role="option"
                    tabIndex={-1}
                    type="button"
                    onClick={() => selectSingleOption(item.key)}
                  >
                    <span className="min-w-0 flex-1 break-words">
                      {item.label}
                      {item.description && (
                        <span className="mt-1 block text-xs text-default-500">
                          {item.description}
                        </span>
                      )}
                    </span>
                    <OptionLatency entries={item.latency} />
                    {item.endContent && (
                      <span className="shrink-0">{item.endContent}</span>
                    )}
                    <span className="h-5 w-4 shrink-0 text-primary">
                      {selected.has(item.key) && <CheckIcon aria-hidden="true" className="h-5 w-4" />}
                    </span>
                  </button>
                ))}
              </div>
            );
          })
        ) : (
          visibleOptions.map((option, index) => {
            const optionDisabled = isDisabled || disabled.has(option.key);

            return (
              <React.Fragment key={option.key}>
                {option.section &&
                  (index === 0 ||
                    visibleOptions[index - 1].section !== option.section) && (
                    <div
                      className="px-2 pt-2 pb-1 text-xs font-semibold text-default-600"
                      role="presentation"
                      title={option.sectionTooltip}
                    >
                      {option.section}
                      {option.sectionDescription && (
                        <span className="block font-normal text-default-500">
                          {option.sectionDescription}
                        </span>
                      )}
                    </div>
                  )}
                <div
                  className={cn(
                    "flex items-center gap-2 rounded-md px-2 py-1.5",
                    optionDisabled
                      ? "cursor-not-allowed opacity-60"
                      : "hover:bg-default-100",
                  )}
                >
                  {selectionMode === "multiple" && (
                    <BaseCheckbox
                      checked={selected.has(option.key)}
                      disabled={optionDisabled}
                      onCheckedChange={(value) =>
                        updateMultipleSelection(option.key, value === true)
                      }
                    />
                  )}
                  <button
                    className={cn(
                      "min-w-0 flex-1 truncate text-left text-foreground",
                      textSizeClass(size),
                      optionDisabled ? "cursor-not-allowed" : "cursor-pointer",
                      selected.has(option.key) && "font-semibold text-primary",
                    )}
                    aria-selected={selected.has(option.key)}
                    disabled={optionDisabled}
                    role="option"
                    type="button"
                    onClick={() =>
                      selectionMode === "multiple"
                        ? updateMultipleSelection(option.key)
                        : selectSingleOption(option.key)
                    }
                  >
                    {option.label}
                  </button>
                </div>
              </React.Fragment>
            );
          })
        )}
        {isGrouped && moreHint && moreBelow > 0 && (
          // Plan 350: a zero-height sticky anchor (adds no scroll height); the fade sits above it and
          // lets taps / scrolling through to the options underneath.
          <div
            aria-hidden="true"
            className="pointer-events-none sticky bottom-0 z-20 h-0"
          >
            <div
              className="absolute inset-x-0 bottom-0 flex h-14 items-end justify-center bg-gradient-to-t from-background from-35% via-background/85 to-transparent pb-1.5 text-xs font-semibold text-primary"
              data-select-more={moreBelow}
            >
              {moreHint(moreBelow)}
            </div>
          </div>
        )}
      </div>
    );
  };

  const renderNativeSelect = () => (
    <select
      className={cn(
        "w-full rounded-md border border-input bg-background px-3 py-2 shadow-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        sizeClass(size),
        classNames?.trigger,
        className,
      )}
      disabled={isDisabled}
      id={generatedId}
      required={isRequired}
      aria-label={ariaLabel}
      value={singleValue}
      onChange={handleChange}
      onClick={onClick}
    >
      <option value="">{placeholder ?? "请选择"}</option>
      {options.map((option, index) => {
        if (
          option.section &&
          index > 0 &&
          options[index - 1].section === option.section
        )
          return null;
        const renderOption = (item: OptionItem) => (
          <option
            key={item.key}
            disabled={disabled.has(item.key)}
            value={item.key}
          >
            {item.label}
          </option>
        );

        const sectionEnd = options.findIndex(
          (item, next) => next > index && item.section !== option.section,
        );

        return option.section ? (
          <optgroup
            key={`section-${index}`}
            label={option.section}
            title={option.sectionTooltip || option.sectionDescription}
          >
            {options
              .slice(index, sectionEnd < 0 ? options.length : sectionEnd)
              .map(renderOption)}
          </optgroup>
        ) : (
          renderOption(option)
        );
      })}
    </select>
  );

  return (
    <FieldContainer
      className={classNames?.base}
      description={description}
      errorMessage={errorMessage}
      id={generatedId}
      isInvalid={isInvalid}
      isRequired={isRequired}
      label={label}
    >
      {selectionMode === "multiple" || isSearchable || isGrouped ? (
        <div
          ref={containerRef}
          className={cn("relative w-full", className)}
          onBlur={isGrouped ? (event) => {
            if (!event.currentTarget.contains(event.relatedTarget)) {
              setIsExpanded(false);
            }
          } : undefined}
        >
          <button
            ref={triggerRef}
            aria-label={ariaLabel}
            aria-controls={`${generatedId}-listbox`}
            aria-expanded={isExpanded}
            aria-haspopup="listbox"
            className={cn(
              "flex w-full min-w-0 items-center gap-2 overflow-hidden rounded-md border border-input bg-background px-3 py-2 text-left shadow-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              isDisabled ? "cursor-not-allowed opacity-60" : "",
              classNames?.trigger,
            )}
            disabled={isDisabled}
            id={generatedId}
            type="button"
            onClick={() => setIsExpanded((prev) => !prev)}
            onKeyDown={(event) => {
              if (event.key === "ArrowDown" || event.key === "ArrowUp") {
                event.preventDefault();
                if (isGrouped) {
                  groupedFocusLast.current = event.key === "ArrowUp";
                  if (isExpanded) {
                    const buttons = listboxRef.current?.querySelectorAll<HTMLButtonElement>(
                      'button[role="option"]:not(:disabled)',
                    );

                    focusGroupedOption(
                      listboxRef.current,
                      buttons?.[groupedFocusLast.current ? buttons.length - 1 : 0],
                    );
                  }
                }
                setIsExpanded(true);
              }
            }}
          >
            <span
              className={cn(
                "block min-w-0 flex-1 truncate",
                textSizeClass(size),
                selectedArray.length > 0
                  ? "text-foreground"
                  : "text-default-500",
              )}
              title={selectedArray.length > 0 ? selectedFullText : undefined}
            >
              {selectedText}
            </span>
            {isGrouped && <OptionLatency entries={options.find((item) => item.key === singleValue)?.latency} muted />}
            <ChevronDownIcon
              className={cn(
                "h-4 w-4 flex-shrink-0 text-default-500 transition-transform",
                isExpanded ? "rotate-180" : "rotate-0",
              )}
            />
          </button>
          {triggerOverlay}
          {renderMultipleListbox()}
        </div>
      ) : triggerOverlay !== undefined ? (
        <div className="relative flex w-full rounded-md">
          {renderNativeSelect()}
          {triggerOverlay}
        </div>
      ) : (
        renderNativeSelect()
      )}
    </FieldContainer>
  );
}
