export interface LeiKwanNodeDetection {
  leikwanStatus?: "" | "absent" | "present" | "running";
  leikwanForwards?: Array<{
    forwardId: number;
    listenPort: number;
    running: boolean;
  }>;
  leikwanCheckedAt?: number;
}

export interface NodeApiItem extends LeiKwanNodeDetection {
  /** Plan 318 (admin): VPS 厂商 keys (pick order) + 「其他（列表里没有）」 name. */
  vendors?: string[];
  vendorOther?: string;
  landingSupported?: boolean;
  landingServerId?: number;
  landingChainOnly?: boolean;
  defaultUserQuotaBytes?: number;
  region?: string;
  regionCity?: string;
  egressIpFamily?: "" | "v4" | "v6" | "dual";
  panelIpFamily?: "" | "auto" | "prefer_ipv4" | "ipv4_only" | "ipv6_only";
  egressDetected?: "" | "v4" | "v6" | "dual";
  egressDetectedAt?: number;
  ipv6RaStatus?: "" | "ok" | "warn" | "error";
  ipv6RaDetail?: string;
  ipv6RaCheckedAt?: number;
  dnsCache?: NodeDNSCacheView | null; // plan 240, admins only; absent = offline / remote
  adminNotice?: string; // 节点提示, admins only (plan 154)
  id: number;
  name: string;
  status: number;
  inx?: number;
  ownerUserId?: number;
  canDeploy?: boolean;
  remark?: string;
  expiryTime?: number;
  renewalCycle?: "month" | "quarter" | "halfYear" | "halfyear" | "" | "year";
  expiryReminderDismissed?: number;
  /** Plan 196: dismissed until (unix seconds), set by 「已续费」 in Telegram. */
  expiryReminderDismissedUntil?: number | null;
  syncError?: string;
  // 周期流量统计
  periodTraffic?: {
    rx: number;
    tx: number;
    since: number;
    nextReset?: number;
    cycle?: string;
  };
  [key: string]: unknown;
}

export interface NodeRegionDetection {
  region: string;
  ip: string;
  family: "v4" | "v6" | "";
  source:
    | "server_ip_v4"
    | "server_ip"
    | "dns_a"
    | "server_ip_v6"
    | "dns_aaaa"
    | "";
  reason: string;
}

export interface NodeTLSTemplateApiItem {
  id: number;
  name: string;
  type: "tls" | "reality" | string;
  serverJson: string;
  clientJson: string;
  remark?: string;
  createdTime?: number;
  updatedTime?: number;
  usageCount?: number;
}

export interface NodeIdentityApiItem {
  nodeId: number;
  uuid: string;
  seed: string;
  mixedPassword: string;
  trojanPassword: string;
  hysteria2Password: string;
  tuicUuid: string;
  tuicPassword: string;
  realityShortId: string;
  pathSuffix: string;
  serviceSuffix: string;
}

export interface NodeDeployedInboundApiItem {
  id: number;
  nodeId: number;
  displayName: string;
  internalTag: string;
  protocol: string;
  listenAddr: string;
  listenPort: number;
  publishAddr: string;
  publishPort: number;
  tlsTemplateId?: number | null;
  inboundOptionsJson: string;
  clientConfigJson: string;
  serverConfigJson: string;
  shareUri: string;
  enabled: number;
}

export interface NodeConfigRevisionApiItem {
  id: number;
  nodeId: number;
  coreType: string;
  configJson: string;
  status: string;
  checksum: string;
  errorMessage?: string;
  createdTime: number;
}

export interface NodeDeployLogApiItem {
  id: number;
  nodeId: number;
  revisionId: number;
  action: string;
  status: string;
  message: string;
  createdTime: number;
}

export interface NodeDeployDetailApiItem {
  node: NodeApiItem;
  identity: NodeIdentityApiItem;
  inbounds: NodeDeployedInboundApiItem[];
  revisions: NodeConfigRevisionApiItem[];
  logs: NodeDeployLogApiItem[];
}

export interface WGNodeIdentityApiItem {
  id: number;
  nodeId: number;
  publicKey: string;
  defaultListenPort: number;
  enabled: number;
  createdTime?: number;
  updatedTime?: number;
}

