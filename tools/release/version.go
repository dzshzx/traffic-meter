package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
)

// vsFixedFileInfoMagic 为 VS_FIXEDFILEINFO 的固定头：dwSignature (0xFEEF04BD) + dwStrucVersion (0x00010000)。
var vsFixedFileInfoMagic = []byte{0xBD, 0x04, 0xEF, 0xFE, 0x00, 0x00, 0x01, 0x00}

// checkFileVersion 直接解析 PE 资源节中的 VS_FIXEDFILEINFO，
// 校验由 mygo build 写入的文件版本是否等于 X.Y.Z.0。
func checkFileVersion(path, version string) error {
	got, err := peFileVersion(path)
	if err != nil {
		return err
	}
	if got != version+".0" {
		return fmt.Errorf("%s has file version %s, want %s.0", path, got, version)
	}
	return nil
}

func peFileVersion(path string) (string, error) {
	f, err := pe.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sec := f.Section(".rsrc")
	if sec == nil {
		return "", errors.New("PE file has no .rsrc section")
	}
	data, err := sec.Data()
	if err != nil {
		return "", err
	}
	return parseVSFixedFileInfo(data)
}

const vsFixedFileInfoSize = 52

func parseVSFixedFileInfo(rsrc []byte) (string, error) {
	idx := bytes.Index(rsrc, vsFixedFileInfoMagic)
	if idx < 0 || idx+vsFixedFileInfoSize > len(rsrc) {
		return "", errors.New("VS_FIXEDFILEINFO not found in .rsrc")
	}
	ms := binary.LittleEndian.Uint32(rsrc[idx+8 : idx+12])
	ls := binary.LittleEndian.Uint32(rsrc[idx+12 : idx+16])
	return fmt.Sprintf("%d.%d.%d.%d", ms>>16, ms&0xffff, ls>>16, ls&0xffff), nil
}
