# FORK — 上游同步纪律

基线：WeKnora v0.9.0，commit `7a3ca4990`。`upstream` =
`https://github.com/Tencent/WeKnora.git`（已验证连通）。

## 分支

- `origin/main`：Chainlake 开发主干。**不跟踪上游**，只接受 feature PR 与 sync PR。
- `feature/*`：功能分支。未合入前允许 rebase；合入后禁止改写历史。
- `sync/weknora-*`：专用同步分支。从 `origin/main` 建分支，merge 上游，打门禁，
  以 PR 合入。

## 同步流程（每次）

1. `git fetch upstream`，从 `origin/main` 建 `sync/weknora-<date>`。
2. `git merge upstream/main`（merge-based，保留合并点与冲突解决记录）。
3. 全量门禁：`go build ./...` + 相关单测 + 前端 `type-check` + `check-i18n`。
4. 回归重点：鉴权、RBAC、ingestion 队列、Agent 冒烟（notebook 问数一次）。
5. PR 描述记录：上游版本、冲突文件与解法、回归结果。合入后保留分支至下次同步成功。

## 回滚

同步 PR 出问题：revert merge commit。`sync/weknora-*` 分支保留备查。

## 本文件维护

每次同步更新"上次同步"记录：

| 日期 | 上游版本 | 同步分支 | 冲突数 | 门禁 | 备注 |
|---|---|---|---|---|---|
| — | v0.9.0（基线） | — | — | — | fork 起点，无同步 |
| 2026-11-23 | upstream/main @cf5306da8（基线之后 8 commits） | sync/weknora-20261123 | 0 | 全绿（go build/vet/单测/type-check/check-i18n） | 6 fix + 2 TOS 测试；与本地改动零文件重叠 |
| 2026-11-23 | upstream/main @032c67f30（cf5306da8 之后 8 commits） | sync/weknora-20261123-2 | 0 | 全绿（主/cli/client 三模块 build+vet+单测/type-check/check-i18n+useHighlight） | 8 fix（client/knowledge/cli/search/mcp/telegram 等）；与本地改动零文件重叠 |
| 2026-12-03 | upstream/main @2936e4404（032c67f30 之后 300 commits，含 v0.9.1） | sync/weknora-20261203 | 1 | 全绿（go build/vet/单测/type-check/check-i18n/spreadsheet 30+protectedImages 7） | document-preview.vue 1 hunk（二合一：分页跳转+上游 singleCsv/verified）；附带 registerTools 签名对齐；迁移仅 +000138 无本地冲突 |
