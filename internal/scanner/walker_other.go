//go:build !darwin || !cgo

package scanner

func defaultWalker() fsWalker {
	return lstatWalker{}
}
