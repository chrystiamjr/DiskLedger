package scanner

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// macOS sys/attr.h and sys/vnode.h ABI constants used by the Darwin
// getattrlistbulk(2)/getattrlist(2) walker and platform-independent parser tests.
const (
	attrBitMapCount uint16 = 5

	attrCmnName          uint32 = 0x00000001
	attrCmnDevID         uint32 = 0x00000002
	attrCmnObjType       uint32 = 0x00000008
	attrCmnModTime       uint32 = 0x00000400
	attrCmnFileID        uint32 = 0x02000000
	attrCmnError         uint32 = 0x20000000
	attrCmnReturnedAttrs uint32 = 0x80000000

	attrDirMountStatus uint32 = 0x00000004

	dirMntStatusMntPoint uint32 = 0x00000001
	dirMntStatusTrigger  uint32 = 0x00000002

	attrFileLinkCount  uint32 = 0x00000001
	attrFileAllocSize  uint32 = 0x00000004
	attrFileDataLength uint32 = 0x00000200

	attrCmnExtPrivateSize uint32 = 0x00000008

	fsOptNoFollow        uint64 = 0x00000001
	fsOptAttrCmnExtended uint64 = 0x00000020

	vnodeReg uint32 = 1 // VREG
	vnodeDir uint32 = 2 // VDIR
	vnodeLnk uint32 = 5 // VLNK

	bulkReadBufSize = 128 * 1024
)

type dirEntry struct {
	name     string
	stat     fileStat
	entryErr error
}

// walkMode selects the minimal attribute set needed for a traversal.
type walkMode int

const (
	// walkModeFull fetches full metadata (modtime, link count, logical length,
	// allocated size, private size, and entry name) for listing/filtering scans.
	walkModeFull walkMode = iota
	// walkModeSizeOnly fetches only size-accounting attributes (dev, type, ino,
	// mount status, allocated size, private size) and decodes entry names only
	// for subdirectories to minimize heap allocations during recursive sizing.
	walkModeSizeOnly
)

// fsWalker abstracts directory enumeration and single-path metadata lookup so
// macOS can use getattrlistbulk(2)/getattrlist(2) with ATTR_CMNEXT_PRIVATESIZE
// while non-Darwin platforms and unsupported filesystems fall back cleanly to
// os.ReadDir + os.Lstat.
type fsWalker interface {
	statPath(path string) (fileStat, error)
	readDir(ctx context.Context, dirPath string, buf []byte) ([]dirEntry, bool, error)
	walkDir(ctx context.Context, dirPath string, buf []byte, mode walkMode, fn func(name string, st fileStat, entryErr error) bool) (bool, error)
}

// lstatWalker is the portable cross-platform fsWalker implementation backed by
// os.ReadDir and os.Lstat. It is also used as a runtime fallback on Darwin when
// a filesystem does not support getattrlistbulk(2).
type lstatWalker struct{}

func (lstatWalker) statPath(path string) (fileStat, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return fileStat{}, err
	}
	return extractFileStat(info), nil
}

func (w lstatWalker) readDir(ctx context.Context, dirPath string, buf []byte) ([]dirEntry, bool, error) {
	var out []dirEntry
	usedBulk, err := w.walkDir(ctx, dirPath, buf, walkModeFull, func(name string, st fileStat, entryErr error) bool {
		out = append(out, dirEntry{name: name, stat: st, entryErr: entryErr})
		return true
	})
	return out, usedBulk, err
}

func (lstatWalker) walkDir(
	ctx context.Context,
	dirPath string,
	_ []byte,
	mode walkMode,
	fn func(name string, st fileStat, entryErr error) bool,
) (bool, error) {
	if ctx != nil && ctx.Err() != nil {
		return false, ctx.Err()
	}
	rawEntries, err := os.ReadDir(dirPath)
	if err != nil {
		return false, err
	}

	for _, entry := range rawEntries {
		if ctx != nil && ctx.Err() != nil {
			return false, ctx.Err()
		}
		name := entry.Name()
		if mode == walkModeSizeOnly && entry.Type()&os.ModeSymlink != 0 {
			if !fn(name, fileStat{kind: "symlink"}, nil) {
				return false, nil
			}
			continue
		}

		info, statErr := os.Lstat(filepath.Join(dirPath, name))
		if statErr != nil {
			if !fn(name, fileStat{}, statErr) {
				return false, nil
			}
			continue
		}
		if !fn(name, extractFileStat(info), nil) {
			return false, nil
		}
	}
	return false, nil
}

var errMalformedAttrBuffer = errors.New("malformed getattrlist attribute buffer")

type returnedAttrSet struct {
	common uint32
	vol    uint32
	dir    uint32
	file   uint32
	fork   uint32
}

