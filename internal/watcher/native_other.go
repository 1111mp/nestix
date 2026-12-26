//go:build !windows

package watcher

import "github.com/fsnotify/fsnotify"

type nativeWatcher = fsnotify.Watcher

func newNativeWatcher() (*nativeWatcher, error) {
	return fsnotify.NewWatcher()
}
