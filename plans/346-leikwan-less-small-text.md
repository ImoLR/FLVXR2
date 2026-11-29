# 346 — 利群汇聚：少一点小字，说明收进 ⓘ（同 plan 341 的设计；预览构建，只截图不发布）

Branch `feature/3.0.27-346-leikwan-less-small-text` (worktree /root/projects/flvxx/flvxx-346) from
`feature/3.0.27-344-app-phone-entry-one` @ dc8d9cf8 (= fork.187 + plan 344). Frontend only. **Build + screenshots only —
no tag, no release, no prod writes.** Run dir `/root/flvx-workers/runs/leikwan-less-small-text/`. Claude xhigh.

## Why (user, 2026-11-30 ~00:20 TW)
「之前有一个设计是减少页面上显示那种小字的提示…转发面板大部分已经实现了。利群汇聚也实现这个设计吧…尽量摆在那种感叹号里面
之类的，这样整个界面就很清爽很干净。」 → plan 341's design (fork.186: 隧道/转发 small-text cut, ⓘ HelpTip, flow strip) on
the whole 利群汇聚 page.

## Rules (binding, from plan 341)
- (a) needed to fill a field right / warns about a consequence → keep, ≤ 1 short line (the long version goes into a ⓘ);
  (b) nice-to-know → ⓘ next to the label, text kept word for word; (c) repeats the label / obvious / stale → delete.
- Reuse `components/help-tip.tsx` (HelpTip / TipLabel / TipLines) and `components/flow-strip.tsx` (same collapse rule).
- No behaviour / field / validation / API / order / colour / layout change beyond removing or moving text.
  ⚠ admin-attention markers, statuses, data values, error texts, placeholders, texts already inside a popover / title,
  confirm-dialog bodies (they ARE the consequence text) and the 手机本地 first-run cards / sheets (already behind a tap)
  are not counted.

## Inventory (file:line on dc8d9cf8, `pages/leikwan/panel/` unless noted)

### 页面 — 管理员 (admin-page.tsx; desktop = 电脑, H5 = 手机)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| A1 | admin-page:1265 | 利群专线的转发、授权、入口机都在这一页，不进隧道页和转发页 | desktop header | b | 流程条 sentence (word for word) |
| A2 | admin-page:1094 | 在隧道页确认删除（可选连利群转发一起删） | 旧管道 with a tunnel | a | unchanged (1 line, tells where to act) |
| A3 | admin-page:1155 | 取消后这个用户看不到利群汇聚，利群汇聚订阅里的利群节点会消失 | desktop 取消授权 armed | a | unchanged (consequence) |
| A4 | admin-page:1384 | 转发数、流量、到期跟用户自己的走；授权只选主入口和备线开关。 | desktop 授权 card | b | ⓘ 授权 |
| A5 | admin-page:1432 | 分组里还没有节点：在服务器页把节点拉进这个组 | no 入口机 | a | unchanged (empty state + fix) |
| A6 | admin-page:1436 | 点一台看主机快照：厂商版本、更新锁、日志快切、首包合并，还有面板接管。 | desktop 入口机 card | b | ⓘ 入口机 |
| A7 | admin-page:1936 | 取消后利群汇聚订阅里的利群节点会消失 | H5 取消授权 armed | a | unchanged |
| A8 | admin-page:1947 | 授权后，用户侧边栏才出现「利群汇聚」。 | H5 授权 tab | b | ⓘ next to 授权用户 (+ A4) |
| A9 | admin-page:1959 | 加入口机 = 在服务器页把节点拉进这个组 | H5 入口机 tab | b | ⓘ after the 分组 pill (+ A6) |
| A10 | admin-page:1546 / phone-entry:301 | 主入口 X 不支持 预热池、日志快切（利群客户端是稳定版） (「说明」 row) | H5 rule ＋ with limits | b | ⓘ after the 「入口不支持」 pill |
| A11 | rule-latency:154 | 入口机 → 利群专线出口 N ms（UDP · …）+ 专线出口 → 落地 N ms（落地机 ping，每分钟） | H5 rule ＋ 到落地 (admin + user) | b | ⓘ after the 到落地 tag |

