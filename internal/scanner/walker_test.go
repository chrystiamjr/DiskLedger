package scanner

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

type syntheticAttrRecord struct {
	name            string
	includeName     bool
	entryErrno      uint32
	dev             int32
	objType         uint32
	modTimeSec      int64
	ino             uint64
	includeMount    bool
	mountStatus     uint32
	includeFileAttr bool
	linkCount       uint32
	allocSize       int64
	dataLength      int64
	includePrivate  bool
	privateSize     int64
}

func encodeSyntheticAttrRecord(spec syntheticAttrRecord) []byte {
	le := binary.LittleEndian
	ret := returnedAttrSet{}
	if spec.entryErrno != 0 {
		ret.common |= attrCmnError
	}
	if spec.includeName {
		ret.common |= attrCmnName
	}
	ret.common |= attrCmnDevID | attrCmnObjType | attrCmnModTime | attrCmnFileID
	if spec.includeMount {
		ret.dir |= attrDirMountStatus
	}
	if spec.includeFileAttr {
		ret.file |= attrFileLinkCount | attrFileAllocSize | attrFileDataLength
	}
	if spec.includePrivate {
		ret.fork |= attrCmnExtPrivateSize
	}

	var body []byte
	appendU32 := func(v uint32) {
		var tmp [4]byte
		le.PutUint32(tmp[:], v)
		body = append(body, tmp[:]...)
	}
	appendU64 := func(v uint64) {
		var tmp [8]byte
		le.PutUint64(tmp[:], v)
		body = append(body, tmp[:]...)
	}

	// Placeholder for entry length (4 bytes)
	appendU32(0)
	// attribute_set_t (20 bytes)
	appendU32(ret.common)
	appendU32(ret.vol)
	appendU32(ret.dir)
	appendU32(ret.file)
	appendU32(ret.fork)

	if ret.common&attrCmnError != 0 {
		appendU32(spec.entryErrno)
	}

	nameRefPos := -1
	if ret.common&attrCmnName != 0 {
		nameRefPos = len(body)
		appendU32(0) // offset patched after fixed attrs
		appendU32(0) // length patched after fixed attrs
	}

	appendU32(uint32(spec.dev))
	appendU32(spec.objType)
	appendU64(uint64(spec.modTimeSec))
	appendU64(0) // tv_nsec
	appendU64(spec.ino)

	if ret.dir&attrDirMountStatus != 0 {
		appendU32(spec.mountStatus)
	}
	if ret.file&attrFileLinkCount != 0 {
		appendU32(spec.linkCount)
		appendU64(uint64(spec.allocSize))
		appendU64(uint64(spec.dataLength))
	}
	if ret.fork&attrCmnExtPrivateSize != 0 {
		appendU64(uint64(spec.privateSize))
	}

	if nameRefPos >= 0 {
		nameBytes := append([]byte(spec.name), 0)
		relOffset := len(body) - nameRefPos
		le.PutUint32(body[nameRefPos:nameRefPos+4], uint32(int32(relOffset)))
		le.PutUint32(body[nameRefPos+4:nameRefPos+8], uint32(len(nameBytes)))
		body = append(body, nameBytes...)
	}

	// Pad to 8-byte alignment like getattrlistbulk(2).
	for len(body)%8 != 0 {
		body = append(body, 0)
	}
	le.PutUint32(body[0:4], uint32(len(body)))
	return body
}