export interface PathTunnelApiItem {
  id: number;
  name: string;
  transport: string;
  status: string;
  ownerUserId?: number;
  createdBy?: number;
  tunnelGroupId?: number;
  flow?: number;
  trafficRatio?: number;
  remark?: string;
  createdTime?: number;
  updatedTime?: number;
}

export interface PathSegmentApiItem {
  id: number;
  pathId: number;
  sequence: number;
  fromNodeId: number;
  toNodeId: number;
  transport: string;
  status: string;
  endpoint?: string;
  listenPort?: number;
  tunnelIpFrom?: string;
  tunnelIpTo?: string;
  lastHandshake?: number;
  latencyMs?: number;
  rxBytes?: number;
  txBytes?: number;
}

export interface NodeRuntimeResourceApiItem {
  id: number;
  nodeId: number;
  ownerType: string;
  ownerId: number;
  resourceType: string;
  resourceKey: string;
  protocol?: string;
  port?: number;
  status?: string;
}

export interface PathRuntimeVersionApiItem {
  id: number;
  pathId: number;
  version: number;
  expectedHash?: string;
  actualHash?: string;
  status: string;
  message?: string;
  createdTime?: number;
}

export interface PathTunnelDetailApiItem {
  path: PathTunnelApiItem;
  segments: PathSegmentApiItem[];
  resources?: NodeRuntimeResourceApiItem[];
  runtime?: PathRuntimeVersionApiItem | null;
}

export interface UserApiItem {
  id: number;
  user: string;
  name?: string;
  status: number;
  flow: number;
  num: number;
  maxConnections?: number;
  maxClientIps?: number;
  activeConnections?: number;
  activeClientIps?: number;
  speedLimitId?: number | null;
  serverRateMbps?: number;
  expTime?: number;
  flowResetTime?: number;
  inFlow?: number;
  outFlow?: number;
  dailyQuotaGB?: number;
  monthlyQuotaGB?: number;
  dailyUsedBytes?: number;
  monthlyUsedBytes?: number;
  disabledByQuota?: number;
  quotaDisabledAt?: number;
  [key: string]: unknown;
}

export interface UserListQuery {
  current?: number;
  size?: number;
  keyword?: string;
  [key: string]: unknown;
}

export interface TunnelApiItem {
  id: number;
  name: string;
  type: number;
  status: number;
  flow?: number;
  trafficRatio?: number;
  inIp?: string;
  ipPreference?: string;
  inNodeId?: TunnelChainNodePayload[];
  entryNodes?: Array<{ id: number; name: string }>;
  outNodeId?: TunnelChainNodePayload[];
  chainNodes?: TunnelChainNodePayload[][];
  entryNodeId: number;
  exitNodeId: number;
  inx?: number;
  listId?: number | null;
  tunnelGroupId?: number | null;
  remark?: string;
  speedId?: number | null;
  speedLimitName?: string | null;
  // Plan 184 (admin list): 「显示地区」 override ('' = automatic) and the real
  // exit regions behind it; exitRegions already carries the chosen region.
  regionOverride?: string;
  autoExitRegions?: string[];
  [key: string]: unknown;
}

export interface ForwardApiItem {
  landingNodeId?: number;
  id: number;
  name: string;
  status: number;
  tunnelName?: string;
  tunnelTrafficRatio?: number;
  inIp?: string;
  inPort?: number;
  remoteAddr?: string;
  inFlow?: number;
  outFlow?: number;
  userId?: number;
  tunnelId?: number;
  speedId?: number | null;
  inx?: number;
  maxConnections: number;
  maxClientIps?: number;
  currentConnections?: number;
  trafficLimit?: number;
  expiryTime?: number | null;
  speedLimitEnabled?: boolean;
  speedLimit?: number;
  inSpeed?: number; // 新增：实时上行速度 (bytes/s)
  outSpeed?: number; // 新增：实时下行速度 (bytes/s)
  cnBlocked?: boolean;
  cnBlockedReason?: string;
  [key: string]: unknown;
}

