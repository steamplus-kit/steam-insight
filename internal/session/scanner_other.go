//go:build !windows && !darwin && !linux

package session

import "errors"

// runningProcesses 在没有进程列表能力的平台上返回「不支持」。
//
// 与「读不到」区分开：这是平台未接入，不是出错。
func runningProcesses() ([]processInfo, error) {
	return nil, errors.New("session: 当前平台不支持进程扫描")
}
