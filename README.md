# hwj-macgo-0020 熔断状态历史库

该项目实现一个离线可运行的 Go 熔断状态历史库，管理服务标识、观测窗口、状态代次、探测许可和转换记录。

## 构建与测试

```bash
go build ./...
go test ./...
go test -race ./...
go vet ./...
go run ./cmd/circuitbreaker --self-check
```

## 目录结构

- cmd：可执行入口和离线自检
- domain：聚合、值对象、状态机、领域错误
- application：用例编排、事务边界、幂等
- repository：仓储接口和本地实现
- journal：写前日志
- recovery：快照与日志重放
- scheduler：后台任务调度
- query：过滤、排序、分页
- audit：审计事件和导出校验
- internal/clockidcodec：时钟、标识和编码

## 说明

所有聚合均带稳定标识、版本号、创建时间和更新时间；跨聚合写入由应用层事务统一提交。
