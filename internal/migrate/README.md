# Migrate

migrate 包用于存放数据迁移脚本和迁移任务。

当前任务（按顺序）：

1. `legacy_data_migrate` — 老库的数据/结构迁移（表/列/索引重命名、值回填、废弃列删除），新库与已迁移库上是 no-op；
2. `baseline_schema` — 初始化建表，纯 DDL，最终形态的 `CREATE TABLE/INDEX/TRIGGER IF NOT EXISTS`；
3. `record_version` — 写入 schema 版本，必须排在最后。

新增 schema 变更时新增一个 `migrate_*.go` 任务，不要再往 `baseline_schema.sql` 里追加。

## 命名规范

代码文件命名按照：迁移任务使用 `migrate_` 前缀。

## 选主

集群模式下只会有一个执行迁移的实例，避免并发处理产生冲突。

## 版本升级路线

migrate 任务结束后将在 version 数据库写入版本号。

`MigrationFloor` 表示升级到此版本最少需要升级的版本号。

通常不需要更新 `MigrationFloor`，只有在 migrate 任务有变更（新增/删除）时，才将 `MigrationFloor` 更新为上一个 Release 版本号。