func TestParseBulkEntriesAndSingleRecord(t *testing.T) {
	t.Parallel()

	fileRec := encodeSyntheticAttrRecord(syntheticAttrRecord{
		name:            "blob.bin",
		includeName:     true,
		dev:             16777234,
		objType:         vnodeReg,
		modTimeSec:      1700000000,
		ino:             4242,
		includeFileAttr: true,
		linkCount:       2,
		allocSize:       8192,
		dataLength:      4096,
		includePrivate:  true,
		privateSize:     4096,
	})
	mountDirRec := encodeSyntheticAttrRecord(syntheticAttrRecord{
		name:         "ExternalVol",
		includeName:  true,
		dev:          16777234,
		objType:      vnodeDir,
		modTimeSec:   1700000001,
		ino:          9001,
		includeMount: true,
		mountStatus:  dirMntStatusMntPoint,
	})
	symRec := encodeSyntheticAttrRecord(syntheticAttrRecord{
		name:        "alias",
		includeName: true,
		dev:         16777234,
		objType:     vnodeLnk,
		ino:         9002,
	})
	errRec := encodeSyntheticAttrRecord(syntheticAttrRecord{
		name:        "denied",
		includeName: true,
		entryErrno:  uint32(syscall.EACCES),
		dev:         16777234,
		objType:     99, // special/unknown vnode type
		ino:         9003,
	})

	var buf []byte
	buf = append(buf, fileRec...)
	buf = append(buf, mountDirRec...)
	buf = append(buf, symRec...)
	buf = append(buf, errRec...)

	entries, err := parseBulkEntries(buf, 4)
	if err != nil {
		t.Fatalf("parseBulkEntries failed: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("len(entries) = %d, want 4", len(entries))
	}

	if entries[0].name != "blob.bin" || entries[0].stat.kind != "file" ||
		entries[0].stat.allocatedBytes != 8192 || entries[0].stat.logicalBytes != 4096 ||
		!entries[0].stat.hasPrivateBytes || entries[0].stat.privateBytes != 4096 ||
		entries[0].stat.hardLinks != 2 || entries[0].stat.ino != 4242 {
		t.Errorf("unexpected file entry: %+v", entries[0])
	}
	if entries[1].name != "ExternalVol" || entries[1].stat.kind != "directory" || !entries[1].stat.isMountPoint {
		t.Errorf("unexpected mount dir entry: %+v", entries[1])
	}
	if entries[2].name != "alias" || entries[2].stat.kind != "symlink" {
		t.Errorf("unexpected symlink entry: %+v", entries[2])
	}
	if !errors.Is(entries[3].entryErr, syscall.EACCES) || entries[3].stat.kind != "special" {
		t.Errorf("unexpected error/special entry: %+v", entries[3])
	}

	// Verify walkModeSizeOnly omits string name allocations for regular files but keeps directory names.
	var seenNames []string
	stopped, err := walkBulkBuffer(buf, 4, walkModeSizeOnly, func(name string, st fileStat, _ error) bool {
		seenNames = append(seenNames, name)
		return len(seenNames) < 2
	})
	if err != nil || !stopped {
		t.Fatalf("walkBulkBuffer early stop: stopped=%v err=%v", stopped, err)
	}
	if seenNames[0] != "" || seenNames[1] != "ExternalVol" {
		t.Errorf("walkModeSizeOnly names = %#v, want [\"\", \"ExternalVol\"]", seenNames)
	}

	// Single record decoding (getattrlist(2) without ATTR_CMN_NAME).
	singleRec := encodeSyntheticAttrRecord(syntheticAttrRecord{
		dev:             16777234,
		objType:         vnodeReg,
		modTimeSec:      1700000123,
		ino:             777,
		includeFileAttr: true,
		linkCount:       1,
		allocSize:       16384,
		dataLength:      12000,
		includePrivate:  true,
		privateSize:     0,
	})
	st, err := parseSingleAttrRecord(singleRec)
	if err != nil {
		t.Fatalf("parseSingleAttrRecord failed: %v", err)
	}
	if st.kind != "file" || st.allocatedBytes != 16384 || !st.hasPrivateBytes || st.privateBytes != 0 {
		t.Errorf("unexpected single record stat: %+v", st)
	}

	// Single record with ATTR_CMN_ERROR returns the errno.
	errSingle := encodeSyntheticAttrRecord(syntheticAttrRecord{
		entryErrno: uint32(syscall.EPERM),
		objType:    vnodeReg,
	})
	if _, err := parseSingleAttrRecord(errSingle); !errors.Is(err, syscall.EPERM) {
		t.Errorf("parseSingleAttrRecord(EPERM) err = %v, want EPERM", err)
	}

	// Zero count returns nil without error.
	if empty, err := parseBulkEntries(nil, 0); err != nil || len(empty) != 0 {
		t.Errorf("parseBulkEntries(0) = (%v, %v), want (nil, nil)", empty, err)
	}

	// Defensive skip of "." and ".." entries if returned by an exotic filesystem.
	dotRec := encodeSyntheticAttrRecord(syntheticAttrRecord{name: ".", includeName: true, objType: vnodeDir})
	dotDotRec := encodeSyntheticAttrRecord(syntheticAttrRecord{name: "..", includeName: true, objType: vnodeDir})
	dotBuf := append(append([]byte{}, dotRec...), dotDotRec...)
	dotBuf = append(dotBuf, fileRec...)
	filtered, err := parseBulkEntries(dotBuf, 3)
	if err != nil {
		t.Fatalf("parseBulkEntries with dot entries failed: %v", err)
	}
	if len(filtered) != 1 || filtered[0].name != "blob.bin" {
		t.Errorf("expected dot entries skipped, got %+v", filtered)
	}
}

func TestParseAttrBufferRejectsMalformedInputs(t *testing.T) {
	t.Parallel()

	// Empty / truncated header
	if _, err := parseSingleAttrRecord([]byte{1, 2}); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("short single record err = %v, want errMalformedAttrBuffer", err)
	}
	if _, err := parseBulkEntries([]byte{1, 2}, 1); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("short bulk header err = %v, want errMalformedAttrBuffer", err)
	}

	// Record length exceeds buffer
	badLen := make([]byte, 24)
	binary.LittleEndian.PutUint32(badLen[0:4], 128)
	if _, err := parseSingleAttrRecord(badLen); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("oversized single record err = %v, want errMalformedAttrBuffer", err)
	}
	if _, err := parseBulkEntries(badLen, 1); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("oversized bulk record err = %v, want errMalformedAttrBuffer", err)
	}

	// Record too small for attribute_set_t (< 24 bytes)
	tooShort := make([]byte, 16)
	binary.LittleEndian.PutUint32(tooShort[0:4], 16)
	if _, err := parseSingleAttrRecord(tooShort); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("short attribute_set_t err = %v, want errMalformedAttrBuffer", err)
	}

	// Missing required ATTR_CMN_NAME in bulk mode when no entry error
	noNameRec := encodeSyntheticAttrRecord(syntheticAttrRecord{
		includeName: false,
		objType:     vnodeReg,
	})
	if _, err := parseBulkEntries(noNameRec, 1); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("missing name in bulk record err = %v, want errMalformedAttrBuffer", err)
	}

	// Out-of-bounds attrreference_t name offset
	corruptName := encodeSyntheticAttrRecord(syntheticAttrRecord{
		name:        "ok.txt",
		includeName: true,
		objType:     vnodeReg,
	})
	// Overwrite refOffset at byte 24 (immediately after length + attribute_set_t) with 9999.
	binary.LittleEndian.PutUint32(corruptName[24:28], 9999)
	if _, err := parseBulkEntries(corruptName, 1); !errors.Is(err, errMalformedAttrBuffer) {
		t.Errorf("out-of-bounds name offset err = %v, want errMalformedAttrBuffer", err)
	}
}

func TestLstatWalkerFallbackBehavior(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	filePath := filepath.Join(root, "sample.txt")
	if err := os.WriteFile(filePath, []byte("hello diskledger"), 0o600); err != nil {
		t.Fatalf("write sample.txt: %v", err)
	}
	symPath := filepath.Join(root, "sym.txt")
	if err := os.Symlink(filePath, symPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	w := lstatWalker{}
	st, err := w.statPath(filePath)
	if err != nil {
		t.Fatalf("lstatWalker.statPath failed: %v", err)
	}
	if st.kind != "file" || st.hasPrivateBytes {
		t.Errorf("unexpected lstatWalker stat: %+v", st)
	}

	entries, usedBulk, err := w.readDir(context.Background(), root, nil)
	if err != nil {
		t.Fatalf("lstatWalker.readDir failed: %v", err)
	}
	if usedBulk {
		t.Errorf("lstatWalker unexpectedly reported usedBulk=true")
	}
	if len(entries) != 2 {
		t.Fatalf("lstatWalker.readDir count = %d, want 2", len(entries))
	}

	// Cancelled context stops immediately.
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := w.readDir(cancelledCtx, root, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled lstatWalker.readDir err = %v, want context.Canceled", err)
	}
}
