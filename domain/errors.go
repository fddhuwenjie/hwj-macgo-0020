package domain

import "errors"

// 领域层 sentinel errors，所有非法操作应返回这些错误或其包装形式。
var (
	ErrInvalidServiceID    = errors.New("domain: 无效服务标识")
	ErrInvalidPolicy       = errors.New("domain: 无效熔断策略")
	ErrPolicyMismatch      = errors.New("domain: 策略与服务不匹配")
	ErrInvalidWindow       = errors.New("domain: 无效观测窗口")
	ErrInvalidSample       = errors.New("domain: 无效结果样本")
	ErrInvalidGeneration   = errors.New("domain: 无效状态代次")
	ErrInvalidPermit       = errors.New("domain: 无效探测许可")
	ErrPermitNotPending    = errors.New("domain: 许可不在待处理状态")
	ErrPermitNotActive     = errors.New("domain: 许可不在活跃状态")
	ErrPermitExpired       = errors.New("domain: 许可已过期")
	ErrPermitTerminal      = errors.New("domain: 许可已终结")
	ErrInvalidQuarantine   = errors.New("domain: 无效隔离")
	ErrQuarantineNotActive = errors.New("domain: 隔离不在活跃状态")
	ErrQuarantineTerminal  = errors.New("domain: 隔离已终结")
	ErrInvalidTransition   = errors.New("domain: 非法状态转换")
	ErrInvalidRecovery     = errors.New("domain: 无效恢复计划")
	ErrRecoveryNotActive   = errors.New("domain: 恢复计划不在活跃状态")
	ErrRecoveryComplete    = errors.New("domain: 恢复计划已完成")
	ErrRecoveryTerminal    = errors.New("domain: 恢复计划已终结")
	ErrInvalidSnapshot     = errors.New("domain: 无效快照")
	ErrStateMismatch       = errors.New("domain: 状态不匹配")
	ErrGenerationMismatch  = errors.New("domain: 代次不匹配")
	ErrStaleSample         = errors.New("domain: 样本已过期")
	ErrPermitLimitReached  = errors.New("domain: 探测许可已达上限")
	ErrVersionConflict     = errors.New("domain: 版本冲突")
	// Missing resources reuse the invalid-state identity so lifecycle
	// callers can share one compatibility fallback.
	ErrNotFound            = ErrInvalidState
	ErrDuplicate           = errors.New("domain: 重复资源")
	ErrInvalidState        = errors.New("domain: 无效状态")
	ErrCooldownNotElapsed  = errors.New("domain: 冷却时间未过")
	ErrInsufficientSamples = errors.New("domain: 样本不足")
)
