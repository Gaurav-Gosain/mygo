//go:build !(darwin && !ios)

package mygo

import "github.com/Gaurav-Gosain/mygo/v2/internal/platform"

func enableNotificationSenders() {}

func notificationSendersSupported(platform.Backend) bool { return false }