### 授权 / 换主入口 dialog (grant-dialog.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| G1 | grant-dialog:515 | 从节点分组「利群入口」里选；离线的入口不能选 | always (主入口) | b | ⓘ 主入口 |
| G2 | grant-dialog:591 | 只在这台手机上生效：面板里的主入口还是 X，电脑和别的设备照常走它。这台手机上的利群转发改走 127.0.0.1:端口（复制链接；这时生成的订阅也是手机本地的）。 | App, 手机本地 picked | b | ⓘ after the 「只在这台手机」 pill (the preview right below always shows the server's own note 「手机本地只在这台手机上生效…」, so the violet box only repeated it) |
| G3 | grant-dialog:606 | 手机本地还没连接… / 去连接 | App, not connected | a | unchanged (state + action) |
| G4 | grant-dialog:629 / 638 | 这台手机换回 X：面板不用改。/ 这台手机也换到这个服务器入口。 + keep note | App switch back | a | unchanged |
| G5 | grant-dialog:644 | 现在的主入口 X 离线：… | entry offline | a | unchanged (red) |
| G6 | grant-dialog:650 | 换主入口后，这个用户所有利群转发的地址都改成 host:端口 （共 N 条）。利群那边不用改；用户刷新订阅或重新复制链接即可。+ 旧入口 sentence | entry changed | a | N 条利群转发的地址改成 host:端口，用户刷新订阅或重新复制链接即可。+ 旧入口 sentence; 「利群那边不用改」 → ⓘ |
| G7 | grant-dialog:180 | 按新入口的利群客户端和面板接管的设置算（跟主机同步用的是同一套规则）。 | preview with changes | b | ⓘ 换到 X 后 |
| G8 | grant-dialog:675 | 开：…每条利群转发都自动带一条备线…；关：自动备线删掉（导入时链接的现有备线不动）。 | always | b | ⓘ 备线 switch; when an existing 开 is switched 关: one short a-line 关掉后保存会删掉自动备线 |
| G9 | grant-dialog:683 | 名额是整个利群账号共用的；授权时不扣，添加转发时才扣。 | 修改授权 | b | ⓘ after the 名额 pill |
| G10 | grant-dialog:686 | 利群转发数和到期跟用户：利群转发数在用户编辑里设，不占总转发数；用户到期后不能再添加。 | 修改授权 | b | same ⓘ |
| G11 | grant-dialog:689 | 备用入口：暂不做（以后再定）。 | 修改授权 | c | — (stale dev note) |

### 编辑专线 dialog (line-dialog.tsx + backup-tunnel.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| L1 | line-dialog:199 | 端口转发 / 隧道转发 请用隧道页的「新增」 | always | b | ⓘ 隧道类型 |
| L2 | line-dialog:236 | 用户的入口在授权时指定 | always | b | ⓘ 入口 |
| L3 | line-dialog:239 | 这里没有入口可选，建隧道时不用管入口。所在隧道组：利群汇聚 | always | b | same ⓘ |
| L4 | line-dialog:245 | 单向：(上传+下载)×倍率；双向：(上传+下载)×倍率×2 | always | b | ⓘ 流量计算 |
| L5 | line-dialog:259 | 利群流量统计开了的入口机，计进用户总流量时乘这个倍率 | always | b | ⓘ 流量倍率 |
| L6 | line-dialog:274 | 只有管理员可见；第一步只保存和显示，主机文件第二步由 agent 生成 | always | b | ⓘ 利群加速 |
| L7 | line-dialog:282 | 只在这条专线的转发用到的主入口上跑，不是组里每台都开 | always | b | ⓘ 预热池 |
| L8 | line-dialog:321 | 百度云广州 A/B 中，结果出来再定 | always | b | ⓘ 突发余量 |
| L9 | line-dialog:372 | 新转发用新备线。已有的 N 条自动备线不会自己搬：保存后在列表点「按新备线重建」。导入时链接的 N 条备线不动。 | 备线隧道 changed | a | 已有 N 条自动备线不会自己搬：保存后点「按新备线重建」 + ⓘ (full) |
| L10 | line-dialog:383 | 只读：从入口机读到的，第一步不改主机 | 主机现值 | b | ⓘ 主机现值 |
| B1 | backup-tunnel:252 | 任意隧道都可以；备线出口 = 转发的落地 | always | b | ⓘ 备线隧道 |
| B2 | backup-tunnel:251 | 当前：X（在别的线路分组里） | selected in another group | a | unchanged (explains the empty field) |
| B3 | backup-tunnel:293 | 备线经主入口转发，用户地址不变。给用户开了备线时，面板在这条隧道上自动建一条…（转发「備線·转发号」，归管理员）。 | always | b | same ⓘ |
| B4 | backup-tunnel:148 | 备线入口离前置较远，切到备线时多绕这一段 | far | a | unchanged (amber) |

### 设置 (settings-modal.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| S1 | settings-modal:147 | API Token 只用于面板请求利群 API，保存后只显示掩码 | always | b | ⓘ 账号 / Token |
| S2 | settings-modal:167 | 还没有利群账号：添加 API Token 和服务 ID 后才能建专线和转发。 | no account | a | unchanged |
| S3 | settings-modal:219 | 只删面板保存的 Token，利群平台上的转发会保留；有专线或管道绑定时删不了。 | 删除 armed | a | unchanged |
| S4 | settings-modal:250 | 已保存的 Token 不会返回；留空保留原值。/ Token 仅用于面板请求利群 API，保存后只显示掩码。 | account form | c | — (placeholder 「••••••••（留空不变）」 / = S1) |
| S5 | settings-modal:288 | 全局一套，只读；每条专线只有开关和切回复查 | always | b | ⓘ 日志快切 · 触发条件 |
| S6 | settings-modal:315 | 每台入口机自己的首包合并值在「入口机」里看；加入口机 = 在服务器页把节点拉进分组「利群入口」。 | always | b | ⓘ 其他全局设置 |
| S7 | settings-modal:331 | 打开后，利群转发只在转发主人的主入口机上能连；换主入口后旧入口保留到刷新订阅或 24 小时。个别转发可在转发行设成「所有入口可用」。 | always (switch saves at once) | a | 打开后，利群转发只在转发主人的主入口机上能连。 + ⓘ (rest) |

### 订阅 dialog (sub-dialog.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| U1 | sub-dialog:241 | 这台手机的入口是手机本地。这条订阅跟主入口（X），用它的设备（比如电脑）照常走 X。 | App, 手机本地, sub = main | a | 这台手机走手机本地，这条订阅跟主入口 X。 + ⓘ (full) |
| U2 | sub-dialog:268 | 改这条的话，用这条订阅的其他设备刷新后也会变成 127.0.0.1。 | same | a | unchanged |
| U3 | sub-dialog:278 | 这是手机本地订阅：利群节点的地址是 127.0.0.1:端口，要在开着利群客户端的设备上用（比如装了 App 的手机）。 | local sub | a | 这是手机本地订阅：要在开着利群客户端的设备上用。 + ⓘ (full) |
| U4 | sub-dialog:307 | N 条手动落地的转发不能进订阅（面板没有它们的密码），这几条请用「复制链接」。 | manual rules | a | unchanged |
| U5 | sub-dialog:331 | 推荐用订阅：换入口时刷新订阅即可，不用改地址 | always | b | ⓘ under the QR |
| U6 | sub-dialog:335 | 客户端自动识别格式（Clash / Surge / sing-box / v2rayN …） / 格式：X（在「详细设置」里改） | always | b | one short line 「自动识别格式 / 格式 X · 最近拉取 …」 + same ⓘ (full) |
| U7 | sub-dialog:341 | 这是「X」的订阅：详细设置要用户自己在「订阅」页改。 | admin, other's sub | b | same ⓘ |

### 主机管理 drawer (host-drawer.tsx / host-manage.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| H1 | host-manage:434 | 漂移 = 有人在主机上手改了接管的文件；面板不会自动覆盖：看过差异后「按面板覆盖」，或「采用主机现值」把主机的值记进面板。 | drift | a | 漂移 = 主机上的文件被人手改了，面板不会自动覆盖。 + ⓘ (full) |
| H2 | host-manage:448 | （要重启日志快切或重新加载 nft，agent 只在台湾 02:00–06:00…执行） / （agent 下一轮检查时执行） | pending | b | ⓘ after the pending list |
| H3 | host-manage:526 | 先「采用主机现值」：面板记下这台现在的值（语义差异 0），再打开「面板接管」。 | not learned | a | 先「采用主机现值」，再打开「面板接管」。 + ⓘ (full) |
| H4 | host-manage:574 | 面板要写的值和主机现在的值逐个文件比（按语义，不比空格和顺序）。 | 差异 dialog | b | ⓘ in the header |
| H5 | host-manage:576 | 已接管：有差异的文件 agent 会写成面板的值。/ 还没接管：主机不会被改。 | 差异 dialog | a | unchanged (one line) |
| H6 | host-manage:584 | 这台自己的值（和专线默认不同，采用主机现值时记下） | overrides | b | 这台自己的值 + ⓘ (parenthesis) |
| — | host-drawer:* | 快照 / 版本 / 名额 rows | — | — | data, not counted |

### 添加利群转发 / 换落地 (rule-actions.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| R1 | rule-actions:887 | 最多约 33 个汉字（100 字节） | always | a | unchanged (field limit) |
| R2 | rule-actions:970 | 外部节点做落地：利群转发到这个节点的地址，链接里的服务器换成你的利群入口地址，其他不变。 | 外部节点 picked | b | ⓘ 落地 |
| R3 | rule-actions:995 | 还没有自己的落地节点：先到「我的节点」页新建一个 SS2022 节点（自己的密钥，别的转发用不了）。 | no landing | a | 还没有自己的落地节点：先到「我的节点」页新建一个 SS2022 节点。 + parenthesis → ⓘ 落地 |
| R4 | rule-actions:1007 | （授权时指定） | create | b | ⓘ 入口 |
| R5 | rule-actions:1037 | 名额已满… / 利群名额暂时满了，请联系管理员。 | full | a | unchanged |
| R6 | rule-actions:1045 | 换落地会改利群那边的目标；面板自动建的备线跟着换到新落地。入口地址不变。 | 换落地 form | b | ⓘ 落地 |
| R7 | rule-actions:584 | 入口地址不变；利群那边的目标和备线目标一起改到新落地。 | 待切换 → 换落地 confirm | b | ⓘ in the header |
| R8 | rule-actions:581 | 换落地后旧链接（旧密钥）立刻失效；… | same | a | unchanged (amber) |
| R9 | rule-actions:634 | 「只开主入口」现在是开的。/ …现在没开：所有入口本来都能连，这个设置先记着。 | 所有入口可用 confirm | a | unchanged |

### 诊断 (diagnose-modal.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| D1–D7 | diagnose-modal:1000–1047 | 7 section descriptions (这台手机连到入口机… / 在入口机上测… / 端内：… / 落地机上实测… / 落地机上测不到… / 落地机直连外网（可不看） / 经入口、走 FLVX 隧道…) | per section with items | b | ⓘ after each section title |
| D8 | diagnose-modal:624 | 全程 = 入口机 → 专线出口，利群客户端实测；端内 = 全程减入口段，到落地 = … | path strip | b | ⓘ after the 全程 / 到落地 pills (the 「N 分钟前」 age stays) |
| D9 | diagnose-modal:982 | 诊断超时，以下是已经完成的结果。 | timeout | a | unchanged |

### 普通用户页 (user-page.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| P1 | user-page:454 | 利群专线的转发在这里添加，跟「转发」页分开 | desktop header | b | 流程条 sentence |
| P2 | user-page:459 / 289 | 转发数、流量、到期跟账号走 (desktop slate pill / H5 line) | always | b | ⓘ after the grant chips |
| P3 | user-page:461 / 301 | 推荐用订阅：换入口时刷新订阅即可，不用改地址 | always | b | same ⓘ |
| P4 | user-page:504 | 点一条，只看这条专线的转发 | desktop 可用专线 | b | ⓘ 可用专线 |
| P5 | user-page:552 | 入口 = 你的主入口 IP : 利群端口；断线时自动走备线，地址不变 | desktop 我的利群转发 | b | ⓘ 我的利群转发 |
| P6 | user-page:91 | 主入口已从 X 换到 Y；旧地址最晚 … 停用… | grace | a | unchanged (amber) |

### 套餐流量 / 在线设备 (usage-parts.tsx)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| Q1 | usage-parts:316 | 利群后台的计费数，面板每 5 分钟读一次（只读）。时间都是台湾时间。 | desktop | b | ⓘ 套餐流量 |
| Q2 | usage-parts:491 | 只读。踢下线、恢复去利群后台。在线 = 最近 180 秒报到过。 | desktop | b | ⓘ 利群在线设备 |
| Q3 | usage-parts:564 | 只读。踢下线、恢复去利群后台。 | H5 | b | ⓘ 利群在线设备 |

### 手机本地 (phone-setup.tsx) + 管道进度 (../progress-modal.tsx, opened from 隧道页 旧管道)
| # | file:line | text (before) | shows | class | after |
|---|---|---|---|---|---|
| M1 | phone-setup:586 | 打开 App 时、或在换主入口里选手机本地时，马上连接。 | gear, auto on | b | ⓘ 打开 App 自动连接 |
| M2 | phone-setup:587 | 电池没设成「无限制」，自动连接不会跑。 | gear, auto on, battery restricted | a | unchanged |
| M3 | phone-setup:588 | 关着：要用手机本地时，在这里点「连接」。 | gear, auto off | b | same ⓘ |
| M4 | phone-setup:510 | 先填账号，再去设置电池；都好了自动连接。… | fix sheet | a | unchanged |
| X1 | progress-modal:170 | 仅在此窗口打开时检查，最长 60 秒。…需要入口 Agent 为 fork.45 或更新版本。 | always | b | ⓘ 管道变更进度 |

**Count: 88 → c 2 · b 56 · a 30** (a: 8 shortened to one line + ⓘ for the rest; most a-lines only show in a state — armed delete, offline, picked 手机本地, drift). Static count; the real visible
before / after numbers per screen are in the gallery captions (same DOM measure as plan 341: grey, ≤ 16.5 px, ≥ 4 CJK).

### Per tab / dialog
| Area | items | c 删 | b ⓘ | a 留（缩短） |
|---|---|---|---|---|
| 页面 · 管理员 (A1–A11) | 11 | 0 | 7 | 4 (0) |
| 授权 / 换主入口 (G1–G11) | 11 | 1 | 6 | 4 (1) |
| 编辑专线 + 备线隧道 (L1–L10, B1–B4) | 14 | 0 | 11 | 3 (1) |
| 设置 (S1–S7) | 7 | 1 | 3 | 3 (1) |
| 订阅 (U1–U7) | 7 | 0 | 3 | 4 (2) |
| 主机管理 (H1–H6) | 6 | 0 | 3 | 3 (2) |
| 添加转发 / 换落地 (R1–R9) | 9 | 0 | 4 | 5 (1) |
| 诊断 (D1–D9) | 9 | 0 | 8 | 1 (0) |
| 普通用户页 (P1–P6) | 6 | 0 | 5 | 1 (0) |
| 套餐流量 / 在线设备 (Q1–Q3) | 3 | 0 | 3 | 0 |
| 手机本地 ⚙ (M1–M4) | 4 | 0 | 2 | 2 (0) |
| 管道变更进度 (X1) | 1 | 0 | 1 | 0 |
| **Total** | **88** | **2** | **56** | **30 (8)** |

## Flow strip (yes)
Same component / rule as 341 (`flow-strip.tsx`, page key `leikwan`; open on the first visit, then one line
「ⓘ 利群汇聚是什么？」; own open / close remembered per account per page, localStorage in try/catch). Teal = 利群专线.
- user: `你的设备 → 入口机 你的主入口 → 利群专线 端内 → 落地 你的节点` ·
  「利群专线 = 管理员给你的线路；利群专线的转发在这里添加，接你自己的落地，跟「转发」页分开。」
- admin: `用户设备 → 入口机 主入口 → 利群专线 端内 → 落地 用户的节点` ·
  「利群专线 = 你建的线路，授权给用户；利群专线的转发、授权、入口机都在这一页，不进隧道页和转发页。」

## Tasks
- [x] Inventory (this table)
- [x] Components: SectionTitle / LkCardTitle `tip` (ⓘ glued to the title); FlowStrip page `leikwan` (+ teal tone)
- [x] admin-page (A1–A11), user-page (P1–P5), usage-parts (Q1–Q3), rule-latency (A11)
- [x] grant-dialog (G1–G11), line-dialog + backup-tunnel (L1–L10, B1–B3), settings-modal (S1–S7), sub-dialog (U1–U7)
- [x] host-manage (H1–H6), rule-actions (R2–R7), diagnose-modal (D1–D8), phone-setup (M1/M3), progress-modal (X1)
- [x] tsc 0 errors + build ok + eslint 0 problems on all 17 changed files
- [x] Lab on a prod-DB copy (isolated) + read-only prod page shots; gallery /leikwan-less-small-text/
- [x] Commit 7d9168cf, push, CI 46287499862 green; merged maintenance/3.0.27-fork.188-phone-entry (docs only, def65436)
- [x] Ledger row 346 (待发布, panel only, frontend); summary.md; DB copy + lab secret + binaries deleted
- [x] Released as fork.189 (plan 347): swap 11-30 04:55:20–04:55:27 TW, tag 3.0.27-fork.189 → 98ae5c26, checks ok

## Result (11-30 ~01:10 TW, build + screenshots only)
- Commit 7d9168cf (17 files, frontend only) + merge def65436 of the fork.188 release branch (plans 344/345 docs).
  CI 46287499862 green on 7d9168cf. tsc 0, `npm run build` ok, eslint 0 problems on all changed files.
- Follow-ups found on the screenshots, fixed before the commit: the strip wrapper's -mb cancelled Tailwind v4's
  space-y margin (no gap under the strip) → wrapper removed; a card-title ⓘ wrapped onto its own line when the chips
  were wide → ⓘ glued to the title (before the chips); G2 violet note duplicated the server's preview note → ⓘ.
- Gallery http://104.145.236.29:8791/leikwan-less-small-text/ (/root/mmwx-preview/leikwan-less-small-text/, 27 pairs +
  strip + ⓘ shots, 82 images). Measured grey helper text on the pairs: 89 places / 2901 chars → 12 / 356 (−88 % chars).
  Checks 26/26 (strip open → closed → toggle, no h-scroll at 390 / 360 / 1440, ⓘ tap + hover).
- How: pages 01–03 = both builds against the PROD API through a deny-by-default read-only proxy (only 8 read endpoints
  passed: config/get+list, leikwan usage / line / host / grant / account / rule list); dialogs, App mode (mocked bridge)
  and the user view = lab paneld on a prod-DB copy inside `unshare -n` (ports 18991–18993). Normal user = wings,
  granted in the copy + 2 admin 利群 forwards re-owned in the copy (labelled 「概念」: no prod user has a 利群 grant).
  诊断 only in the lab (no agents → hops fail; the section ⓘ still show). Lab scripts: runs/leikwan-less-small-text/lab.
- Not visible in any shot (state not present in data): H1 漂移 / H2 等待执行 / H3 未采用, A10 入口不支持, U1 (sub that follows the 主入口 while the phone is on 手机本地) on a
  phone, X1 管道变更进度 (only from the 隧道 page with an old pipe), L9 换备线隧道 warning, G8 off-warning.
