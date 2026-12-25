package main

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strconv"
	"unicode/utf16"
)

func versionResource(description, arch string) ([]byte, error) {
	// リリースタグとgit describe --long --dirtyの出力を受け付ける。
	match := regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9]+)-(g[0-9a-f]+)(-dirty)?)?$`).FindStringSubmatch(description)
	if match == nil {
		return nil, fmt.Errorf("invalid version description %q", description)
	}
	var parts [4]uint32
	for i, part := range match[1:5] {
		if part == "" {
			continue
		}
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("invalid Windows version %q: %w", description, err)
		}
		parts[i] = uint32(n)
	}
	base := match[1] + "." + match[2] + "." + match[3]
	product := base
	if parts[3] != 0 || match[6] != "" {
		product += "-dev." + match[4] + "+" + match[5]
		if match[6] != "" {
			product += ".dirty"
		}
	}
	// 数値バージョンの第4要素にはタグからのコミット数を使う。
	high, low := parts[0]<<16|parts[1], parts[2]<<16|parts[3]
	fixed := []uint32{
		0xFEEF04BD, 0x00010000, high, low, high, low,
		0x3f, 0, 0x00040004, 1, 0, 0, 0,
	}
	table := textBlock("040904B0", "",
		textBlock("FileDescription", "Unclipper"),
		textBlock("FileVersion", fmt.Sprintf("%s.%d", base, parts[3])),
		textBlock("OriginalFilename", "unclipper.exe"),
		textBlock("ProductName", "Unclipper"),
		textBlock("ProductVersion", product))
	info := block("VS_VERSION_INFO", words(fixed...),
		textBlock("StringFileInfo", "", table),
		textBlock("VarFileInfo", "", block("Translation", words(0x04B00409))))
	return coffResource(info, arch)
}

func words(values ...uint32) []byte {
	var data []byte
	for _, value := range values {
		data = binary.LittleEndian.AppendUint32(data, value)
	}
	return data
}

func utf16String(s string) []byte {
	var data []byte
	for _, unit := range utf16.Encode([]rune(s + "\x00")) {
		data = binary.LittleEndian.AppendUint16(data, unit)
	}
	return data
}

func textBlock(key, value string, children ...[]byte) []byte {
	var data []byte
	if value != "" {
		data = utf16String(value)
	}
	result := block(key, data, children...)
	// 文字列の長さはバイト数ではなくUTF-16のコード単位数。
	binary.LittleEndian.PutUint16(result[2:], uint16(len(data)/2))
	binary.LittleEndian.PutUint16(result[4:], 1)
	return result
}

// VERSIONINFOの各ブロックは長さ、値の長さ、型、キー、値、子ブロックの順。
func block(key string, value []byte, children ...[]byte) []byte {
	data := make([]byte, 6)
	binary.LittleEndian.PutUint16(data[2:], uint16(len(value)))
	data = append(data, utf16String(key)...)
	for _, field := range append([][]byte{value}, children...) {
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		data = append(data, field...)
	}
	binary.LittleEndian.PutUint16(data, uint16(len(data)))
	return data
}

// Goのリンカーが読み込む単一の.rsrcセクションを持つCOFFオブジェクト。
func coffResource(info []byte, arch string) ([]byte, error) {
	// COFFのMachineと、イメージ先頭からの相対アドレスを表す再配置型。
	target, ok := map[string]struct{ machine, relocation uint16 }{
		"386":   {0x014c, 0x0007},
		"amd64": {0x8664, 0x0003},
		"arm64": {0xaa64, 0x0002},
	}[arch]
	if !ok {
		return nil, fmt.Errorf("unsupported Windows architecture %q", arch)
	}
	// リソースディレクトリは種類(RT_VERSION)、ID、言語の3階層。
	section := words(
		0, 0, 0, 1<<16, 16, 0x80000018,
		0, 0, 0, 1<<16, 1, 0x80000030,
		0, 0, 0, 1<<16, 0x0409, 72,
		88, uint32(len(info)), 1200, 0,
	)
	section = append(section, info...)
	const headerSize = 20 + 40
	relocOffset := uint32(headerSize + len(section))
	data := words(uint32(target.machine)|1<<16, 0, relocOffset+10, 1, 0)
	data = append(data, ".rsrc\x00\x00\x00"...)
	data = append(data, words(0, 0, uint32(len(section)), headerSize, relocOffset, 0, 1, 0x40000040)...)
	data = append(data, section...)
	// データエントリの先頭を.rsrcのシンボルに対して再配置する。
	data = append(data, words(72, 0)...)
	data = binary.LittleEndian.AppendUint16(data, target.relocation)
	data = append(data, ".rsrc\x00\x00\x00"...)
	data = append(data, words(0, 1)...)
	data = append(data, 3, 0)
	return append(data, words(4)...), nil
}
