//go:build !(darwin && !ios)

package mygo

import "github.com/Gaurav-Gosain/mygo/internal/platform"

func enableNotificationSenders() {}

func notificationSendersSupported(platform.Backend) bool { return false }
