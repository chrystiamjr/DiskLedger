//go:build !darwin

package scanner

func defaultWalker() fsWalker {
	return lstatWalker{}
}