export interface ForwardClientIPsApiData {
  ips: Array<{ ip: string; connections: number; nodes: string[] }>;
  ipCount: number;
  connectionCount: number;
  truncated: boolean;
  nodeErrors: Array<{ nodeName: string; reason: string }>;
}

export interface UserTunnelApiItem {
  exitRegions?: string[];
  // Plan 224: what the entry protocol filter blocks ("tls" / "http").
  blockedFeatures?: string[];
  // name: the tunnel name rendered for this entry ({入口}, plan 152).
  entryGroups?: Array<{ key: string; label: string; region: string; name?: string }>;
  // 线路分组 covering this tunnel's entryGroups keys ([] = all entries).
  groups?: Array<{ id: number; name: string; color?: string; inx?: number; entryKeys?: string[] }>;
  id: number;
  name: string;
  remark?: string;
  tunnelId?: number;
  tunnelName?: string;
  inNodePortSta?: number;
  inNodePortEnd?: number;
  speedId?: number | null;
  [key: string]: unknown;
}

export interface UserTunnelPermissionApiItem {
  id: number;
  userId: number;
  tunnelId: number;
  tunnelName: string;
  status: number;
  flow: number;
  num: number;
  expTime: number;
  flowResetTime: number;
  speedId?: number | null;
  speedLimitName?: string;
  inFlow: number;
  outFlow: number;
  tunnelFlow?: number;
  [key: string]: unknown;
}

export interface StatisticsFlowApiItem {
  id: number;
  userId: number;
  flow: number;
  totalFlow: number;
  time: string;
  [key: string]: unknown;
}

export interface SpeedLimitApiItem {
  id: number;
  name: string;
  speed: number;
  status: number;
  arenaMode?: number;
  createdTime: string;
  updatedTime: string;
  uploadSpeed?: number;
  downloadSpeed?: number;
  [key: string]: unknown;
}

export interface SpeedLimitBindings {
  userIds: number[];
  tunnelIds: number[];
  forwardIds: number[];
  nodeIds: number[];
}

/**
 * Plan 159: what the 限速规则 dialog saves — 用户 / 节点 bindings are retired
 * (omitted keys keep the stored ones on the panel).
 */
export interface SpeedLimitBindingsUpdate {
  userIds?: number[];
  tunnelIds: number[];
  forwardIds: number[];
  nodeIds?: number[];
}

export interface SpeedLimitDetailApiData extends SpeedLimitApiItem {
  bindings: SpeedLimitBindings;
  options: SpeedLimitBindingOptions;
}

export interface SpeedLimitBindingOptions {
  users: UserApiItem[];
  tunnels: TunnelApiItem[];
  forwards: ForwardApiItem[];
  nodes: NodeApiItem[];
}

export interface TunnelLatencyApiItem {
  tunnelId: number;
  // entryKey: the viewer's picker key of the entry (plan 152 part C).
  entries: Array<{ latencyMs: number; status: "ok" | "timeout"; entryName?: string; entryKey?: string }>;
  updatedAt: number;
}

export interface TunnelGroupApiItem {
  id: number;
  name: string;
  color?: string;
  description?: string;
  inx?: number;
  status: number;
  tunnelIds: number[];
  tunnelEntries?: Record<number, number[]>;
  tunnelNames: string[];
  createdTime: number;
  updatedTime?: number;
  tunnelCount?: number;
  [key: string]: unknown;
}

export interface TunnelGroupNewApiItem {
  id: number;
  name: string;
  description: string;
  color: string;
  inx: number;
  status: number;
  createdTime: number;
  updatedTime?: number;
  tunnelCount: number;
  [key: string]: unknown;
}

export interface TunnelGroupNewMutationPayload {
  id?: number;
  name: string;
  description?: string;
  color?: string;
  inx?: number;
  status?: number;
  [key: string]: unknown;
}

// Tunnel List Grouping (display only, independent from tunnel_group)
export interface TunnelListApiItem {
  id: number;
  name: string;
  inx: number;
  status: number;
  tunnelIds: number[];
  tunnelNames: string[];
  createdTime: number;
}

export interface TunnelListOrderPayload {
  id: number;
  inx: number;
}

