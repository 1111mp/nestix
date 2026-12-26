package watcher

import (
	"encoding/binary"
	"os"
	"sync"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/windows"
)

// Open handles on descendants can prevent Windows from renaming their
// ancestor, even with FILE_SHARE_DELETE. Watch the entire tree through one
// root handle. fsnotify's public Add only supports non-recursive watches.
type nativeWatcher struct {
	Events chan fsnotify.Event
	Errors chan error
	root   windows.Handle
	buf    [64 << 10]byte
	ov     windows.Overlapped
	mu     sync.Mutex // serialize submitting a read with cancellation
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

func newNativeWatcher() (*nativeWatcher, error) {
	root, err := windows.CreateFile(windows.StringToUTF16Ptr("."), windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, os.NewSyscallError("CreateFile", err)
	}
	w := &nativeWatcher{
		Events: make(chan fsnotify.Event), Errors: make(chan error),
		root: root, stop: make(chan struct{}), done: make(chan struct{}),
	}
	// Arm before the initial scan, including during overflow recovery.
	if err := w.arm(); err != nil {
		windows.CloseHandle(root)
		return nil, err
	}
	go w.run()
	return w, nil
}

// Subdirectories are logical index entries covered by the root watch.
func (w *nativeWatcher) Add(string) error {
	select {
	case <-w.stop:
		return fsnotify.ErrClosed
	default:
		return nil
	}
}

func (w *nativeWatcher) Remove(string) error { return nil }

func (w *nativeWatcher) Close() {
	w.once.Do(func() {
		w.mu.Lock()
		close(w.stop)
		windows.CancelIoEx(w.root, &w.ov)
		w.mu.Unlock()
		// The buffer and OVERLAPPED remain live until completion, even
		// when CancelIoEx races a successful read or a blocked send.
		<-w.done
		windows.CloseHandle(w.root)
	})
}

func (w *nativeWatcher) arm() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case <-w.stop:
		return fsnotify.ErrClosed
	default:
	}
	const mask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	w.ov = windows.Overlapped{}
	err := windows.ReadDirectoryChanges(w.root, &w.buf[0], uint32(len(w.buf)), true, mask, nil, &w.ov, 0)
	if err != nil && err != windows.ERROR_IO_PENDING {
		return os.NewSyscallError("ReadDirectoryChangesW", err)
	}
	return nil
}

func (w *nativeWatcher) run() {
	defer close(w.done)
	defer close(w.Events)
	defer close(w.Errors)
	for {
		err := w.read()
		if err == nil {
			err = w.arm()
		}
		if err != nil {
			select {
			case w.Errors <- err:
			case <-w.stop:
			}
			return
		}
	}
}

func (w *nativeWatcher) read() error {
	var n uint32
	// Only one operation is outstanding, so the root handle itself signals completion.
	err := windows.GetOverlappedResult(w.root, &w.ov, &n, true)
	if err == windows.ERROR_NOTIFY_ENUM_DIR || (err == nil && n == 0) {
		return fsnotify.ErrEventOverflow
	}
	if err != nil {
		return os.NewSyscallError("GetOverlappedResult", err)
	}
	for data := w.buf[:n]; ; {
		event, next, err := decodeChange(data)
		if err != nil {
			return err
		}
		select {
		case w.Events <- event:
		case <-w.stop:
			return fsnotify.ErrClosed
		}
		if next == 0 {
			return nil
		}
		data = data[next:]
	}
}

// FILE_NOTIFY_INFORMATION records carry byte lengths, not NUL-terminated
// strings. Treat an incomplete batch as overflow so the index is rebuilt.
func decodeChange(data []byte) (fsnotify.Event, uint32, error) {
	const header = 12
	if len(data) < header {
		return fsnotify.Event{}, 0, fsnotify.ErrEventOverflow
	}
	u32 := binary.LittleEndian.Uint32
	next, action, size := u32(data), u32(data[4:]), u32(data[8:])
	if size == 0 || size%2 != 0 || size > uint32(len(data)-header) ||
		(next != 0 && (next < header+size || next >= uint32(len(data)))) {
		return fsnotify.Event{}, 0, fsnotify.ErrEventOverflow
	}
	var op fsnotify.Op
	switch action {
	case windows.FILE_ACTION_ADDED, windows.FILE_ACTION_RENAMED_NEW_NAME:
		op = fsnotify.Create
	case windows.FILE_ACTION_REMOVED:
		op = fsnotify.Remove
	case windows.FILE_ACTION_RENAMED_OLD_NAME:
		op = fsnotify.Rename
	case windows.FILE_ACTION_MODIFIED:
		op = fsnotify.Write
	default:
		return fsnotify.Event{}, 0, fsnotify.ErrEventOverflow
	}
	name := make([]uint16, size/2)
	for i := range name {
		name[i] = binary.LittleEndian.Uint16(data[header+i*2:])
	}
	return fsnotify.Event{Name: windows.UTF16ToString(name), Op: op}, next, nil
}
