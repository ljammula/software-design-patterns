package main

import "slices"

const metaPage = 0

// tree is the B-tree held in memory with the order in which its pages were changed.
// Page 0 holds the root and the next free page number; page numbers from 1 hold nodes.
type tree struct {
	root, next int64
	pages      map[int64]*node
	dirty      []int64
}

// newTree is an empty tree: one empty leaf, not yet written anywhere.
func newTree() *tree {
	t := &tree{root: 1, next: 2, pages: map[int64]*node{1: {leaf: true}}}
	t.touch(1)
	t.touch(metaPage)
	return t
}

func (t *tree) touch(id int64) {
	if !slices.Contains(t.dirty, id) {
		t.dirty = append(t.dirty, id)
	}
}

func (t *tree) alloc(n *node) int64 {
	id := t.next
	t.next++
	t.pages[id] = n
	t.touch(id)
	t.touch(metaPage)
	return id
}

// insert adds key, splitting full pages from the leaf upward.
func (t *tree) insert(key int64) {
	sep, right, split := t.insertAt(t.root, key)
	if !split {
		return
	}
	t.root = t.alloc(&node{keys: []int64{sep}, kids: []int64{t.root, right}})
}

func (t *tree) insertAt(id, key int64) (sep, right int64, split bool) {
	n := t.pages[id]
	if n.leaf {
		return t.insertLeaf(id, n, key)
	}
	at := childIndex(n.keys, key)
	csep, cright, csplit := t.insertAt(n.kids[at], key)
	if !csplit {
		return 0, 0, false
	}
	n.keys = slices.Insert(n.keys, at, csep)
	n.kids = slices.Insert(n.kids, at+1, cright)
	t.touch(id)
	if len(n.kids) <= maxKids {
		return 0, 0, false
	}
	mid := len(n.keys) / 2
	sep = n.keys[mid]
	rightNode := &node{keys: slices.Clone(n.keys[mid+1:]), kids: slices.Clone(n.kids[mid+1:])}
	n.keys, n.kids = slices.Clone(n.keys[:mid]), slices.Clone(n.kids[:mid+1])
	return sep, t.alloc(rightNode), true
}

func (t *tree) insertLeaf(id int64, n *node, key int64) (sep, right int64, split bool) {
	at, found := slices.BinarySearch(n.keys, key)
	if found {
		return 0, 0, false
	}
	n.keys = slices.Insert(n.keys, at, key)
	t.touch(id)
	if len(n.keys) <= maxLeafKeys {
		return 0, 0, false
	}
	mid := len(n.keys) / 2
	rightNode := &node{leaf: true, keys: slices.Clone(n.keys[mid:])}
	n.keys = slices.Clone(n.keys[:mid])
	return rightNode.keys[0], t.alloc(rightNode), true
}

// childIndex is the position of the child that covers key: the number of separators at or below it.
func childIndex(keys []int64, key int64) int {
	at, found := slices.BinarySearch(keys, key)
	if found {
		at++
	}
	return at
}

// find walks from the root to the leaf that would hold key. A page that was not loaded ends the walk.
func (t *tree) find(key int64) bool {
	id := t.root
	for depth := 0; depth <= len(t.pages); depth++ {
		n, ok := t.pages[id]
		if !ok {
			return false
		}
		if n.leaf {
			return slices.Contains(n.keys, key)
		}
		id = n.kids[childIndex(n.keys, key)]
	}
	return false
}

// takeDirty returns the pages changed since the last call, in the order they changed with the
// meta page last, and forgets them.
func (t *tree) takeDirty() []int64 {
	ids := slices.DeleteFunc(slices.Clone(t.dirty), func(id int64) bool { return id == metaPage })
	if slices.Contains(t.dirty, metaPage) {
		ids = append(ids, metaPage)
	}
	t.dirty = nil
	return ids
}

func (t *tree) image(id int64) []byte {
	if id == metaPage {
		return encodeMeta(t.root, t.next)
	}
	return encodeNode(t.pages[id])
}