// parseBulkEntries decodes count packed entries returned by getattrlistbulk(2).
func parseBulkEntries(buf []byte, count int) ([]dirEntry, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]dirEntry, 0, count)
	_, err := walkBulkBuffer(buf, count, walkModeFull, func(name string, st fileStat, entryErr error) bool {
		out = append(out, dirEntry{name: name, stat: st, entryErr: entryErr})
		return true
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// walkBulkBuffer streams count packed entries returned by getattrlistbulk(2)
// without allocating a slice of entries or string names for non-directories in
// walkModeSizeOnly. Returns stoppedEarly=true if fn returned false.
func walkBulkBuffer(
	buf []byte,
	count int,
	mode walkMode,
	fn func(name string, st fileStat, entryErr error) bool,
) (bool, error) {
	offset := 0
	for i := 0; i < count; i++ {
		if offset+4 > len(buf) {
			return false, errMalformedAttrBuffer
		}
		entryLen := int(binary.LittleEndian.Uint32(buf[offset : offset+4]))
		if entryLen < 4 || offset+entryLen > len(buf) {
			return false, errMalformedAttrBuffer
		}
		name, st, entryErr, err := parseAttrRecord(buf[offset:offset+entryLen], true, mode == walkModeSizeOnly)
		if err != nil {
			return false, err
		}
		if name == "." || name == ".." {
			offset += entryLen
			continue
		}
		if !fn(name, st, entryErr) {
			return true, nil
		}
		offset += entryLen
	}
	return false, nil
}

// parseSingleAttrRecord decodes the packed record returned by getattrlist(2).
func parseSingleAttrRecord(buf []byte) (fileStat, error) {
	if len(buf) < 4 {
		return fileStat{}, errMalformedAttrBuffer
	}
	entryLen := int(binary.LittleEndian.Uint32(buf[0:4]))
	if entryLen < 4 || entryLen > len(buf) {
		return fileStat{}, errMalformedAttrBuffer
	}
	_, st, entryErr, err := parseAttrRecord(buf[:entryLen], false, false)
	if err != nil {
		return fileStat{}, err
	}
	if entryErr != nil {
		return fileStat{}, entryErr
	}
	return st, nil
}

func parseAttrRecord(rec []byte, expectName bool, nameOnlyForDirs bool) (string, fileStat, error, error) {
	// Minimum header: uint32 length (4) + attribute_set_t (20) = 24 bytes.
	if len(rec) < 24 {
		return "", fileStat{}, nil, errMalformedAttrBuffer
	}

	le := binary.LittleEndian
	cursor := 4
	ret := returnedAttrSet{
		common: le.Uint32(rec[cursor : cursor+4]),
		vol:    le.Uint32(rec[cursor+4 : cursor+8]),
		dir:    le.Uint32(rec[cursor+8 : cursor+12]),
		file:   le.Uint32(rec[cursor+12 : cursor+16]),
		fork:   le.Uint32(rec[cursor+16 : cursor+20]),
	}
	cursor += 20

	var (
		st       fileStat
		entryErr error
		rawName  []byte
	)
	st.kind = "special"

	// Per getattrlistbulk(2): ATTR_CMN_ERROR immediately follows ATTR_CMN_RETURNED_ATTRS.
	if ret.common&attrCmnError != 0 {
		if cursor+4 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		errnoVal := le.Uint32(rec[cursor : cursor+4])
		cursor += 4
		if errnoVal != 0 {
			entryErr = syscall.Errno(errnoVal)
		}
	}

	if ret.common&attrCmnName != 0 {
		if cursor+8 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		refOffset := int(int32(le.Uint32(rec[cursor : cursor+4])))
		refLen := int(le.Uint32(rec[cursor+4 : cursor+8]))
		nameStart := cursor + refOffset
		cursor += 8
		if refLen > 0 {
			if nameStart < 0 || nameStart+refLen > len(rec) {
				return "", fileStat{}, nil, errMalformedAttrBuffer
			}
			rawName = bytes.TrimRight(rec[nameStart:nameStart+refLen], "\x00")
		}
	} else if expectName && entryErr == nil {
		return "", fileStat{}, nil, errMalformedAttrBuffer
	}

	if ret.common&attrCmnDevID != 0 {
		if cursor+4 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		dev := int32(le.Uint32(rec[cursor : cursor+4]))
		st.dev = uint64(uint32(dev))
		cursor += 4
	}

	if ret.common&attrCmnObjType != 0 {
		if cursor+4 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		objType := le.Uint32(rec[cursor : cursor+4])
		st.kind = vnodeTypeToKind(objType)
		cursor += 4
	}

	if ret.common&attrCmnModTime != 0 {
		if cursor+16 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		st.modTimeUnix = int64(le.Uint64(rec[cursor : cursor+8]))
		cursor += 16
	}

	if ret.common&attrCmnFileID != 0 {
		if cursor+8 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		st.ino = le.Uint64(rec[cursor : cursor+8])
		cursor += 8
	}

	if ret.dir&attrDirMountStatus != 0 {
		if cursor+4 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		mntStatus := le.Uint32(rec[cursor : cursor+4])
		if mntStatus&(dirMntStatusMntPoint|dirMntStatusTrigger) != 0 {
			st.isMountPoint = true
		}
		cursor += 4
	}

	if ret.file&attrFileLinkCount != 0 {
		if cursor+4 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		st.hardLinks = int(le.Uint32(rec[cursor : cursor+4]))
		cursor += 4
	}

	if ret.file&attrFileAllocSize != 0 {
		if cursor+8 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		alloc := int64(le.Uint64(rec[cursor : cursor+8]))
		if alloc > 0 {
			st.allocatedBytes = alloc
		}
		cursor += 8
	}

	if ret.file&attrFileDataLength != 0 {
		if cursor+8 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		logical := int64(le.Uint64(rec[cursor : cursor+8]))
		if logical > 0 {
			st.logicalBytes = logical
		}
		cursor += 8
	}

	if ret.fork&attrCmnExtPrivateSize != 0 {
		if cursor+8 > len(rec) {
			return "", fileStat{}, nil, errMalformedAttrBuffer
		}
		priv := int64(le.Uint64(rec[cursor : cursor+8]))
		if priv >= 0 {
			st.privateBytes = priv
			st.hasPrivateBytes = true
		}
	}

	var name string
	if len(rawName) > 0 && (!nameOnlyForDirs || st.kind == "directory") {
		name = string(rawName)
	}
	return name, st, entryErr, nil
}

func vnodeTypeToKind(objType uint32) string {
	switch objType {
	case vnodeReg:
		return "file"
	case vnodeDir:
		return "directory"
	case vnodeLnk:
		return "symlink"
	default:
		return "special"
	}
}