export interface TunnelListTunnelOrderPayload {
  tunnelId: number;
  inx: number;
}

export interface UserGroupApiItem {
  id: number;
  name: string;
  status: number;
  userIds: number[];
  userNames: string[];
  createdTime: number;
  [key: string]: unknown;
}

export interface GroupPermissionApiItem {
  id: number;
  userGroupId: number;
  userGroupName: string;
  tunnelGroupId: number;
  tunnelGroupName: string;
  createdTime: number;
  [key: string]: unknown;
}

export interface TunnelDiagnosisApiItem {
  success: boolean;
  description: string;
  nodeName: string;
  nodeId: string;
  targetIp: string;
  targetPort?: number;
  message?: string;
  averageTime?: number;
  packetLoss?: number;
  fromChainType?: number;
  fromInx?: number;
  toChainType?: number;
  toInx?: number;
  [key: string]: unknown;
}

export interface TunnelDiagnosisApiData {
  tunnelName: string;
  tunnelType: string;
  timestamp: number;
  results: TunnelDiagnosisApiItem[];
}

export interface ForwardDiagnosisApiData {
  forwardName: string;
  timestamp: number;
  results: TunnelDiagnosisApiItem[];
}

export interface NodeReleaseApiItem {
  version: string;
  name: string;
  publishedAt: string;
  prerelease: boolean;
  channel: "stable" | "dev";
}

export interface UserPackageInfoApiData {
  userInfo: {
    id: number;
    flow: number;
    trafficFlow: number;
    inFlow: number;
    outFlow: number;
    /** Plan 422: Reality handshake part of inFlow / outFlow (absent = none). */
    handshakeIn?: number;
    handshakeOut?: number;
    num: number;
    expTime?: string;
    flowResetTime?: number;
    [key: string]: unknown;
  };
  tunnelPermissions: UserTunnelPermissionApiItem[];
  forwards: ForwardApiItem[];
  statisticsFlows: StatisticsFlowApiItem[];
  [key: string]: unknown;
}

export interface BatchOperationResult {
  successCount: number;
  failCount: number;
  failures?: BatchOperationFailure[];
  [key: string]: unknown;
}

export interface BatchOperationFailure {
  id?: number;
  name?: string;
  reason?: string;
  [key: string]: unknown;
}

export interface TunnelDeletePreviewForwardApiItem {
  id: number;
  name: string;
  userId: number;
  userName: string;
  inPort: number;
  [key: string]: unknown;
}

export interface TunnelDeletePreviewApiData {
  tunnelId: number;
  tunnelName: string;
  forwardCount: number;
  sampleForwards: TunnelDeletePreviewForwardApiItem[];
  allowedTargetTunnelIds?: number[] | null;
  [key: string]: unknown;
}

export interface TunnelBatchDeletePreviewApiData {
  tunnelCount: number;
  totalForwardCount: number;
  items: TunnelDeletePreviewApiData[];
  allowedTargetTunnelIds?: number[] | null;
  [key: string]: unknown;
}

export interface TunnelDeleteWithForwardsApiData {
  forwardCount: number;
  migratedCount: number;
  deletedForwardCount: number;
  portAdjustedCount: number;
  warnings?: string[];
  [key: string]: unknown;
}

export interface TunnelBatchDeleteWithForwardsApiData {
  successCount: number;
  failCount: number;
  failures?: BatchOperationFailure[];
  deletedForwardCount: number;
  migratedCount: number;
  portAdjustedCount: number;
  warnings?: string[];
  [key: string]: unknown;
}

export interface UserMutationPayload {
  id?: number;
  user?: string;
  name?: string;
  password?: string;
  status?: number;
  flow?: number;
  num?: number;
  maxConnections?: number;
  maxClientIps?: number;
  speedLimitId?: number | null;
  serverRateMbps?: number;
  expTime?: number | string;
  flowResetTime?: number;
  dailyQuotaGB?: number;
  monthlyQuotaGB?: number;
  tunnelFlow?: number;
}

