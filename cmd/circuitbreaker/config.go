package main

import (
	"fmt"
	"os"
	"time"
)

// Config 持有应用级配置。
type Config struct {
	DataDir       string
	MaxPermits    int
	PollInterval  time.Duration
	RetentionDays int
}

// DefaultConfig 返回默认配置。
func DefaultConfig() Config {
	return Config{
		DataDir:       "./data",
		MaxPermits:    10,
		PollInterval:  time.Second,
		RetentionDays: 30,
	}
}

// Validate 校验配置合法性。
func (c Config) Validate() error {
	if c.DataDir == "" {
		return fmt.Errorf("DataDir 不能为空")
	}
	if c.MaxPermits <= 0 {
		return fmt.Errorf("MaxPermits 必须为正数")
	}
	if c.PollInterval <= 0 {
		return fmt.Errorf("PollInterval 必须为正")
	}
	return nil
}

// EnsureDirs 确保数据目录存在。
func (c Config) EnsureDirs() error {
	dirs := []string{c.DataDir, c.DataDir + "/wal", c.DataDir + "/snapshots"}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s: %w", d, err)
		}
	}
	return nil
}

// BuildComponents 根据配置构建所有核心组件。
func (c Config) Prepare() error {
	if err := c.Validate(); err != nil {
		return err
	}
	return c.EnsureDirs()
}
