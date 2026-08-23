package repository

import (
	"context"
	"time"

	"hwj-macgo-0020/domain"
)

// Repository 仓储接口，定义聚合和策略的持久化操作。
type Repository interface {
	// SaveAggregate 保存聚合（带乐观锁）。
	SaveAggregate(ctx context.Context, agg *domain.CircuitAggregate) error
	// LoadAggregate 加载聚合（返回深拷贝）。
	LoadAggregate(ctx context.Context, svcID domain.ServiceID) (*domain.CircuitAggregate, error)
	// SavePolicy 保存熔断策略。
	SavePolicy(ctx context.Context, policy domain.CircuitPolicy) error
	// LoadPolicy 加载熔断策略。
	LoadPolicy(ctx context.Context, svcID domain.ServiceID) (domain.CircuitPolicy, error)
	// DeleteService 删除服务及其所有关联数据。
	DeleteService(ctx context.Context, svcID domain.ServiceID) error
	// ListServices 列出所有已注册的服务ID。
	ListServices(ctx context.Context) ([]domain.ServiceID, error)
	// SnapshotState 返回当前仓储状态的快照描述。
	SnapshotState() map[string]interface{}
}

// FSRepository 文件系统仓储接口。
type FSRepository interface {
	Repository
	// Flush 将内存状态刷写到文件系统。
	Flush(ctx context.Context) error
	// Reopen 重新打开目录（用于恢复后重建）。
	Reopen(ctx context.Context) error
	// Close 关闭仓储，释放资源。
	Close(ctx context.Context) error
}

// ErrNotFound 仓储层未找到错误。
var ErrNotFound = domain.ErrNotFound

// ErrVersionConflict 乐观锁版本冲突。
var ErrVersionConflict = domain.ErrVersionConflict

// ErrCorrupted 数据损坏。
var ErrCorrupted = RepoErrDecoding

// VersionedEntry 带版本的存储条目。
type VersionedEntry struct {
	Key     string
	Version int64
	Data    []byte
}

// Clock 仓储使用的时钟接口（避免循环依赖）。
type Clock interface {
	Now() time.Time
}