export interface NodeMutationPayload {
  /** Plan 318: required VPS 厂商 (keys) and/or the 「其他」 name. */
  vendors?: string[];
  vendorOther?: string;
  defaultUserQuotaBytes?: number;
  lineMachine?: boolean;
  region?: string;
  regionCity?: string;
  egressIpFamily?: "" | "v4" | "v6" | "dual";
  panelIpFamily?: "" | "auto" | "prefer_ipv4" | "ipv4_only" | "ipv6_only";
  id?: number | null;
  name?: string;
  status?: number;
  inx?: number;
  remark?: string;
  expiryTime?: number;
  renewalCycle?: "month" | "quarter" | "halfYear" | "halfyear" | "" | "year";
  groupId?: number | null;
  serverIp?: string;
  intranetIp?: string;
  serverIpV4?: string;
  serverIpV6?: string;
  extraIPs?: string;
  port?: string;
  tcpListenAddr?: string;
  udpListenAddr?: string;
  interfaceName?: string;
  http?: number;
  tls?: number;
  socks?: number;
}

export interface TunnelChainNodePayload {
  nodeId: number;
  protocol?: string;
  strategy?: string;
  connectIp?: string;
  chainType?: number;
  inx?: number;
  connectIpType?: string;
}

export interface TunnelMutationPayload {
  id?: number;
  leikwanPipeId?: number;
  name?: string;
  type?: number;
  status?: number;
  flow?: number;
  trafficRatio?: number;
  inIp?: string;
  ipPreference?: string;
  inNodeId?: TunnelChainNodePayload[];
  outNodeId?: TunnelChainNodePayload[];
  chainNodes?: TunnelChainNodePayload[][];
  tunnelGroupId?: number | null;
  remark?: string;
  speedId?: number | null;
  http?: number;
  tls?: number;
  socks?: number;
  blockOther?: number;
  // Plan 184 「显示地区」: '' = automatic; absent on update = keep.
  regionOverride?: string;
  warmPool?: number; // plan 244 「预热池」 (0 = off, default 1)
}

export interface UserQuotaResetPayload {
  userId: number;
  scope?: "daily" | "monthly" | "all";
}

export interface UserTunnelAssignPayload {
  userId?: number;
  id?: number;
  tunnelId?: number;
  flow?: number;
  num?: number;
  expTime?: number;
  flowResetTime?: number;
  status?: number;
  speedId?: number | null;
  tunnels?: Array<{ tunnelId: number; speedId?: number | null }>;
}

export interface UserTunnelListQuery {
  userId?: number;
  tunnelId?: number;
  current?: number;
  size?: number;
}

export interface UserTunnelRemovePayload {
  id?: number;
  userId?: number;
  tunnelId?: number;
}

export interface ForwardMutationPayload {
  landingNodeId?: number;
  landingServerId?: number;
  landingProtocol?: string;
  id?: number;
  name?: string;
  status?: number;
  tunnelId?: number | null;
  inIp?: string;
  inPort?: number | null;
  remoteAddr?: string;
  strategy?: string;
  speedId?: number | null;
  maxConnections?: number;
  maxClientIps?: number;
  speedLimitEnabled?: boolean;
  speedLimit?: number;
  mode?: string;
  wgPathId?: number | null;
  wgRuleType?: string;
  sourceCidr?: string;
  targetCidr?: string;
  snatEnabled?: boolean;
  // Plan 164: admin 「已确认合规」 (update only; ignored for non-admins).
  lineComplianceAck?: boolean;
}

export interface SpeedLimitMutationPayload {
  id?: number;
  name?: string;
  speed?: number;
  status?: number;
  arenaMode?: number;
  bindings?: SpeedLimitBindingsUpdate;
}

export interface UpdatePasswordPayload {
  currentPassword: string;
  newPassword: string;
  newUsername?: string;
}

export interface BackupImportPayload {
  types: string[];
  [key: string]: unknown;
}

export interface NodeMetricApiItem {
  id: number;
  nodeId: number;
  timestamp: number;
  cpuUsage: number;
  memoryUsage: number;
  diskUsage: number;
  netInBytes: number;
  netOutBytes: number;
  netInSpeed: number;
  netOutSpeed: number;
  load1: number;
  load5: number;
  load15: number;
  tcpConns: number;
  udpConns: number;
  uptime: number;
}

