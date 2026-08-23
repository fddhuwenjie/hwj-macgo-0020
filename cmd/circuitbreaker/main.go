package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hwj-macgo-0020/application"
)

func main() {
	selfCheck := flag.Bool("self-check", false, "执行离线自检")
	dataDir := flag.String("data-dir", "./data", "本地数据目录")
	flag.Parse()
	if !*selfCheck {
		fmt.Println("circuitbreaker library initialized")
		return
	}
	if err := runSelfCheck(*dataDir); err != nil {
		fmt.Fprintf(os.Stderr, "self-check failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("self-check passed")
}

func runSelfCheck(dataDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tmpDir, err := os.MkdirTemp("", "cb-selfcheck-*")
	if err != nil {
		return fmt.Errorf("创建临时目录: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	cfg := DefaultConfig()
	cfg.DataDir = filepath.Join(tmpDir, filepath.Base(dataDir))
	if err := cfg.Prepare(); err != nil {
		return fmt.Errorf("准备本地存储: %w", err)
	}
	if err := application.SelfCheck(ctx); err != nil {
		return fmt.Errorf("应用自检: %w", err)
	}
	return nil
}
