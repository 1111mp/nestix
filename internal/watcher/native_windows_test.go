package watcher

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/windows"
)

func TestDecodeRenameBatch(t *testing.T) {
	// Two records with padding after the first UTF-16 name.
	data := []byte{
		16, 0, 0, 0, windows.FILE_ACTION_RENAMED_OLD_NAME, 0, 0, 0, 2, 0, 0, 0, 'a', 0, 0, 0,
		0, 0, 0, 0, windows.FILE_ACTION_RENAMED_NEW_NAME, 0, 0, 0, 4, 0, 0, 0, '.', 0, 'b', 0,
	}
	old, next, err := decodeChange(data)
	if err != nil || old.Name != "a" || old.Op != fsnotify.Rename || next != 16 {
		t.Fatal(old, next, err)
	}
	newName, next, err := decodeChange(data[next:])
	if err != nil || newName.Name != ".b" || newName.Op != fsnotify.Create || next != 0 {
		t.Fatal(newName, next, err)
	}
	for _, bad := range []uint32{1, 12, 32, ^uint32(0)} {
		binary.LittleEndian.PutUint32(data, bad)
		if _, _, err := decodeChange(data); !errors.Is(err, fsnotify.ErrEventOverflow) {
			t.Fatalf("invalid offset %d: %v", bad, err)
		}
	}
}

func TestCloseRecursiveWatch(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, write := range []bool{false, true} {
		w, err := newNativeWatcher()
		if err != nil {
			t.Fatal(err)
		}
		if write {
			// Leave the notification unread while closing.
			put(t, "queued.go", "edit")
		}
		closed := make(chan struct{})
		go func() {
			w.Close()
			w.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(4 * time.Second):
			t.Fatal("watch failed to stop")
		}
		var info windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(w.root, &info); !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
			t.Fatalf("root handle still open: %v", err)
		}
	}
}
