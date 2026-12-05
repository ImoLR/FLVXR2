import { Smartphone } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import toast from "react-hot-toast";

import Network from "@/api/network";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Divider } from "@/shadcn-bridge/heroui/divider";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Radio, RadioGroup } from "@/shadcn-bridge/heroui/radio";

// Plan 396: 系统设置 → 「手机本地」 settings, shown only while the switch is on.
// Who may use it (default since plan 397: every user; the admin can narrow it),
// entries never used for it, and the phone pool values pushed to the App.

interface AdminEntry {
  nodeId: number;
  name: string;
  forwards: number;
  capable: boolean;
  excluded: boolean;
  remote: boolean;
  host: boolean;
  port?: number;
  state?: string;
  lastError?: string;
  listening?: boolean;
  idle?: number;
  active?: number;
}

interface AdminData {
  enabled: boolean;
  mode: "admins" | "all" | "list";
  users: string;
  exclude: string;
  params: { floor: number; ceil: number; idleSleepS: number };
  entries: AdminEntry[];
  userNames: Record<string, string>;
  devices: number;
}

const ids = (s: string) =>
  new Set(
    s
      .split(/[,\s;]+/)
      .map((x) => Number(x))
      .filter((n) => Number.isInteger(n) && n > 0),
  );

function entryState(e: AdminEntry): { text: string; tone: string } {
  if (e.excluded) return { text: "已排除", tone: "text-default-400" };
  if (e.remote) return { text: "远程节点，不支持", tone: "text-default-400" };
  if (!e.host)
    return { text: "没有 IP 地址，不支持", tone: "text-default-400" };
  if (!e.capable) return { text: "agent 版本旧或离线", tone: "text-amber-600" };
  if (e.state === "ok" && e.listening !== false)
    return {
      text: `已开 · 端口 ${e.port}${typeof e.idle === "number" ? ` · 空闲 ${e.idle}` : ""}`,
      tone: "text-emerald-600",
    };
  if (e.state === "busy")
    return { text: "端口被占用，自动换端口", tone: "text-amber-600" };
  if (e.state === "error")
    return { text: e.lastError || "下发失败", tone: "text-red-600" };

  return { text: "等有设备使用时打开", tone: "text-default-500" };
}

export function PhoneLocalAdminCard() {
  const [data, setData] = useState<AdminData | null>(null);
  const [mode, setMode] = useState<AdminData["mode"]>("all");
  const [users, setUsers] = useState<Set<number>>(new Set());
  const [exclude, setExclude] = useState<Set<number>>(new Set());
  const [floor, setFloor] = useState("2");
  const [ceil, setCeil] = useState("8");
  const [sleepMin, setSleepMin] = useState("5");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    const res = await Network.post<AdminData>("/phone-local/admin/get");

    if (res.code !== 0 || !res.data) return;
    const d = res.data;

    setData(d);
    setMode(d.mode);
    setUsers(ids(d.users));
    setExclude(ids(d.exclude));
    setFloor(String(d.params.floor));
    setCeil(String(d.params.ceil));
    setSleepMin(String(Math.round(d.params.idleSleepS / 60)));
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  if (!data) return null;

  const save = async () => {
    setSaving(true);
    const res = await Network.post("/phone-local/admin/save", {
      mode,
      users: [...users].join(","),
      exclude: [...exclude].join(","),
      params: {
        floor: Number(floor) || 2,
        ceil: Number(ceil) || 8,
        idleSleepS: Math.round((Number(sleepMin) || 5) * 60),
      },
    });

    setSaving(false);
    if (res.code !== 0) {
      toast.error(res.msg || "保存失败");

      return;
    }
    toast.success("已保存，入口会在几秒内更新");
    void load();
  };

  const userIds = Object.keys(data.userNames)
    .map(Number)
    .sort((a, b) => a - b);

  return (
    <Card data-phone-local-admin className="mt-6">
      <CardHeader className="flex items-center gap-2">
        <Smartphone aria-hidden className="h-4 w-4 text-default-500" />
        <div className="flex flex-col">
          <span className="text-base font-semibold">手机本地</span>
          <span className="text-xs text-default-500">
            用 App 的用户，转发走手机本机 127.0.0.1 → 入口（手机预热池）。
            {data.devices > 0 ? ` 已登记 ${data.devices} 台手机。` : ""}
          </span>
        </div>
      </CardHeader>
      <Divider />
      <CardBody className="space-y-4 py-4">
        <RadioGroup
          label="谁能用"
          orientation="horizontal"
          value={mode}
          onValueChange={(v) => setMode(v as AdminData["mode"])}
        >
          <Radio value="admins">仅管理员</Radio>
          <Radio value="all">所有用户（默认）</Radio>
          <Radio value="list">指定用户</Radio>
        </RadioGroup>
        {mode === "list" ? (
          <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-2 overflow-y-auto rounded-lg bg-default-50 p-2">
            {userIds.map((id) => (
              <Checkbox
                key={id}
                isSelected={users.has(id)}
                size="sm"
                onValueChange={(on) => {
                  const next = new Set(users);

                  if (on) next.add(id);
                  else next.delete(id);
                  setUsers(next);
                }}
              >
                <span className="text-xs">{data.userNames[String(id)]}</span>
              </Checkbox>
            ))}
          </div>
        ) : null}
        <div className="space-y-2">
          <p className="text-sm font-medium">入口</p>
          {data.entries.length === 0 ? (
            <p className="text-xs text-default-500">还没有转发</p>
          ) : (
            <div className="space-y-1">
              {data.entries.map((e) => {
                const st = entryState({
                  ...e,
                  excluded: exclude.has(e.nodeId),
                });

                return (
                  <div
                    key={e.nodeId}
                    className="flex flex-wrap items-center justify-between gap-2 text-xs"
                  >
                    <Checkbox
                      isSelected={!exclude.has(e.nodeId)}
                      size="sm"
                      onValueChange={(on) => {
                        const next = new Set(exclude);

                        if (on) next.delete(e.nodeId);
                        else next.add(e.nodeId);
                        setExclude(next);
                      }}
                    >
                      <span className="text-xs">
                        {e.name}
                        <span className="text-default-400">
                          {" "}
                          · {e.forwards} 条转发
                        </span>
                      </span>
                    </Checkbox>
                    <span className={st.tone}>{st.text}</span>
                  </div>
                );
              })}
            </div>
          )}
          <p className="text-[11px] text-default-400">
            取消勾选 = 排除这个入口：它的转发在手机上照常直连入口。
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-3">
          <Input
            className="w-28"
            label="预热下限"
            size="sm"
            type="number"
            value={floor}
            onChange={(e) => setFloor(e.target.value)}
          />
          <Input
            className="w-28"
            label="预热上限"
            size="sm"
            type="number"
            value={ceil}
            onChange={(e) => setCeil(e.target.value)}
          />
          <Input
            className="w-36"
            label="没有流量几分钟后休眠"
            size="sm"
            type="number"
            value={sleepMin}
            onChange={(e) => setSleepMin(e.target.value)}
          />
        </div>
        <p className="text-[11px] text-default-400">
          每个入口在手机上预先连好 2–8
          条（随用量自动增减）；息屏或没有流量就全部断开。
        </p>
        <div>
          <Button color="primary" isLoading={saving} size="sm" onPress={save}>
            保存
          </Button>
        </div>
      </CardBody>
    </Card>
  );
}
