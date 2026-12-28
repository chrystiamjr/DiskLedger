//go:build darwin

package scanner

import (
	"context"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// defaultWalker returns the native macOS getattrlistbulk(2) walker with
// automatic fallback to lstatWalker on unsupported filesystems.
func defaultWalker() fsWalker {
	return bulkWalker{}
}

type bulkWalker struct{}

func bulkRequestAttrList(mode walkMode) unix.Attrlist {
	if mode == walkModeSizeOnly {
		return unix.Attrlist{
			Bitmapcount: attrBitMapCount,
			Commonattr: attrCmnReturnedAttrs |
				attrCmnName |
				attrCmnDevID |
				attrCmnObjType |
				attrCmnFileID |
				attrCmnError,
			Dirattr:  attrDirMountStatus,
			Fileattr: attrFileAllocSize,
			Forkattr: attrCmnExtPrivateSize,
		}
	}
	return unix.Attrlist{
		Bitmapcount: attrBitMapCount,
		Commonattr: attrCmnReturnedAttrs |
			attrCmnName |
			attrCmnDevID |
			attrCmnObjType |
			attrCmnModTime |
			attrCmnFileID |
			attrCmnError,
		Dirattr:  attrDirMountStatus,
		Fileattr: attrFileLinkCount | attrFileAllocSize | attrFileDataLength,
		Forkattr: attrCmnExtPrivateSize,
	}
}

func singleRequestAttrList() unix.Attrlist {
	return unix.Attrlist{
		Bitmapcount: attrBitMapCount,
		Commonattr: attrCmnReturnedAttrs |
			attrCmnDevID |
			attrCmnObjType |
			attrCmnModTime |
			attrCmnFileID,
		Dirattr:  attrDirMountStatus,
		Fileattr: attrFileLinkCount | attrFileAllocSize | attrFileDataLength,
		Forkattr: attrCmnExtPrivateSize,
	}
}

func (bulkWalker) statPath(path string) (fileStat, error) {
	pathPtr, err := unix.BytePtrFromString(path)
	if err != nil {
		return lstatWalker{}.statPath(path)
	}

	attrList := singleRequestAttrList()
	var buf [256]byte
	_, _, errno := unix.Syscall6(
		unix.SYS_GETATTRLIST,
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(unsafe.Pointer(&attrList)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(fsOptNoFollow|fsOptAttrCmnExtended),
		0,
	)
	runtime.KeepAlive(pathPtr)
	runtime.KeepAlive(&attrList)

	if errno != 0 {
		if shouldFallbackToLstat(errno) {
			return lstatWalker{}.statPath(path)
		}
		return fileStat{}, &os.PathError{Op: "lstat", Path: path, Err: errno}
	}

	st, parseErr := parseSingleAttrRecord(buf[:])
	if parseErr != nil {
		return lstatWalker{}.statPath(path)
	}
	return st, nil
}

func (w bulkWalker) readDir(ctx context.Context, dirPath string, buf []byte) ([]dirEntry, bool, error) {
	var out []dirEntry
	usedBulk, err := w.walkDir(ctx, dirPath, buf, walkModeFull, func(name string, st fileStat, entryErr error) bool {
		out = append(out, dirEntry{name: name, stat: st, entryErr: entryErr})
		return true
	})
	return out, usedBulk, err
}

func (bulkWalker) walkDir(
	ctx context.Context,
	dirPath string,
	buf []byte,
	mode walkMode,
	fn func(name string, st fileStat, entryErr error) bool,
) (bool, error) {
	if ctx != nil && ctx.Err() != nil {
		return false, ctx.Err()
	}

	fd, err := unix.Open(dirPath, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return false, &os.PathError{Op: "open", Path: dirPath, Err: err}
	}
	defer func() {
		_ = unix.Close(fd)
	}()

	if len(buf) < 4096 {
		buf = make([]byte, bulkReadBufSize)
	}

	attrList := bulkRequestAttrList(mode)
	emittedAny := false

	for {
		if ctx != nil && ctx.Err() != nil {
			return false, ctx.Err()
		}

		r1, _, errno := unix.Syscall6(
			unix.SYS_GETATTRLISTBULK,
			uintptr(fd),
			uintptr(unsafe.Pointer(&attrList)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(fsOptAttrCmnExtended),
			0,
		)
		runtime.KeepAlive(&attrList)
		runtime.KeepAlive(buf)

		if errno != 0 {
			if errno == unix.EINTR {
				continue
			}
			if !emittedAny && (shouldFallbackToLstat(errno) || errno == unix.ERANGE) {
				return lstatWalker{}.walkDir(ctx, dirPath, nil, mode, fn)
			}
			return false, &os.PathError{Op: "readdir", Path: dirPath, Err: errno}
		}

		count := int(r1)
		if count == 0 {
			return true, nil
		}

		stopped, parseErr := walkBulkBuffer(buf, count, mode, fn)
		if parseErr != nil {
			if !emittedAny {
				return lstatWalker{}.walkDir(ctx, dirPath, nil, mode, fn)
			}
			return false, parseErr
		}
		emittedAny = true
		if stopped {
			return true, nil
		}
	}
}

func shouldFallbackToLstat(errno syscall.Errno) bool {
	switch errno {
	case unix.ENOTSUP, unix.EOPNOTSUPP, unix.ENOSYS, unix.EINVAL:
		return true
	default:
		return false
	}
}
