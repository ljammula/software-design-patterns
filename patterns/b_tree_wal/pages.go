package main

import (
	"encoding/binary"
	"hash/fnv"
)

// Page layout: 4 bytes checksum of the rest, 1 byte kind, 1 byte key count, then 8-byte keys and,
// for an inner page, 8-byte child page numbers. Every page is pageSize bytes.
const (
	pageSize    = 64
	headerBytes = 6
	kindLeaf    = 1
	kindInner   = 2
	maxLeafKeys = 4 // a leaf splits when a fifth key arrives
	maxKids     = 4 // an inner page splits when a fifth child arrives
	wordBytes   = 8
)

// node is one B-tree page held in memory. An inner page has one more child than keys.
type node struct {
	leaf bool
	keys []int64
	kids []int64
}

func checksum(b []byte) uint32 {
	h := fnv.New32a()
	h.Write(b)
	return h.Sum32()
}

// seal writes the checksum of b[4:] into b[:4].
func seal(b []byte) []byte {
	binary.BigEndian.PutUint32(b[:4], checksum(b[4:]))
	return b
}

// intact is true when b is long enough and its checksum matches: a torn or damaged page fails it.
func intact(b []byte) bool {
	return len(b) > 4 && binary.BigEndian.Uint32(b[:4]) == checksum(b[4:])
}

func putWord(b []byte, off int, v int64) int {
	binary.BigEndian.PutUint64(b[off:], uint64(v))
	return off + wordBytes
}

func getWord(b []byte, off int) (int64, int) {
	return int64(binary.BigEndian.Uint64(b[off:])), off + wordBytes
}

func encodeNode(n *node) []byte {
	b := make([]byte, pageSize)
	b[4] = kindInner
	if n.leaf {
		b[4] = kindLeaf
	}
	b[5] = byte(len(n.keys))
	off := headerBytes
	for _, k := range n.keys {
		off = putWord(b, off, k)
	}
	for _, c := range n.kids {
		off = putWord(b, off, c)
	}
	return seal(b)
}

func decodeNode(b []byte) (*node, bool) {
	if len(b) != pageSize || !intact(b) {
		return nil, false
	}
	n := &node{leaf: b[4] == kindLeaf}
	count := int(b[5])
	kids := 0
	switch {
	case b[4] == kindLeaf && count <= maxLeafKeys:
	case b[4] == kindInner && count >= 1 && count < maxKids:
		kids = count + 1
	default:
		return nil, false
	}
	off := headerBytes
	for i := 0; i < count; i++ {
		var k int64
		k, off = getWord(b, off)
		n.keys = append(n.keys, k)
	}
	for i := 0; i < kids; i++ {
		var c int64
		c, off = getWord(b, off)
		n.kids = append(n.kids, c)
	}
	return n, true
}

func encodeMeta(root, next int64) []byte {
	b := make([]byte, pageSize)
	off := putWord(b, 4, root)
	putWord(b, off, next)
	return seal(b)
}

func decodeMeta(b []byte) (root, next int64, ok bool) {
	if len(b) != pageSize || !intact(b) {
		return 0, 0, false
	}
	root, off := getWord(b, 4)
	next, _ = getWord(b, off)
	return root, next, true
}

// image is one full page as the log keeps it.
type image struct {
	page int64
	data []byte
}

// encodeRecord is one log record: checksum, its sequence number, a count, then each page number and image.
func encodeRecord(seq int64, images []image) []byte {
	b := make([]byte, 4+wordBytes+1, 4+wordBytes+1+len(images)*(wordBytes+pageSize))
	binary.BigEndian.PutUint64(b[4:], uint64(seq))
	b[4+wordBytes] = byte(len(images))
	for _, im := range images {
		b = binary.BigEndian.AppendUint64(b, uint64(im.page))
		b = append(b, im.data...)
	}
	return seal(b)
}

// decodeRecord returns the images when the record is intact and carries the expected sequence number.
func decodeRecord(b []byte, seq int64) ([]image, bool) {
	if !intact(b) || len(b) < 4+wordBytes+1 || int64(binary.BigEndian.Uint64(b[4:])) != seq {
		return nil, false
	}
	count := int(b[4+wordBytes])
	body := b[4+wordBytes+1:]
	if len(body) != count*(wordBytes+pageSize) {
		return nil, false
	}
	images := make([]image, count)
	for i := range images {
		at := i * (wordBytes + pageSize)
		images[i] = image{page: int64(binary.BigEndian.Uint64(body[at:])), data: body[at+wordBytes : at+wordBytes+pageSize]}
	}
	return images, true
}
