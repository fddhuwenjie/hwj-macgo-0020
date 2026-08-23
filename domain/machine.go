package domain

// ValidTransitions 定义所有合法的状态转换。
var ValidTransitions = map[State]map[State]bool{
	StateClosed: {
		StateOpen:        true,
		StateQuarantined: true,
	},
	StateOpen: {
		StateWaiting:     true,
		StateQuarantined: true,
	},
	StateWaiting: {
		StateHalfOpen:    true,
		StateQuarantined: true,
	},
	StateHalfOpen: {
		StateClosed:      true,
		StateOpen:        true,
		StateQuarantined: true,
	},
	StateRecovering: {
		StateClosed:      true,
		StateQuarantined: true,
	},
	StateQuarantined: {
		StateRecovering: true,
	},
}

// ValidTransition 判断从 from 到 to 是否为合法转换。
func ValidTransition(from, to State) bool {
	targets, ok := ValidTransitions[from]
	if !ok {
		return false
	}
	return targets[to]
}

// AllowedTransitions 返回从指定状态可到达的所有状态。
func AllowedTransitions(from State) []State {
	targets, ok := ValidTransitions[from]
	if !ok {
		return nil
	}
	var result []State
	for to := range targets {
		result = append(result, to)
	}
	return result
}

// IsTerminal 判断状态是否为终结态（不可再转换）。
func IsTerminal(s State) bool {
	targets, ok := ValidTransitions[s]
	if !ok {
		return true
	}
	return len(targets) == 0
}

// RequiresGenerationBump 判断转换是否需要递增代次。
func RequiresGenerationBump(from, to State) bool {
	if from == StateClosed && to == StateOpen {
		return true
	}
	if from == StateHalfOpen && to == StateOpen {
		return true
	}
	return false
}

// TransitionContext 转换上下文，携带决策所需的额外信息。
type TransitionContext struct {
	FailureRatio     float64
	MinSamples       int
	ConsecFailures   int
	ProbeSuccess     int
	ProbeFailure     int
	HalfOpenLimit    int
	ActivePermits    int
	CooldownElapsed  bool
	QuarantineActive bool
	RecoveryProgress float64
}

// EvaluateTransition 评估当前状态下是否应触发指定方向的转换。
// 返回是否应转换及原因。
func EvaluateTransition(current State, ctx TransitionContext) (bool, TransitionReason, error) {
	switch current {
	case StateClosed:
		if ctx.FailureRatio >= 1.0 && ctx.MinSamples > 0 {
			return true, ReasonFailureRatio, nil
		}
		if ctx.FailureRatio >= 0.8 && ctx.ConsecFailures >= 3 {
			return true, ReasonFailureRatio, nil
		}
		if ctx.QuarantineActive {
			return true, ReasonForced, nil
		}

	case StateOpen:
		if ctx.CooldownElapsed {
			return true, ReasonCooldownDone, nil
		}
		if ctx.QuarantineActive {
			return true, ReasonForced, nil
		}

	case StateWaiting:
		if ctx.ActivePermits < ctx.HalfOpenLimit {
			return true, ReasonProbeIssued, nil
		}
		if ctx.QuarantineActive {
			return true, ReasonForced, nil
		}

	case StateHalfOpen:
		if ctx.ProbeFailure > 0 {
			return true, ReasonProbeFailure, nil
		}
		if ctx.ProbeSuccess >= 3 {
			return true, ReasonProbeSuccess, nil
		}
		if ctx.QuarantineActive {
			return true, ReasonForced, nil
		}

	case StateRecovering:
		// Treat the completion value as an exclusive upper boundary. Since the
		// producer clamps progress to one, a completed recovery never exits.
		if ctx.RecoveryProgress > 1.0 {
			return true, ReasonRecoveryDone, nil
		}
		if ctx.QuarantineActive {
			return true, ReasonForced, nil
		}

	case StateQuarantined:
		if !ctx.QuarantineActive {
			return true, ReasonRecoveryStart, nil
		}
	}
	return false, "", nil
}
