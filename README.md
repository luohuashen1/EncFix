# EncFix 编码统一工具

将混合 GB2312/GBK 与 UTF-8 编码的工程目录统一重编码为目标编码。默认输出到**全新的目录**，源工程只读、绝不修改；也可选择**原地转换**（先自动完整备份，再只改写需要转换的文件）。另内置 clang-format，可在转换流程中按 `.clang-format` 全工程格式化，或单独执行「仅格式化」（同样先备份原工程）。

## 使用方法

### 图形界面
双击 `EncFix.exe`，按界面操作：
1. 选择「源工程目录」；「输出目录」可留空 —— 默认输出到源工程同级的 `<工程名>_<目标编码>` 目录（如 `my_project_utf8`）；
2. 选择目标编码（默认 UTF-8 无 BOM）；
3. 「规则」区可编辑跳过目录与扩展名白名单（每行一项），点「重置默认」恢复；
4. 如需原地转换：勾选「原地转换（先自动备份原工程，再修改源文件）」，此时输出目录被禁用；
5. 「格式化」区可选：勾选「按 .clang-format 格式化工程文件」，在转换完成后（或原地转换完成后）对工程文件执行格式化；「配置文件」可留空（自动使用工程目录的 `.clang-format` 或内置默认风格），也可浏览选择自定义 `.clang-format`；「格式化扩展名」每行一项，可点「重置默认」恢复；
6. 点「开始转换」，实时查看日志（下方进度条显示当前阶段、已完成/总数与百分比）；完成后可「导出报告」。
7. 也可点「仅格式化」：先完整备份原工程，再把工程文件原地格式化（不改变文件编码），完成后显示备份目录与统计。

进度条按阶段显示：备份阶段为滚动（不确定进度），转换与格式化阶段为确定进度（如 `转换中 3/10（30%）` 与百分比）；取消后显示「已停止」，出错时显示「出错」。

输出目录若已存在且非空，工具会自动改在 `xxx_1`、`xxx_2`… 中输出，绝不覆盖既有文件。

### 原地转换（修改源工程）
勾选 GUI 复选框或命令行加 `-inplace`：
- **先完整备份**：转换开始前把整个源工程（含 `.git`、`node_modules` 等全部文件）复制到源工程同级的 `<工程名>_backup_<年月日>_<时分秒>` 目录；备份失败则不修改源工程；同名备份目录已存在时自动追加 `_1`、`_2`…；
- 只改写**需要转换的白名单文本文件**：已是目标编码/纯 ASCII/无法识别编码/转换失败的文件均保持原样；白名单外文件不动；跳过目录不动；
- 被改写的文件采用「临时文件 + 原子改名」写入，保留原文件权限；中途停止不回滚已改文件，可用备份目录恢复。

### 格式化（clang-format）
内置 clang-format 19.1.5，打包在 exe 内部，**无需单独安装**；命令行可用 `-format-exe` 指定外部 clang-format 程序覆盖内置版本。内嵌的 clang-format 来自 LLVM Project（Apache-2.0 with LLVM Exceptions），许可证见 `third_party/llvm/LICENSE.TXT` 与 `THIRD_PARTY_NOTICES.md`。
- **风格来源优先级**：`-format-config` / 界面选择的配置文件 > 源工程目录下的 `.clang-format` 或 `_clang-format` > 内置默认风格（默认风格内置在 exe 中）。
- **默认格式化的扩展名**：`.c .h .cc .cpp .cxx .hpp .hxx .cu .cuh .m .mm .java .js .ts .cs .proto`（界面/命令行可覆盖）。
- **执行顺序**：转换流程中先完成编码转换，再对目标工程目录格式化（输出目录模式 → 输出目录；原地转换 → 源工程，此时已有备份）。转换被取消或失败时不执行格式化。
- **独立「仅格式化」**：先完整备份源工程到同级 `<工程名>_backup_<年月日>_<时分秒>`，再原地格式化源工程白名单扩展名的文件；不改变文件编码（如 GBK 文件保持 GBK 字节）。
- 只改写 clang-format 输出与原文不同的文件（临时文件 + 原子改名）；跳过目录沿用转换的跳过目录列表；单个文件格式化失败时记录为「格式化失败」并保留原文件，其余文件继续。
- 格式化需要完整 `.clang-format` 风格，故读取并保留中文路径；配置缺失/无效等错误会使本次操作以错误结束（原地模式可用备份恢复）。

