# Migrate

migrate 包用于存放数据迁移脚本和迁移任务。

## 命名规范

- 一个迁移任务一个 `migrate_*.go` 文件；
- 任务名与文件名一致（`migrate_xxx.go` 的任务名是 `migrate_xxx`）；
- 任务名表达实际做了什么（例如 `migrate_drop_app_columns`），不要用笼统的垃圾桶名字；
- SQL 放在 `sql/<任务名>.sql`，每个任务的 SQL 必须幂等（`IF EXISTS` / 信息模式判断），
  删除任务记录后下次启动可重放；
- `record_version` 固定在 `version.go`，必须排在最后。

## 任务顺序

重命名类任务必须排在初始化建表之前，否则 `CREATE TABLE IF NOT EXISTS` 会先建出空的新表，
旧表就改不过来了；其余数据迁移任务在基表结构就位之后执行。

## 选主

集群模式下只会有一个执行迁移的实例，避免并发处理产生冲突。

## 版本升级路线

migrate 任务结束后将在 version 数据库写入版本号。

`MigrationFloor` 表示升级到此版本最少需要升级的版本号。

通常不需要更新 `MigrationFloor`，只有在 migrate 任务有变更（新增/删除）时，才将
`MigrationFloor` 更新为上一个 Release 版本号。