export interface TunnelMetricApiItem {
  id: number;
  tunnelId: number;
  nodeId: number;
  timestamp: number;
  bytesIn: number;
  bytesOut: number;
  connections: number;
  errors: number;
  avgLatencyMs: number;
}

export interface ServiceMonitorApiItem {
  id: number;
  name: string;
  // Keep as string for forward-compatibility.
  type: string;
  target: string;
  intervalSec: number;
  timeoutSec: number;
  nodeId: number;
  enabled: number;
  createdTime: number;
  updatedTime: number;
}

export interface ServiceMonitorResultApiItem {
  id: number;
  monitorId: number;
  timestamp: number;
  success: number;
  latencyMs: number;
  statusCode: number;
  errorMessage: string;
}

export interface ServiceMonitorMutationPayload {
  id?: number;
  name: string;
  type: "tcp" | "icmp";
  target: string;
  intervalSec?: number;
  timeoutSec?: number;
  nodeId?: number;
  enabled?: number;
}

export interface ServiceMonitorLimitsApiData {
  checkerScanIntervalSec: number;
  minIntervalSec: number;
  defaultIntervalSec: number;
  minTimeoutSec: number;
  defaultTimeoutSec: number;
  maxTimeoutSec: number;
}

// 整机连接数 + 连接保护 (plan 118): latest 5 s sample of the node agent (or the
// 妙妙屋 Helper of a shared landing server). Absent/null = unknown.
export interface MachineConnsView {
  total: number;
  tcp: number;
  udp: number;
  established: number;
  timeWait: number;
  closeWait: number;
  otherTcp: number;
}

export interface MachineProtectView {
  owner: "flvx" | "mmwx";
  enabled: boolean;
  maxTotal: number | null;
  twBuckets?: number | null;
  closeWaitSeconds?: number | null;
  blocking: boolean;
  droppedTotal: number;
  ports?: number;
  error?: string;
  mmwxStatus?: "ok" | "stale" | "missing";
}

export interface MachineView {
  conns?: MachineConnsView;
  protect?: MachineProtectView;
  updatedAt: number;
}

export interface MonitorNodeApiItem {
  id: number;
  inx: number;
  name: string;
  status: number;
  version?: string;
  updatedTime: number;
  machine?: MachineView | null;
}

export interface MonitorNodeMetricsApiItem extends MonitorNodeApiItem {
  cpuUsage: number;
  memoryUsage: number;
  diskUsage: number;
  netInSpeed: number;
  netOutSpeed: number;
  netInBytes: number;
  netOutBytes: number;
  uptime: number;
  tcpConns: number;
  load1: number;
}

export interface MonitorTunnelApiItem {
  id: number;
  inx: number;
  name: string;
  status: number;
  updatedTime: number;
}

export interface MonitorPermissionApiItem {
  id: number;
  userId: number;
  fullAccess: number;
  createdTime: number;
}

export interface MonitorAccessApiData {
  allowed: boolean;
  fullAccess?: boolean;
  reason?: string;
}

export interface NodeGroupApiItem {
  id: number;
  name: string;
  description: string;
  color: string;
  inx: number;
  createdTime: number;
  updatedTime?: number;
  nodeCount: number;
}

export interface NodeGroupMutationPayload {
  id?: number;
  name: string;
  description?: string;
  color?: string;
  inx?: number;
}

export interface NodeTagApiItem {
  id: number;
  name: string;
  color: string;
  createdTime: number;
  nodeCount: number;
}

export interface NodeTagMutationPayload {
  id?: number;
  name: string;
  color?: string;
}

export interface OfflineDeployPayload {
  panelAddr: string;
  secret: string;
  nodeName: string;
  amd64Download: string;
  arm64Download: string;
}

// 用户流量历史项
export interface UserQuotaHistoryItem {
  id: number;
  periodType: "daily" | "monthly";
  periodKey: number; // YYYYMMDD 或 YYYYMM
  usedBytes: number;
  inFlowBefore: number;
  outFlowBefore: number;
  inFlowGB: string;
  outFlowGB: string;
  usedGB: string;
  resetTime: number;
  createdTime: number;
  resetReason?: string;
}

