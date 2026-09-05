# EncFix 编码统一工具

将混合 GB2312/GBK 与 UTF-8 编码的工程目录统一重编码为目标编码，输出到**全新的目录**，源工程只读、绝不修改。

## 使用方法

### 图形界面
双击 `EncFix.exe`，按界面操作：
1. 选择「源工程目录」（只读）与「输出目录」；
2. 选择目标编码（默认 UTF-8 无 BOM）；
3. 「规则」区可编辑跳过目录与扩展名白名单（每行一项），点「重置默认」恢复；
4. 点「开始转换」，实时查看日志；完成后可「导出报告」。

输出目录若已存在且非空，工具会自动改在 `xxx_1`、`xxx_2`… 中输出，绝不覆盖既有文件。

### 命令行
```
EncFix.exe convert -src D:\proj -out D:\proj_utf8 -target utf-8
EncFix.exe convert -src D:\proj -out D:\proj_utf8 -target gbk -report report.txt
EncFix.exe convert -src D:\proj -out D:\proj_utf8 -add-ext .vue,.tsx -skip-dirs tmp
```

参数：
| 参数 | 说明 |
|---|---|
| `-src` | 源工程目录（必填，只读） |
| `-out` | 期望输出目录（必填；非空时自动用 `_1`、`_2`…） |
| `-target` | `utf-8`（默认）/ `gbk` / `gb2312`（等同 gbk） |
| `-report` | 可选，UTF-8 文本报告路径 |
| `-add-ext` | 追加参与转换的扩展名，逗号分隔，可重复 |
| `-skip-dirs` | 追加跳过目录名，逗号分隔，可重复 |

退出码：0 成功；1 运行期错误；2 用法错误。

## 识别规则
按 BOM → ASCII → 严格 UTF-8 → GBK 回环 依次判定；无法识别按二进制原样复制。
纯 ASCII 与已是目标编码的文件无需转换；白名单外文件一律原样复制。
