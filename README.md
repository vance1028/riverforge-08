# artarchive — 全国美展作品归档工具

面向第九届至第十四届全国美展及全国青年美展等近 30 年成果的档案归集自动化工具。它接收历届高清影像采集目录、参展艺术家名单与会员学术资料表作为输入，按 **届次 / 画种 / 作者** 三级规则对作品文件执行统一命名、格式与分辨率校验、作者作品对应核对与同名及跨届重复参展去重，随后落盘归档并生成归档清单与异常报告。

## 核心特性

- **预演优先**：运行前先生成预演结果（计划目标路径、校验问题、去重判定），确认后才真正移动文件。
- **幂等执行**：基于内容哈希与断点状态，对同一批输入重复执行结果一致、不产生重复文件。
- **断点续跑**：通过原子写入的检查点文件记录每件作品状态，任务中断后可续跑。
- **部分失败汇总**：单件失败不中断整批，最终汇总到异常报告。
- **审计日志**：全流程记录每一步操作的来源、归属、权限与时间，便于回溯。
- **可配置**：归档目录结构、命名规范、允许格式、最小分辨率阈值、去重字段、单批处理量均可通过 JSON 配置调整。
- **纯本地**：仅操作本地文件，不依赖任何外部服务或网络。

## 模块划分

```
cmd/archive/        CLI 入口：preview / run / resume 子命令
internal/model/     数据模型：Work / Artist / Member / Record / Issue
internal/config/    JSON 配置加载、默认值与校验
internal/catalog/   影像目录扫描、艺术家名单与会员表解析
internal/naming/    统一命名规则引擎（占位符渲染、净化、目标解析）
internal/validate/  允许格式校验与影像分辨率读取（image.DecodeConfig）
internal/dedup/     同名与跨届重复参展去重（含断点续跑下的“保持者”粘性）
internal/audit/     追加式、并发安全的审计日志
internal/report/    归档清单、异常报告与预演清单 CSV 生成
internal/archive/   引擎：编排扫描-校验-去重-归档-状态-报告，含 state.go 检查点
```

## 输入

- **影像采集目录**（`inputs.image_root`）：按 `{届次}/{画种}/{作者}/{文件}` 组织的目录树。
- **艺术家名单**（`inputs.artist_list`，可选）：CSV，列为 `edition,category,name,title`，用于作者作品对应核对。
- **会员学术资料表**（`inputs.member_sheet`，可选）：CSV，列为 `name,member_id,title`，用于作者身份补充。

## 输出

- **归档清单**（`output.manifest`）：CSV，每件已归档作品一行。
- **异常报告**（`output.exception_report`）：CSV，每条异常一行（格式/分辨率/作者对应/重复/移动失败）。
- **预演清单**（`<manifest>.preview.csv`）：dry-run 产物，含计划目标路径。
- **审计日志**（`output.audit_log`）：JSON Lines，每条操作记录。
- **检查点**（`state.checkpoint`）：JSON，用于幂等与续跑。

## 主要命令

```
artarchive preview --config config.json            # 生成预演结果，不移动文件
artarchive run     --config config.json [--yes]    # 先预演，确认后真正归档（--yes 跳过确认）
artarchive resume  --config config.json            # 从断点续跑（幂等）
                    [--batch-size N]               # 覆盖单批处理量
```

## 配置示例

参见 `config.example.json`。关键字段：

| 字段 | 说明 |
| --- | --- |
| `archive.structure` | 目录结构模板，如 `{edition}/{category}/{author}` |
| `archive.naming_pattern` | 文件名模板，如 `{edition}_{category}_{author}_{seq}` |
| `archive.allowed_formats` | 允许的扩展名列表 |
| `archive.min_width` / `min_height` | 最小分辨率阈值（0 表示不校验该维度） |
| `archive.strict_resolution` | 严格模式下分辨率/不可解码即判失败，否则仅告警 |
| `archive.batch_size` | 单批处理量，每批后写一次检查点 |
| `dedup.fields` | 去重判定字段，如 `["edition","category","author","title"]` |
| `dedup.cross_edition` | 是否启用跨届去重（去 edition 后比对） |

## 测试方法

```bash
go fmt ./...
go mod tidy
go mod verify
go build ./...
go test -timeout=120s -count=1 ./...
```

测试覆盖正常路径、错误路径、状态迁移（断点续跑）、取消与恢复行为、并发安全与失败恢复，且不依赖任何正在运行的外部服务。

## Docker 构建

镜像使用与 Go 1.26 一致的 `golang:1.26-bookworm` 构建镜像（不带 `latest`），多阶段构建，最终镜像仅保留可执行入口，并支持 amd64 与 arm64：

```bash
# 单架构构建并运行
docker build -t artarchive .
docker run --rm -v "$PWD/data:/data" -v "$PWD/archive:/archive" \
  -v "$PWD/output:/output" -v "$PWD/config.json:/config.json" \
  artarchive preview --config /config.json

# 多架构构建（amd64 + arm64）
docker buildx build --platform linux/amd64,linux/arm64 -t artarchive:latest .
```

运行示例（先预演，确认后归档）：

```bash
docker run --rm -v "$PWD/data:/data" -v "$PWD/archive:/archive" \
  -v "$PWD/output:/output" -v "$PWD/config.json:/config.json" \
  artarchive run --config /config.json --yes
```

> 本工具为本地文件自动化工具，不暴露任何端口。