export interface TrafficHistoryItem {
  id: number;
  userId: number;
  userName: string;
  periodKey: number; // YYYYMM
  inFlow: number;
  outFlow: number;
  usedBytes: number;
  createdTime: number;
}

export interface SystemUpgradeCapabilityApiData {
  capable: boolean;
  reasons: string[];
  deployDir: string;
  backendContainer: string;
}

export interface SystemUpgradeReleaseApiItem {
  version: string;
  name: string;
  publishedAt: string;
  prerelease: boolean;
  channel: "stable" | "dev";
}

export interface SystemUpgradeVersionApiData {
  currentVersion: string;
  latestVersion: string;
  hasUpdate: boolean;
  channel: "stable" | "dev";
  reason?: string;
  capability: SystemUpgradeCapabilityApiData;
}

export interface SystemUpgradeCheckApiData extends SystemUpgradeVersionApiData {
  releases: SystemUpgradeReleaseApiItem[];
}

export interface SystemUpgradeRunApiData {
  version: string;
  channel: "stable" | "dev";
  composeAsset: string;
  helperContainer: string;
  backendImageId: string;
  message: string;
}

// ─── Payment & Shop ──────────────────────────────────────────────────

export interface OrderApiItem {
  id: number;
  orderNo: string;
  userId: number;
  userName: string;
  productId: number;
  productName: string;
  productType: string;
  amount: number;
  payCurrency: "BALANCE" | "USDT" | "YIPAY";
  status: number;
  payTime: number;
  payUrl: string;
  payAddress: string;
  txHash: string;
  createdAt: number;
  [key: string]: unknown;
}

export interface PaymentChannelItem {
  id: number;
  channel: string;
  config: string;
  enabled: number;
}

export interface PayOrderResult {
  payUrl: string;
  payAddress: string;
  payAmount: string;
  orderNo: string;
}

// ─── Billing ─────────────────────────────────────────────────────────

export interface RedeemCodeItem {
  id: number;
  code: string;
  type: "plan" | "balance";
  planId?: number;
  durationDays?: number;
  amountCents?: number;
  isActive: number;
  usedByUserId?: number;
  usedByUsername?: string;
  usedAt?: number;
  startsAt?: number;
  expiresAt?: number;
  createdAt: number;
}

export interface DiscountCodeItem {
  id: number;
  code: string;
  type: "percent" | "amount";
  value: number;
  maxUses: number;
  usedCount: number;
  planIds?: string;
  isActive: number;
  startsAt?: number;
  expiresAt?: number;
  createdAt: number;
}

export interface BalanceLogItem {
  id: number;
  userId: number;
  userName: string;
  amount: number;
  balanceBefore: number;
  balanceAfter: number;
  reason: string;
  createdTime: number;
}

export interface SubscriptionPackageApiItem {
  id: number;
  type: string;
  name: string;
  description: string;
  price: number;
  validityDays: number;
  trafficLimit: number;
  // portCount: number;
  speedLimit: number;
  maxRules: number;
  maxConnections: number;
  maxIPAccess: number;
  tunnelGroupIds: number[];
  autoRenew: number;
  sortOrder: number;
  enabled: number;
  shopVisible: number;
  autoBuyTrafficEnabled: number; // 标记为自动购流来源 (0/1)
  stock: number; // -1=不限，0=售罄，>0=剩余
  recommended: number; // 0=否，1=推荐
  createdAt: number;
  updatedAt: number;
}

// Plan 240: the node's local DNS cache (flvx-dns-cache), from the agent's last local check.
export interface NodeDNSCacheView {
  supported: boolean; // false = online agent without plan 240 (未知)
  mode?: "" | "dnsmasq" | "resolved" | "minimal" | "none";
  ok: boolean;
  reason?: string;
  checkedAt?: number;
}

export interface NodeDNSCacheEnsureResult {
  dnsCache?: NodeDNSCacheView | null;
  summary?: string;
  output?: string;
}
