//go:build darwin && cgo

package scanner

/*
#include <errno.h>
#include <stdint.h>
#include <stdlib.h>
#include <sys/attr.h>
#include <unistd.h>

static int dl_getattrlist(
	const char *path,
	uint32_t commonattr,
	uint32_t dirattr,
	uint32_t fileattr,
	uint32_t forkattr,
	void *buf,
	size_t bufsize,
	unsigned int options,
	int *out_errno
) {
	struct attrlist al;
	al.bitmapcount = ATTR_BIT_MAP_COUNT;
	al.reserved = 0;
	al.commonattr = commonattr;
	al.volattr = 0;
	al.dirattr = dirattr;
	al.fileattr = fileattr;
	al.forkattr = forkattr;
	int rc = getattrlist(path, &al, buf, bufsize, options);
	*out_errno = (rc < 0) ? errno : 0;
	return rc;
}

static int dl_getattrlistbulk(
	int dirfd,
	uint32_t commonattr,
	uint32_t dirattr,
	uint32_t fileattr,
	uint32_t forkattr,
	void *buf,
	size_t bufsize,
	uint64_t options,
	int *out_errno
) {
	struct attrlist al;
	al.bitmapcount = ATTR_BIT_MAP_COUNT;
	al.reserved = 0;
	al.commonattr = commonattr;
	al.volattr = 0;
	al.dirattr = dirattr;
	al.fileattr = fileattr;
	al.forkattr = forkattr;
	int rc = getattrlistbulk(dirfd, &al, buf, bufsize, options);
	*out_errno = (rc < 0) ? errno : 0;
	return rc;
}
*/
import "C"

import (
	"context"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// defaultWalker returns the native macOS getattrlistbulk(2) walker with
// automatic fallback to lstatWalker on unsupported filesystems.
func defaultWalker() fsWalker {
	return bulkWalker{}
}

type bulkWalker struct{}

type darwinAttrSpec struct {
	common uint32
	dir    uint32
	file   uint32
	fork   uint32
}

func bulkRequestAttrSpec(mode walkMode) darwinAttrSpec {
	if mode == walkModeSizeOnly {
		return darwinAttrSpec{
			common: attrCmnReturnedAttrs |
				attrCmnName |
				attrCmnDevID |
				attrCmnObjType |
				attrCmnFileID |
				attrCmnError,
			dir:  attrDirMountStatus,
			file: attrFileAllocSize | attrFileDataLength,
			fork: attrCmnExtPrivateSize,
		}
	}
	return darwinAttrSpec{
		common: attrCmnReturnedAttrs |
			attrCmnName |
			attrCmnDevID |
			attrCmnObjType |
			attrCmnModTime |
			attrCmnFileID |
			attrCmnError,
		dir:  attrDirMountStatus,
		file: attrFileLinkCount | attrFileAllocSize | attrFileDataLength,
		fork: attrCmnExtPrivateSize,
	}
}

func singleRequestAttrSpec() darwinAttrSpec {
	return darwinAttrSpec{
		common: attrCmnReturnedAttrs |
			attrCmnDevID |
			attrCmnObjType |
			attrCmnModTime |
			attrCmnFileID,
		dir:  attrDirMountStatus,
		file: attrFileLinkCount | attrFileAllocSize | attrFileDataLength,
		fork: attrCmnExtPrivateSize,
	}
}

func (bulkWalker) statPath(path string) (fileStat, error) {
	if strings.IndexByte(path, 0) >= 0 {
		return lstatWalker{}.statPath(path)
	}

	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	spec := singleRequestAttrSpec()
	var buf [256]byte
	var cErrno C.int
	rc := C.dl_getattrlist(
		cPath,
		C.uint32_t(spec.common),
		C.uint32_t(spec.dir),
		C.uint32_t(spec.file),
		C.uint32_t(spec.fork),
		unsafe.Pointer(&buf[0]),
		C.size_t(len(buf)),
		C.FSOPT_NOFOLLOW|C.FSOPT_ATTR_CMN_EXTENDED,
		&cErrno,
	)

	if rc < 0 {
		errno := syscall.Errno(cErrno)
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

	fd, err := syscall.Open(dirPath, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return false, &os.PathError{Op: "open", Path: dirPath, Err: err}
	}
	defer func() {
		_ = syscall.Close(fd)
	}()

	if len(buf) < 4096 {
		buf = make([]byte, bulkReadBufSize)
	}

	spec := bulkRequestAttrSpec(mode)
	emittedAny := false

	for {
		if ctx != nil && ctx.Err() != nil {
			return false, ctx.Err()
		}

		var cErrno C.int
		rc := C.dl_getattrlistbulk(
			C.int(fd),
			C.uint32_t(spec.common),
			C.uint32_t(spec.dir),
			C.uint32_t(spec.file),
			C.uint32_t(spec.fork),
			unsafe.Pointer(&buf[0]),
			C.size_t(len(buf)),
			C.FSOPT_ATTR_CMN_EXTENDED,
			&cErrno,
		)

		if rc < 0 {
			errno := syscall.Errno(cErrno)
			if errno == syscall.EINTR {
				continue
			}
			if !emittedAny && (shouldFallbackToLstat(errno) || errno == syscall.ERANGE) {
				return lstatWalker{}.walkDir(ctx, dirPath, nil, mode, fn)
			}
			return false, &os.PathError{Op: "readdir", Path: dirPath, Err: errno}
		}

		count := int(rc)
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
	case syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.ENOSYS, syscall.EINVAL:
		return true
	default:
		return false
	}
}