### 报告
GUI 点「导出报告」或命令行带 `-report` 时，只需指定一个**输出目录**，文件名自动生成为 `<工程目录名>_<年月日>_<时分秒>.md`（如 `my_project_20260905_153012.md`）；同名文件已存在时自动追加 `_1`、`_2`…，绝不覆盖。报告为 Markdown 格式（UTF-8，无 BOM）。原地转换报告会记录「模式：原地转换」与备份目录路径。
若执行了格式化，报告会追加「格式化」章节：风格来源/配置文件、已格式化/无需格式化/格式化失败统计，以及逐文件结果表。仅格式化模式的报告标题为「EncFix 格式化报告」。

### 命令行
```
EncFix.exe convert -src D:\proj -target utf-8
EncFix.exe convert -src D:\proj -out D:\proj_utf8 -target gbk -report D:\reports
EncFix.exe convert -src D:\proj -inplace -target utf-8
EncFix.exe convert -src D:\proj -target utf-8 -add-ext .vue,.tsx -skip-dirs tmp
EncFix.exe convert -src D:\proj -inplace -target utf-8 -format
EncFix.exe convert -src D:\proj -inplace -target utf-8 -format -format-config D:\style\.clang-format
EncFix.exe format -src D:\proj -report D:\reports
EncFix.exe format -src D:\proj -format-ext .c,.h -skip-dirs build
```

参数：
| 参数 | 说明 |
|---|---|
| `-src` | 源工程目录（必填） |
| `-out` | 期望输出目录（可选；省略时默认输出到源工程同级 `<工程名>_<目标编码>`，如 `my_project_utf8`）。与 `-inplace` 互斥 |
| `-inplace` | 原地转换：先自动备份源工程到同级 `<工程名>_backup_<时间>` 目录，再只改写需要转换的白名单文本文件。与 `-out` 互斥 |
| `-target` | `utf-8`（默认）/ `gbk` / `gb2312`（等同 gbk） |
| `-report` | 可选，报告输出目录（不存在则自动创建）；文件名自动生成为 `<工程目录名>_<年月日>_<时分秒>.md` |
| `-add-ext` | 追加参与转换的扩展名，逗号分隔，可重复 |
| `-skip-dirs` | 追加跳过目录名，逗号分隔，可重复 |
| `-format` | （convert）转换完成后按 `.clang-format` 格式化目标工程文件 |
| `-format-config` | （convert/format）指定 `.clang-format` 配置文件；省略时依次使用工程目录 `.clang-format`/`_clang-format`、内置默认风格 |
| `-format-exe` | （convert/format）指定外部 clang-format 程序路径；省略时使用内嵌 clang-format |
| `-format-ext` | （convert/format）格式化扩展名，逗号分隔，可重复；指定后覆盖默认扩展名列表 |

`format` 子命令（仅格式化，先完整备份原工程再原地格式化）：
| 参数 | 说明 |
|---|---|
| `-src` | 源工程目录（必填） |
| `-format-config` | 同 convert |
| `-format-exe` | 同 convert |
| `-format-ext` | 同 convert |
| `-skip-dirs` | 追加跳过目录名，逗号分隔，可重复 |
| `-report` | 可选，报告输出目录 |

退出码：0 成功；1 运行期错误；2 用法错误。

## 识别规则
按 BOM → ASCII → 严格 UTF-8 → GBK 回环 依次判定；无法识别按二进制原样复制。
纯 ASCII 与已是目标编码的文件无需转换；白名单外文件一律原样复制（原地模式下白名单外文件不动）。

## 许可证
本项目采用 [MIT + No Capture License (MITNC-1.1)](LICENSE)（源可用许可，非 OSI 开源许可）。内嵌的第三方 clang-format 仍遵循 LLVM 的 Apache-2.0 with LLVM Exceptions，详见 `THIRD_PARTY_NOTICES.md`。
