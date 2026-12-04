# 392 — 探针 月付价格标签改橘红

User 12-04 ~22:40 TW: 探针的月付标签（天蓝）跟绿色天数标签看起来太像，要换一个跟绿色差别大的颜色（不要蓝色）。
看过候选图 http://104.145.236.29:8791/probe-month-color/ 后选 **B 橘红**；其余几版（现在的天蓝、A 橘色、C 玫红、D 黄色）也都可以，要求都保存下来，以后可以换。

## 改动
- `vite-frontend/src/probe/tags.tsx` `CYCLE_TONE.month`：sky → 橘红
  浅色 `bg #ffe4d6 / text #d9480f`，深色 `bg rgba(140,40,10,0.45) / text #ff9e6e`。
- 其余候选的 class 字符串写在同一处注释里（换色 = 改一行）；候选图源文件 `/root/mmwx-preview/probe-month-color/mock.html`。
- 年付紫色、季付、半年付、天数标签都不变。只改前端，无 DB、无 OTA。

## Tasks
- [x] 候选图（1×，浅色 + 深色）给用户挑
- [x] tags.tsx 改成 B 橘红，其余候选留注释
- [x] 随 fork.205 发布（12-05 01:38 TW，plan 394），生产截图确认：17 个月付标签浅色 / 深色都是橘红，年付紫色、天数标签不变 → http://104.145.236.29:8791/fork205/
