package main

import (
	"encoding/binary"
	"errors"
)

// Two releases of the card service. Release 1 knows an id, a name and a postcode. Release 2 adds a phone
// number between the name and the postcode.
const (
	releaseOld = 1
	releaseNew = 2
)

// Field tags. A new field gets a new tag, and a tag is never reused.
const (
	tagID       = 1
	tagName     = 2
	tagPostcode = 3
	tagPhone    = 4
)

// Card is what a release knows of a membership card. Unknown holds the fields of a newer release that
// this one cannot name; only the tagged codec fills it.
type Card struct {
	ID       uint32
	Name     string
	Postcode string
	Phone    string
	Unknown  []Field
}

// Field is one tagged value this release does not know.
type Field struct {
	Tag byte
	Val []byte
}

// Codec turns a card into bytes and back as one release of the service would.
type Codec interface {
	Encode(release int, c Card) []byte
	Decode(release int, raw []byte) (Card, error)
}

var errShort = errors.New("schema_evolution: the record is shorter than the schema says")

// positional writes the fields in the order of the release's schema, with no names or tags: the reader's
// own schema alone says which bytes are which field.
type positional struct{}

func putString(b []byte, s string) []byte { return append(append(b, byte(len(s))), s...) }

func getString(raw []byte) (string, []byte, error) {
	if len(raw) < 1 || len(raw) < 1+int(raw[0]) {
		return "", nil, errShort
	}
	n := int(raw[0])
	return string(raw[1 : 1+n]), raw[1+n:], nil
}

func (positional) Encode(release int, c Card) []byte {
	b := binary.BigEndian.AppendUint32(nil, c.ID)
	b = putString(b, c.Name)
	if release >= releaseNew {
		b = putString(b, c.Phone)
	}
	return putString(b, c.Postcode)
}

// Decode reads the release's fields in order and ignores any bytes left over, as an old reader does.
func (positional) Decode(release int, raw []byte) (Card, error) {
	if len(raw) < 4 {
		return Card{}, errShort
	}
	c := Card{ID: binary.BigEndian.Uint32(raw)}
	rest := raw[4:]
	var err error
	if c.Name, rest, err = getString(rest); err != nil {
		return Card{}, err
	}
	if release >= releaseNew {
		if c.Phone, rest, err = getString(rest); err != nil {
			return Card{}, err
		}
	}
	c.Postcode, _, err = getString(rest)
	return c, err
}

// tagged writes each field as a tag, a length and the bytes. A reader takes the fields it knows by tag,
// uses a default for a field that is missing, and keeps any field it does not know.
type tagged struct{}

func putField(b []byte, tag byte, val []byte) []byte {
	return append(append(b, tag, byte(len(val))), val...)
}

func (tagged) Encode(release int, c Card) []byte {
	var b []byte
	b = putField(b, tagID, binary.BigEndian.AppendUint32(nil, c.ID))
	b = putField(b, tagName, []byte(c.Name))
	if release >= releaseNew {
		b = putField(b, tagPhone, []byte(c.Phone))
	}
	b = putField(b, tagPostcode, []byte(c.Postcode))
	for _, f := range c.Unknown {
		b = putField(b, f.Tag, f.Val)
	}
	return b
}

func (tagged) Decode(release int, raw []byte) (Card, error) {
	var c Card
	for len(raw) > 0 {
		if len(raw) < 2 || len(raw) < 2+int(raw[1]) {
			return Card{}, errShort
		}
		tag, val := raw[0], raw[2:2+int(raw[1])]
		raw = raw[2+int(raw[1]):]
		switch {
		case tag == tagID && len(val) == 4:
			c.ID = binary.BigEndian.Uint32(val)
		case tag == tagName:
			c.Name = string(val)
		case tag == tagPostcode:
			c.Postcode = string(val)
		case tag == tagPhone && release >= releaseNew:
			c.Phone = string(val)
		default:
			c.Unknown = append(c.Unknown, Field{tag, append([]byte(nil), val...)})
		}
	}
	return c, nil
}
